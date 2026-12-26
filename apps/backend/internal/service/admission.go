package service

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/logger"
	"github.com/harmansingh16/mrs/internal/model"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Admission struct {
	pool                                       *pgxpool.Pool
	openBefore, closeAfter, cancellationBefore time.Duration
}

func NewAdmission(pool *pgxpool.Pool, openBefore, closeAfter, cancellationBefore time.Duration) *Admission {
	return &Admission{pool: pool, openBefore: openBefore, closeAfter: closeAfter, cancellationBefore: cancellationBefore}
}

var ticketClosed = &errs.HTTPError{Status: 409, Code: "TICKET_UNAVAILABLE", Message: "Ticket is unavailable for admission"}
var cancellationClosed = &errs.HTTPError{Status: 409, Code: "CANCELLATION_CLOSED", Message: "Booking cannot be cancelled"}
var admissionUnconfigured = &errs.HTTPError{Status: 503, Code: "ADMISSION_UNAVAILABLE", Message: "Admission policy is unavailable"}
var invalidCursor = &errs.HTTPError{Status: 422, Code: "INVALID_CURSOR", Message: "Invalid booking cursor"}

type BookingSeat struct {
	SeatID string `json:"seat_id"`
	Amount int64  `json:"amount"`
}
type Booking struct {
	ID            string        `json:"id"`
	ShowID        string        `json:"show_id"`
	ReservationID string        `json:"reservation_id"`
	Title         string        `json:"title"`
	StartsAt      time.Time     `json:"starts_at"`
	State         string        `json:"state"`
	PaymentState  string        `json:"payment_state"`
	RefundState   string        `json:"refund_state,omitempty"`
	Total         int64         `json:"total"`
	Currency      string        `json:"currency"`
	Seats         []BookingSeat `json:"seats"`
}
type BookingPage struct {
	Items      []Booking `json:"items"`
	Pagination struct {
		NextCursor string `json:"next_cursor,omitempty"`
	} `json:"pagination"`
}

func (a *Admission) Bookings(ctx context.Context, subject, cursor string, limit int) (out BookingPage, err error) {
	if limit < 1 || limit > 100 {
		return out, invalidCursor
	}
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		p, err := repository.ReadPrincipal(ctx, tx, subject)
		if err != nil {
			return err
		}
		var after *int64
		prefix := strconv.FormatInt(p.ID, 10) + ":"
		if cursor != "" {
			buffer, e := base64.RawURLEncoding.DecodeString(cursor)
			text, ok := strings.CutPrefix(string(buffer), prefix)
			id, parseErr := strconv.ParseInt(text, 10, 64)
			if e != nil || !ok || parseErr != nil || id < 1 {
				return invalidCursor
			}
			after = &id
		}
		rows, err := tx.Query(ctx, `SELECT b.id::text,s.id::text,r.id::text,m.title,s.starts_at,
   CASE WHEN b.cancelled_at IS NOT NULL OR s.status='CANCELLED' THEN 'CANCELLED'
   WHEN t.redeemed_at IS NOT NULL THEN 'REDEEMED' ELSE 'CONFIRMED' END,
   p.state,CASE WHEN j.status='DEAD' AND f.state IN ('PENDING','PROCESSING') THEN 'REVIEW' ELSE coalesce(f.state::text,'') END,r.total,r.currency,
   (SELECT jsonb_agg(jsonb_build_object('seat_id',seat_id::text,'amount',amount) ORDER BY seat_id)
    FROM reservation_seats WHERE reservation_id=r.id)
   FROM bookings b JOIN reservations r ON r.id=b.reservation_id JOIN shows s ON s.id=r.show_id
   JOIN movies m ON m.id=s.movie_id JOIN tickets t ON t.booking_id=b.id JOIN payments p ON p.id=b.payment_id
   LEFT JOIN refunds f ON f.charge_id=b.charge_id
   LEFT JOIN background_jobs j ON j.kind='refund' AND j.operation_key=b.charge_id::text WHERE r.user_id=$1 AND ($2::bigint IS NULL OR b.id<$2)
   ORDER BY b.id DESC LIMIT $3`, p.ID, after, limit+1)
		if err != nil {
			return err
		}
		out.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (v Booking, err error) {
			err = row.Scan(&v.ID, &v.ShowID, &v.ReservationID, &v.Title, &v.StartsAt, &v.State, &v.PaymentState, &v.RefundState, &v.Total, &v.Currency, &v.Seats)
			return
		})
		if len(out.Items) > limit {
			out.Items = out.Items[:limit]
			out.Pagination.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(prefix + out.Items[limit-1].ID))
		}
		return err
	})
	return
}

type UpcomingTicket struct {
	BookingID         string    `json:"booking_id"`
	ShowID            string    `json:"show_id"`
	Title             string    `json:"title"`
	CinemaName        string    `json:"cinema_name"`
	StartsAt          time.Time `json:"starts_at"`
	AdmissionClosesAt time.Time `json:"admission_closes_at"`
}

type UpcomingTicketPage struct {
	Items      []UpcomingTicket `json:"items"`
	ServerTime time.Time        `json:"server_time"`
	Pagination struct {
		NextCursor string `json:"next_cursor,omitempty"`
	} `json:"pagination"`
}

func (a *Admission) admissionConfigured() bool {
	return a.openBefore > 0 && a.closeAfter > 0
}

func (a *Admission) Upcoming(ctx context.Context, subject, cursor string, limit int) (out UpcomingTicketPage, err error) {
	if !a.admissionConfigured() {
		return out, admissionUnconfigured
	}
	if limit < 1 || limit > 100 {
		return out, invalidCursor
	}
	out.Items = make([]UpcomingTicket, 0)
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		p, err := repository.ReadPrincipal(ctx, tx, subject)
		if err != nil {
			return err
		}
		prefix := strconv.FormatInt(p.ID, 10) + ":upcoming:"
		var afterTime *time.Time
		var afterID int64
		if cursor != "" {
			decoded, decodeErr := base64.RawURLEncoding.DecodeString(cursor)
			key, validPrefix := strings.CutPrefix(string(decoded), prefix)
			microsText, idText, paired := strings.Cut(key, ":")
			micros, timeErr := strconv.ParseInt(microsText, 10, 64)
			id, idErr := strconv.ParseInt(idText, 10, 64)
			if decodeErr != nil || !validPrefix || !paired || timeErr != nil || idErr != nil || id < 1 {
				return invalidCursor
			}
			start := time.UnixMicro(micros).UTC()
			afterTime, afterID = &start, id
		}

		if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&out.ServerTime); err != nil {
			return err
		}
		out.ServerTime = out.ServerTime.UTC()
		rows, err := tx.Query(ctx, `SELECT b.id::text, s.id::text, m.title, c.name, s.starts_at
FROM reservations r
JOIN bookings b ON b.reservation_id=r.id
JOIN tickets t ON t.booking_id=b.id
JOIN shows s ON s.id=r.show_id
JOIN movies m ON m.id=s.movie_id
JOIN screens sc ON sc.id=s.screen_id
JOIN cinemas c ON c.id=sc.cinema_id
WHERE r.user_id=$1 AND r.state='CONVERTED' AND b.cancelled_at IS NULL
  AND s.status='SCHEDULED' AND t.redeemed_at IS NULL AND t.invalidated_at IS NULL
  AND s.starts_at>$2
  AND ($3::timestamptz IS NULL OR (s.starts_at,b.id)>($3,$4::bigint))
ORDER BY s.starts_at, b.id LIMIT $5`, p.ID, out.ServerTime.Add(-a.closeAfter), afterTime, afterID, limit+1)
		if err != nil {
			return err
		}
		out.Items, err = pgx.AppendRows(out.Items, rows, func(row pgx.CollectableRow) (item UpcomingTicket, err error) {
			err = row.Scan(&item.BookingID, &item.ShowID, &item.Title, &item.CinemaName, &item.StartsAt)
			item.StartsAt = item.StartsAt.UTC()
			item.AdmissionClosesAt = item.StartsAt.Add(a.closeAfter)
			return
		})
		if err == nil && len(out.Items) > limit {
			out.Items = out.Items[:limit]
			last := out.Items[limit-1]
			key := prefix + strconv.FormatInt(last.StartsAt.UnixMicro(), 10) + ":" + last.BookingID
			out.Pagination.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(key))
		}
		return err
	})
	return
}

func (a *Admission) Ticket(ctx context.Context, subject string, id int64) (token string, err error) {
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		p, err := repository.ReadPrincipal(ctx, tx, subject)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT t.token FROM tickets t JOIN bookings b ON b.id=t.booking_id
    JOIN reservations r ON r.id=b.reservation_id JOIN shows s ON s.id=r.show_id
    WHERE b.id=$1 AND r.user_id=$2 AND s.status='SCHEDULED' AND b.cancelled_at IS NULL
    AND t.redeemed_at IS NULL AND t.invalidated_at IS NULL`, id, p.ID).Scan(&token)
	})
	return
}

type showAccess struct {
	id, cinema int64
	status     string
	starts     time.Time
}

func lockShow(ctx context.Context, tx pgx.Tx, id int64, exclusive bool) (v showAccess, err error) {
	lock := " FOR SHARE OF s"
	if exclusive {
		lock = " FOR UPDATE OF s"
	}
	err = tx.QueryRow(ctx, `SELECT s.id,sc.cinema_id,s.status,s.starts_at FROM shows s
  JOIN screens sc ON sc.id=s.screen_id WHERE s.id=$1`+lock, id).Scan(&v.id, &v.cinema, &v.status, &v.starts)
	return
}

func (a *Admission) Redeem(ctx context.Context, subject, token string, venue, show int64) (booking string, err error) {
	if !a.admissionConfigured() {
		return "", admissionUnconfigured
	}
	if len(token) != 43 {
		return "", ticketClosed
	}
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='200ms'"); err != nil {
			return err
		}
		s, err := lockShow(ctx, tx, show, false)
		if err != nil {
			return err
		}
		p, err := repository.Principal(ctx, tx, subject)
		if err != nil {
			return err
		}
		if venue != s.cinema {
			return repository.Denied
		}
		if err = repository.Scope(ctx, tx, p, venue, model.Verifier); err != nil {
			return err
		}
		if s.status != "SCHEDULED" {
			return ticketClosed
		}
		var id int64
		var cancelled *time.Time
		err = tx.QueryRow(logger.WithPrivateDatabaseLogs(ctx), `SELECT b.id,b.cancelled_at FROM bookings b JOIN reservations r ON r.id=b.reservation_id
    JOIN tickets t ON t.booking_id=b.id WHERE r.show_id=$1 AND t.token=$2 FOR UPDATE OF b`, show, token).Scan(&id, &cancelled)
		if errors.Is(err, pgx.ErrNoRows) || cancelled != nil {
			return ticketClosed
		}
		if err != nil {
			return err
		}
		var now time.Time
		if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
		if now.Before(s.starts.Add(-a.openBefore)) || !now.Before(s.starts.Add(a.closeAfter)) {
			return ticketClosed
		}
		tag, err := tx.Exec(ctx, `UPDATE tickets SET redeemed_at=$2 WHERE booking_id=$1
    AND redeemed_at IS NULL AND invalidated_at IS NULL`, id, now)
		if err == nil && tag.RowsAffected() != 1 {
			return ticketClosed
		}
		booking = strconv.FormatInt(id, 10)
		return err
	})
	if err != nil {
		booking = ""
	}
	return
}

func (a *Admission) CancelBooking(ctx context.Context, subject string, id int64) error {
	if a.cancellationBefore <= 0 {
		return admissionUnconfigured
	}
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := repository.SetLockTimeout(ctx, tx); err != nil {
			return err
		}
		var show, reservation int64
		if err := tx.QueryRow(ctx, `SELECT r.show_id,r.id FROM bookings b JOIN reservations r ON r.id=b.reservation_id
    JOIN users u ON u.id=r.user_id WHERE b.id=$1 AND u.clerk_id=$2`, id, subject).Scan(&show, &reservation); err != nil {
			return err
		}
		s, err := lockShow(ctx, tx, show, false)
		if err != nil {
			return err
		}
		p, err := repository.Principal(ctx, tx, subject)
		if err != nil {
			return err
		}
		r, err := repository.LockPaymentReservation(ctx, tx, reservation)
		if err != nil {
			return err
		}
		if r.User != p.ID {
			return pgx.ErrNoRows
		}
		if _, err = repository.LockSeats(ctx, tx, show, nil, []int64{reservation}); err != nil {
			return err
		}
		var cancelled, redeemed *time.Time
		var charge int64
		if err = tx.QueryRow(ctx, `SELECT b.cancelled_at,t.redeemed_at,b.charge_id FROM bookings b
    JOIN tickets t ON t.booking_id=b.id WHERE b.id=$1 FOR UPDATE OF b`, id).Scan(&cancelled, &redeemed, &charge); err != nil {
			return err
		}
		if cancelled != nil {
			return nil
		}
		var now time.Time
		if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
		if redeemed != nil || s.status != "SCHEDULED" || !now.Before(s.starts.Add(-a.cancellationBefore)) {
			return cancellationClosed
		}
		return cancelFundedBooking(ctx, tx, id, reservation, charge)
	})
}

func cancelFundedBooking(ctx context.Context, tx pgx.Tx, id, reservation, charge int64) error {
	if _, err := tx.Exec(ctx, "UPDATE bookings SET cancelled_at=clock_timestamp() WHERE id=$1 AND cancelled_at IS NULL", id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE tickets SET invalidated_at=clock_timestamp() WHERE booking_id=$1 AND redeemed_at IS NULL AND invalidated_at IS NULL", id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE show_seats s SET reservation_id=NULL FROM reservations r WHERE r.id=$1 AND s.show_id=r.show_id AND s.reservation_id=r.id`, reservation); err != nil {
		return err
	}
	if err := refundCharge(ctx, tx, charge); err != nil {
		return err
	}
	return enqueueBookingNotice(ctx, tx, id, "cancellation")
}
