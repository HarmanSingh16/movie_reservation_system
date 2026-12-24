package service

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/harmansingh16/mrs/internal/lib/payment"
	"github.com/harmansingh16/mrs/internal/logger"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const paymentCheck = 15 * time.Second

var ErrPaymentEvent = errors.New("invalid payment event")
var checkoutClosed = &errs.HTTPError{Status: 409, Code: "CHECKOUT_CLOSED", Message: "Checkout time has ended"}

type Payments struct {
	pool        *pgxpool.Pool
	gateway     payment.Gateway
	key         string
	retryRefund bool
	slots       chan struct{}
}

func NewPayments(pool *pgxpool.Pool, gateway payment.Gateway, key string) *Payments {
	return &Payments{pool: pool, gateway: gateway, key: key, slots: make(chan struct{}, 10)}
}

type Checkout struct {
	AttemptID string `json:"attempt_id"`
	OrderID   string `json:"order_id,omitempty"`
	Key       string `json:"key,omitempty"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
}

func (s *Payments) Start(ctx context.Context, subject string, id int64) (Checkout, error) {
	if s.gateway == nil {
		return Checkout{}, payment.ErrUnavailable
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return Checkout{}, &RetryBooking{503, "PAYMENT_BUSY", time.Second}
	}
	var a repository.PaymentAttempt
	var created bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repository.SetLockTimeout(ctx, tx); err != nil {
			return err
		}
		var show int64
		var starts time.Time
		if err := tx.QueryRow(ctx, `SELECT s.id,s.starts_at FROM shows s JOIN reservations r ON r.show_id=s.id
    JOIN users u ON u.id=r.user_id WHERE r.id=$1 AND u.clerk_id=$2 AND s.status='SCHEDULED' FOR SHARE OF s`, id, subject).Scan(&show, &starts); err != nil {
			return err
		}
		principal, err := repository.Principal(ctx, tx, subject)
		if err != nil {
			return err
		}
		r, err := repository.LockPaymentReservation(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.User != principal.ID {
			return pgx.ErrNoRows
		}
		var now time.Time
		if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
		if !starts.After(now) || !r.ProtectionUntil.After(now) || r.Total <= 0 {
			return checkoutClosed
		}
		a, err = repository.UnresolvedAttempt(ctx, tx, id)
		if err == nil {
			if r.State != "PAYMENT_PENDING" || r.PaymentUntil == nil || !r.PaymentUntil.After(now) {
				a.Order.ID = ""
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if r.State != "HELD" {
			return checkoutClosed
		}
		until := r.HoldUntil.Add(2 * time.Minute)
		if r.PaymentUntil != nil {
			until = *r.PaymentUntil
		}
		if !until.After(now) {
			return checkoutClosed
		}
		if _, err = tx.Exec(ctx, `UPDATE reservations SET state='PAYMENT_PENDING',payment_failed=false,payment_until=$2,protection_until=$3 WHERE id=$1`,
			id, until, until.Add(time.Minute)); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO payments(reservation_id) VALUES($1) ON CONFLICT DO NOTHING", id); err != nil {
			return err
		}
		a.Order = payment.Order{Receipt: "mrs_" + uuid.NewString(), Amount: r.Total, Currency: r.Currency}
		if err = tx.QueryRow(ctx, `INSERT INTO payment_attempts(payment_id,receipt)
    SELECT id,$2 FROM payments WHERE reservation_id=$1 RETURNING id`, id, a.Order.Receipt).Scan(&a.ID); err != nil {
			return err
		}
		created = true
		return job.EnqueueAfter(ctx, tx, job.Financial, "reconcile", strconv.FormatInt(a.ID, 10), a.ID, paymentCheck)
	})
	if err != nil {
		return Checkout{}, err
	}
	if created {
		order, e := s.gateway.CreateOrder(ctx, a.Order)
		if e == nil && order.Amount == a.Order.Amount && order.Currency == a.Order.Currency && repository.AttachOrder(ctx, s.pool, a, order) == nil {
			a.Order = order
		}
	}
	result := Checkout{AttemptID: strconv.FormatInt(a.ID, 10), Amount: a.Order.Amount, Currency: a.Order.Currency}
	if a.Order.ID != "" && (created || a.OrderValid) {
		var open bool
		err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM reservations r JOIN shows s ON s.id=r.show_id
   JOIN payments p ON p.reservation_id=r.id JOIN payment_attempts a ON a.payment_id=p.id
   WHERE r.id=$1 AND a.id=$2 AND a.state='PENDING' AND a.order_valid
    AND s.status='SCHEDULED' AND s.starts_at>statement_timestamp()
    AND r.state='PAYMENT_PENDING' AND r.payment_until>statement_timestamp())`, id, a.ID).Scan(&open)
		if err == nil && open {
			result.OrderID, result.Key = a.Order.ID, s.key
		}
	}
	return result, nil
}

type PaymentEvidence struct {
	Type    string         `json:"event"`
	OrderID string         `json:"order_id"`
	Charge  payment.Charge `json:"charge"`
}

func (s *Payments) Receive(ctx context.Context, id string, raw []byte) error {
	var event struct {
		Type    string `json:"event"`
		Payload struct {
			Payment struct {
				Entity payment.Charge `json:"entity"`
			} `json:"payment"`
			Order struct {
				Entity payment.Order `json:"entity"`
			} `json:"order"`
		} `json:"payload"`
	}
	if len(id) == 0 || len(id) > 200 || json.Unmarshal(raw, &event) != nil || event.Type == "" {
		return ErrPaymentEvent
	}
	switch event.Type {
	case "payment.authorized", "payment.captured", "payment.failed", "order.paid":
	default:
		return nil
	}
	e := PaymentEvidence{Type: event.Type, Charge: event.Payload.Payment.Entity}
	e.OrderID = e.Charge.OrderID
	if e.OrderID == "" {
		e.OrderID = event.Payload.Order.Entity.ID
	}
	if e.OrderID == "" {
		return ErrPaymentEvent
	}
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return job.Receive(logger.WithPrivateDatabaseLogs(ctx), tx, "razorpay", id, body, job.Financial, "payment_webhook")
	})
}

type CheckoutRefund struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	State    string `json:"state"`
}

type CheckoutStatus struct {
	Refunds      []CheckoutRefund `json:"refunds"`
	ID           string           `json:"id"`
	State        string           `json:"state"`
	BookingID    string           `json:"booking_id,omitempty"`
	PaymentState string           `json:"payment_state,omitempty"`
}

func (s *Payments) Status(ctx context.Context, subject string, id int64) (out CheckoutStatus, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := repository.ReadPrincipal(ctx, tx, subject)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT r.id::text,CASE
   WHEN r.state IN `+repository.ActiveStates+` AND r.protection_until<=statement_timestamp() THEN 'EXPIRED'
   WHEN r.state='PAYMENT_PENDING' AND r.payment_until<=statement_timestamp() THEN 'RECONCILING'
   ELSE r.state END, coalesce(p.state::text,''),coalesce(b.id::text,''),
   (SELECT coalesce(jsonb_agg(jsonb_build_object('amount',c.amount,'currency',c.currency,'state',
    CASE WHEN j.status='DEAD' AND f.state IN ('PENDING','PROCESSING') THEN 'REVIEW' ELSE f.state::text END)
    ORDER BY f.id),'[]'::jsonb) FROM payment_attempts a JOIN payment_charges c ON c.payment_attempt_id=a.id
    JOIN refunds f ON f.charge_id=c.id LEFT JOIN background_jobs j ON j.kind='refund' AND j.operation_key=c.id::text
    WHERE a.payment_id=p.id)
   FROM reservations r LEFT JOIN payments p ON p.reservation_id=r.id LEFT JOIN bookings b ON b.reservation_id=r.id
   WHERE r.id=$1 AND r.user_id=$2`, id, p.ID).Scan(&out.ID, &out.State, &out.PaymentState, &out.BookingID, &out.Refunds)
	})
	return
}
