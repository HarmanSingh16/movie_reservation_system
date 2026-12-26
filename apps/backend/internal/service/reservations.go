package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
)

const (
	maxSeatsPerHold           = 6
	defaultReservationTimeout = 2 * time.Second
)

var invalidSelection = &errs.HTTPError{Status: 422, Code: "INVALID_SELECTION", Message: "Select between one and six valid seats"}
var activeHold = &errs.HTTPError{Status: 409, Code: "ACTIVE_RESERVATION", Message: "You already have an active reservation for this show"}
var showClosed = &errs.HTTPError{Status: 409, Code: "SHOW_CLOSED", Message: "This show is closed for reservations"}
var changedOwnership = errors.New("seat ownership changed")

type RetryBooking struct {
	Status int
	Code   string
	After  time.Duration
}

func (r *RetryBooking) Error() string { return r.Code }

type InventoryConflict struct {
	Seats        []int64
	Availability []repository.Seat
}

func (*InventoryConflict) Error() string { return "Seat availability changed" }

type Reservations struct {
	auth           *AuthService
	slots, waiters chan struct{}
	timeout        time.Duration
	rate           *echoMiddleware.RateLimiterMemoryStore
}

func NewReservations(auth *AuthService) *Reservations {
	timeout := time.Duration(auth.server.Config.Server.ReservationTimeoutSeconds) * time.Second
	if timeout == 0 {
		timeout = defaultReservationTimeout
	}
	return &Reservations{auth: auth, slots: make(chan struct{}, 25), waiters: make(chan struct{}, 25), timeout: timeout,
		rate: echoMiddleware.NewRateLimiterMemoryStoreWithConfig(echoMiddleware.RateLimiterMemoryStoreConfig{
			Rate: 10.0 / 60, Burst: 10, ExpiresIn: 2 * time.Minute,
		})}
}
func (r *Reservations) admit(ctx context.Context) error {
	select {
	case r.slots <- struct{}{}:
		return nil
	default:
	}
	busy := &RetryBooking{503, "RESERVATION_BUSY", time.Second}
	select {
	case r.waiters <- struct{}{}:
		defer func() { <-r.waiters }()
	default:
		return busy
	}
	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	select {
	case r.slots <- struct{}{}:
		return nil
	case <-timer.C:
		return busy
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (r *Reservations) Reserve(ctx context.Context, subject string, show int64, expected map[int64]int64) (h repository.Hold, err error) {
	ids := slices.Sorted(maps.Keys(expected))
	if len(ids) == 0 || len(ids) > maxSeatsPerHold || ids[0] <= 0 || show <= 0 {
		return h, invalidSelection
	}
	allowed, err := r.rate.Allow(subject)
	if err != nil {
		return h, err
	}
	if !allowed {
		return h, &RetryBooking{429, "RESERVATION_RATE_LIMIT", 6 * time.Second}
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	if err = r.admit(ctx); err != nil {
		return h, err
	}
	defer func() { <-r.slots }()
	err = pgx.BeginFunc(ctx, r.auth.server.DB.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='300ms'"); err != nil {
			return err
		}
		var starts time.Time
		err := tx.QueryRow(ctx, "SELECT starts_at,currency FROM shows WHERE id=$1 AND status='SCHEDULED' FOR SHARE", show).Scan(&starts, &h.Currency)
		if errors.Is(err, pgx.ErrNoRows) {
			return showClosed
		}
		if err != nil {
			return err
		}
		p, err := repository.Principal(ctx, tx, subject)
		if err != nil {
			return err
		}
		ownerIDs, err := repository.FindOwners(ctx, tx, show, p.ID, ids)
		if err != nil {
			return err
		}
		owners, err := repository.LockOwners(ctx, tx, show, ownerIDs)
		if err != nil {
			return err
		}
		locked, err := repository.LockSeats(ctx, tx, show, ids, ownerIDs)
		if err != nil {
			return err
		}
		var now time.Time
		if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
		if !starts.After(now) {
			return showClosed
		}
		if err := checkCooldown(ctx, tx, p.ID, now); err != nil {
			return err
		}
		byID := make(map[int64]repository.ReservationOwner, len(owners))
		expired := make([]int64, 0, len(owners))
		for _, owner := range owners {
			byID[owner.ID] = owner
			if owner.Expired(now) {
				expired = append(expired, owner.ID)
			} else if owner.User == p.ID &&
				(owner.State == "HELD" || owner.State == "PAYMENT_PENDING" || owner.State == "RECONCILING") {
				return activeHold
			}
		}
		h.Seats = make([]repository.SeatPrice, 0, len(ids))
		conflict := false
		for _, seat := range locked {
			previous, requested := expected[seat.ID]
			if !requested {
				continue
			}
			h.Seats = append(h.Seats, repository.SeatPrice{SeatID: seat.ID, Amount: seat.Price})
			h.Total += seat.Price
			h.PriceChanged = h.PriceChanged || previous != seat.Price
			if seat.Owner != nil {
				owner, known := byID[*seat.Owner]
				conflict = conflict || !known || (!owner.Expired(now) && owner.State != "EXPIRED" && owner.State != "RELEASED")
			}
		}
		if len(h.Seats) != len(ids) {
			return invalidSelection
		}
		if conflict {
			return changedOwnership
		}
		if err := repository.ExpireOwners(ctx, tx, show, expired, now); err != nil {
			return err
		}
		h.ShowID, h.State, h.HoldUntil = show, "HELD", now.Add(5*time.Minute)
		h.ProtectionUntil = h.HoldUntil
		if err := tx.QueryRow(ctx, `INSERT INTO reservations(show_id,user_id,created_at,hold_until,protection_until,total,currency,price_changed)
  VALUES($1,$2,$3,$4,$4,$5,$6,$7) RETURNING id`, show, p.ID, now, h.HoldUntil, h.Total, h.Currency, h.PriceChanged).Scan(&h.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO reservation_seats(show_id,reservation_id,seat_id,amount)
   SELECT ss.show_id,$2,ss.seat_id,p.amount FROM show_seats ss JOIN seats s ON s.id=ss.seat_id
   JOIN show_prices p ON p.show_id=ss.show_id AND p.category=s.category WHERE ss.show_id=$1 AND ss.seat_id=ANY($3)`, show, h.ID, ids); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE show_seats SET reservation_id=$2 WHERE show_id=$1 AND seat_id=ANY($3)", show, h.ID, ids)
		return err
	})
	if err == nil {
		return h, nil
	}
	if errors.Is(err, changedOwnership) {
		available, readErr := repository.SeatMap(ctx, r.auth.server.DB.Pool, show)
		if errors.Is(readErr, pgx.ErrNoRows) {
			return repository.Hold{}, showClosed
		}
		if readErr != nil {
			return repository.Hold{}, readErr
		}
		details := &InventoryConflict{Availability: available.Seats, Seats: []int64{}}
		for _, seat := range available.Seats {
			if _, selected := expected[seat.ID]; selected && !seat.Available {
				details.Seats = append(details.Seats, seat.ID)
			}
		}
		return repository.Hold{}, details
	}
	var pgErr *pgconn.PgError
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &pgErr) && pgErr.Code == "55P03" {
		return repository.Hold{}, &RetryBooking{503, "RESERVATION_BUSY", time.Second}
	}
	return repository.Hold{}, err
}

func checkCooldown(ctx context.Context, tx pgx.Tx, user int64, now time.Time) error {
	var lastTrigger *time.Time
	err := tx.QueryRow(ctx, `WITH abandonment AS (
 SELECT protection_until,lag(protection_until,2) OVER(ORDER BY protection_until,id) AS third_latest
 FROM reservations WHERE user_id=$1 AND NOT payment_failed
 AND protection_until>$2::timestamptz-interval '45 minutes' AND protection_until<=$2
 AND (state='EXPIRED' OR state IN `+repository.ActiveStates+`)
 ) SELECT max(protection_until) FROM abandonment WHERE third_latest>protection_until-interval '30 minutes'`, user, now).Scan(&lastTrigger)
	if err != nil {
		return err
	}
	if lastTrigger != nil {
		if wait := lastTrigger.Add(15 * time.Minute).Sub(now); wait > 0 {
			return &RetryBooking{429, "ABANDONMENT_COOLDOWN", wait}
		}
	}
	return nil
}

func (r *Reservations) Status(ctx context.Context, subject string, id, show int64) (h repository.Hold, err error) {
	err = pgx.BeginFunc(ctx, r.auth.server.DB.Pool, func(tx pgx.Tx) error {
		p, err := repository.Principal(ctx, tx, subject)
		if err != nil {
			return err
		}
		h, err = repository.ReadHold(ctx, tx, p.ID, id, show)
		return err
	})
	return
}

func (r *Reservations) ExpiryJob(ctx context.Context, _ job.Job) job.Result {
	var show, id int64
	err := r.auth.server.DB.Pool.QueryRow(ctx, `SELECT show_id,id FROM reservations
 WHERE state IN `+repository.ActiveStates+` AND protection_until<=statement_timestamp()
 ORDER BY protection_until,id LIMIT 1`).Scan(&show, &id)
	if errors.Is(err, pgx.ErrNoRows) {
		return job.Result{Again: 5 * time.Second}
	}
	if err != nil {
		return job.Result{Failed: true}
	}
	return job.Result{Again: 10 * time.Millisecond, Apply: func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT id FROM shows WHERE id=$1 FOR SHARE", show).Scan(&show); err != nil {
			return err
		}
		if _, err := repository.LockOwners(ctx, tx, show, []int64{id}); err != nil {
			return err
		}
		if _, err := repository.LockSeats(ctx, tx, show, nil, []int64{id}); err != nil {
			return err
		}
		var at time.Time
		if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&at); err != nil {
			return err
		}
		if err := repository.ExpireOwners(ctx, tx, show, []int64{id}, at); err != nil {
			return err
		}
		return enqueueHoldCancellationNotice(ctx, tx, id)
	}}
}
