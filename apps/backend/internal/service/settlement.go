package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"github.com/google/uuid"
	"strconv"
	"time"

	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/harmansingh16/mrs/internal/lib/payment"
	"github.com/harmansingh16/mrs/internal/logger"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
)

func (s *Payments) reconcile(ctx context.Context, j job.Job) job.Result {
	a, err := repository.Attempt(ctx, s.pool, j.Reference)
	if errors.Is(err, pgx.ErrNoRows) {
		return job.Result{}
	}
	gateway, ok := s.gateway.(payment.SettlementGateway)
	if err != nil || !ok {
		return job.Result{Failed: true}
	}
	order := a.Order
	if order.ID == "" {
		order, err = gateway.FindOrder(ctx, order.Receipt)
	} else {
		order, err = gateway.FetchOrder(ctx, order.ID)
	}
	if err != nil {
		return s.unknown(ctx, a)
	}
	if order.ID == "" || a.Order.ID != "" && order.ID != a.Order.ID || order.Receipt != a.Order.Receipt {
		return job.Result{Failed: true}
	}
	charges, err := gateway.Charges(ctx, order.ID)
	if err != nil {
		return s.unknown(ctx, a)
	}
	again := 15 * time.Second
	var paymentDeadline *time.Time
	var protection, now time.Time
	if err = s.pool.QueryRow(ctx, "SELECT payment_until,protection_until,clock_timestamp() FROM reservations WHERE id=$1", a.Reservation).Scan(&paymentDeadline, &protection, &now); err != nil {
		return job.Result{Failed: true}
	}
	// Continue reconciling after seat release, at a lower frequency.
	if !protection.After(now) {
		again = 5 * time.Minute
	} else {
		again = min(again, protection.Sub(now))
		if paymentDeadline != nil && paymentDeadline.After(now) {
			again = min(again, paymentDeadline.Sub(now))
		}
	}
	return job.Result{Again: again, Apply: func(ctx context.Context, tx pgx.Tx) error {
		return s.applyOutcome(ctx, tx, a, order, charges)
	}}
}

func (s *Payments) unknown(ctx context.Context, a repository.PaymentAttempt) job.Result {
	var age float64
	if err := s.pool.QueryRow(ctx, "SELECT extract(epoch FROM clock_timestamp()-created_at) FROM payment_attempts WHERE id=$1", a.ID).Scan(&age); err != nil {
		return job.Result{Failed: true}
	}
	if age >= 86400 {
		return job.Result{Failed: true}
	}
	delay := paymentCheck
	if age >= 480 {
		delay = 5 * time.Minute
	}
	return job.Result{Again: delay, Apply: func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE payment_attempts SET state='UNKNOWN' WHERE id=$1 AND state='INITIATED'`, a.ID)
		return err
	}}
}

func (s *Payments) paymentWebhook(ctx context.Context, j job.Job) job.Result {
	var evidence PaymentEvidence
	err := s.pool.QueryRow(ctx, "SELECT payload FROM webhook_events WHERE id=$1 AND provider='razorpay' AND processed_at IS NULL", j.Reference).Scan(&evidence)
	if errors.Is(err, pgx.ErrNoRows) {
		return job.Result{}
	}
	gateway, ok := s.gateway.(payment.SettlementGateway)
	if err != nil || !ok {
		return job.Result{Failed: true}
	}
	order, err := gateway.FetchOrder(ctx, evidence.OrderID)
	if err != nil || order.ID != evidence.OrderID {
		return job.Result{Failed: true}
	}
	var id int64
	err = s.pool.QueryRow(ctx, "SELECT id FROM payment_attempts WHERE receipt=$1", order.Receipt).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Test Mode may also be used by unrelated applications under the same account.
		return job.Result{Apply: func(ctx context.Context, tx pgx.Tx) error { return markPaymentEvent(ctx, tx, j.Reference) }}
	}
	if err != nil {
		return job.Result{Failed: true}
	}
	a, err := repository.Attempt(ctx, s.pool, id)
	if err != nil {
		return job.Result{Failed: true}
	}
	charges, err := gateway.Charges(ctx, order.ID)
	if err != nil {
		return job.Result{Failed: true}
	}
	// If the read endpoint has not caught up, retain the event for another check.
	if evidence.Charge.ID != "" {
		seen := false
		for _, charge := range charges {
			if charge.ID == evidence.Charge.ID && (!evidence.Charge.Captured || charge.Captured) {
				seen = true
				break
			}
		}
		if !seen {
			return job.Result{Failed: true}
		}
	}
	if evidence.Type == "order.paid" {
		captured := false
		for _, charge := range charges {
			captured = captured || charge.Captured
		}
		if !captured {
			return job.Result{Failed: true}
		}
	}
	return job.Result{Apply: func(ctx context.Context, tx pgx.Tx) error {
		if err := s.applyOutcome(ctx, tx, a, order, charges); err != nil {
			return err
		}
		return markPaymentEvent(ctx, tx, j.Reference)
	}}
}

func markPaymentEvent(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, "UPDATE webhook_events SET processed_at=clock_timestamp() WHERE id=$1", id)
	return err
}

func (s *Payments) applyOutcome(ctx context.Context, tx pgx.Tx, a repository.PaymentAttempt, order payment.Order, charges []payment.Charge) error {
	var show int64
	var status string
	var starts time.Time
	if err := tx.QueryRow(ctx, `SELECT s.id,s.status,s.starts_at FROM shows s JOIN reservations r ON r.show_id=s.id
  WHERE r.id=$1 FOR SHARE OF s`, a.Reservation).Scan(&show, &status, &starts); err != nil {
		return err
	}
	r, err := repository.LockPaymentReservation(ctx, tx, a.Reservation)
	if err != nil {
		return err
	}
	owned, err := repository.LockSeats(ctx, tx, show, nil, []int64{r.ID})
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "SELECT id FROM payments WHERE id=$1 FOR UPDATE", a.Payment); err != nil {
		return err
	}
	if err = repository.AttachOrder(ctx, tx, a, order); err != nil {
		return err
	}
	a, err = repository.Attempt(ctx, tx, a.ID)
	if err != nil {
		return err
	}
	var now time.Time
	var seats int
	var latest, ownsSelection bool
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp(), count(*),coalesce(bool_and(s.reservation_id IS NOT DISTINCT FROM rs.reservation_id),false),
  $2=(SELECT max(id) FROM payment_attempts WHERE payment_id=$3) FROM reservation_seats rs
  JOIN show_seats s ON s.show_id=rs.show_id AND s.seat_id=rs.seat_id WHERE rs.reservation_id=$1`,
		r.ID, a.ID, a.Payment).Scan(&now, &seats, &ownsSelection, &latest); err != nil {
		return err
	}
	active := r.State == "HELD" || r.State == "PAYMENT_PENDING" || r.State == "RECONCILING"
	active = active && latest
	eligible := active && r.ProtectionUntil.After(now) && status == "SCHEDULED" && starts.After(now) && ownsSelection && seats > 0 && len(owned) == seats
	orderMatches := order.Amount == r.Total && order.Currency == r.Currency
	definitiveFailure := len(charges) > 0
	for _, charge := range charges {
		if charge.OrderID != order.ID || charge.ID == "" {
			return payment.ErrUnavailable
		}
		definitiveFailure = definitiveFailure && charge.Status == "failed"
		if !charge.Captured || (charge.Status != "captured" && charge.Status != "refunded") {
			continue
		}
		var chargeID int64
		err = tx.QueryRow(ctx, `INSERT INTO payment_charges(payment_attempt_id,provider_id,amount,currency)
    VALUES($1,$2,$3,$4) ON CONFLICT(provider_id) DO NOTHING RETURNING id`, a.ID, charge.ID, charge.Amount, charge.Currency).Scan(&chargeID)
		if errors.Is(err, pgx.ErrNoRows) {
			var attempt, amount int64
			var currency string
			if err = tx.QueryRow(ctx, "SELECT payment_attempt_id,amount,currency FROM payment_charges WHERE provider_id=$1", charge.ID).Scan(&attempt, &amount, &currency); err != nil {
				return err
			}
			if attempt != a.ID || amount != charge.Amount || currency != charge.Currency {
				return payment.ErrUnavailable
			}
			continue
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE payment_attempts SET state='SUCCEEDED' WHERE id=$1", a.ID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE payments SET state='PAID' WHERE id=$1", a.Payment); err != nil {
			return err
		}
		if eligible && orderMatches && charge.Status == "captured" && charge.Amount == r.Total && charge.Currency == r.Currency {
			if err = confirmBooking(ctx, tx, a, chargeID, now); err != nil {
				return err
			}
			eligible, active = false, false
		} else if err = refundCharge(ctx, tx, chargeID); err != nil {
			return err
		}
		a.State = "SUCCEEDED"
	}

	if definitiveFailure && a.State != "SUCCEEDED" && a.State != "FAILED" {
		if _, err = tx.Exec(ctx, "UPDATE payment_attempts SET state='FAILED' WHERE id=$1", a.ID); err != nil {
			return err
		}
		if active {
			if _, err = tx.Exec(ctx, "UPDATE reservations SET payment_failed=true WHERE id=$1", r.ID); err != nil {
				return err
			}
			if eligible && r.PaymentUntil != nil && r.PaymentUntil.After(now) {
				_, err = tx.Exec(ctx, "UPDATE reservations SET state='HELD',protection_until=payment_until WHERE id=$1", r.ID)
				return err
			}
			if err = releaseReservation(ctx, tx, r.ID); err != nil {
				return err
			}
			active = false
		}
	}
	if active && (!r.ProtectionUntil.After(now) || status != "SCHEDULED" || !starts.After(now)) {
		if err = releaseReservation(ctx, tx, r.ID); err != nil {
			return err
		}
		active = false
	}
	if active && a.State == "SUCCEEDED" {
		// The capture could not fund the booking, so release the inventory and track its refund.
		return releaseReservation(ctx, tx, r.ID)
	}
	if active && r.State == "PAYMENT_PENDING" && r.PaymentUntil != nil && !r.PaymentUntil.After(now) {
		_, err = tx.Exec(ctx, "UPDATE reservations SET state='RECONCILING' WHERE id=$1", r.ID)
		return err
	}
	if !active && a.State != "SUCCEEDED" {
		_, err = tx.Exec(ctx, `UPDATE payments SET state='FAILED' WHERE id=$1 AND state='PENDING'
    AND NOT EXISTS(SELECT 1 FROM payment_attempts WHERE payment_id=$1 AND state IN ('INITIATED','UNKNOWN','PENDING'))`, a.Payment)
	}
	return err
}

func releaseReservation(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, `WITH released AS (
  UPDATE reservations SET state='RELEASED' WHERE id=$1 AND state IN `+repository.ActiveStates+` RETURNING id,show_id
 ) UPDATE show_seats s SET reservation_id=NULL FROM released r WHERE s.show_id=r.show_id AND s.reservation_id=r.id`, id)
	if err != nil {
		return err
	}
	return enqueueHoldCancellationNotice(ctx, tx, id)
}

func confirmBooking(ctx context.Context, tx pgx.Tx, a repository.PaymentAttempt, charge int64, now time.Time) error {
	var booking int64
	if _, err := tx.Exec(ctx, "UPDATE reservations SET state='CONVERTED',converted_at=$2 WHERE id=$1", a.Reservation, now); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO bookings(reservation_id,payment_id,payment_attempt_id,charge_id,confirmed_at)
  VALUES($1,$2,$3,$4,$5) RETURNING id`, a.Reservation, a.Payment, a.ID, charge, now).Scan(&booking); err != nil {
		return err
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return err
	}
	if _, err := tx.Exec(logger.WithPrivateDatabaseLogs(ctx), "INSERT INTO tickets(booking_id,token) VALUES($1,$2)", booking, base64.RawURLEncoding.EncodeToString(secret[:])); err != nil {
		return err
	}
	return enqueueBookingNotice(ctx, tx, booking, "confirmation")
}

func enqueueBookingNotice(ctx context.Context, tx pgx.Tx, booking int64, kind string) error {
	if _, err := tx.Exec(ctx, "INSERT INTO booking_notices(booking_id,kind) VALUES($1,$2) ON CONFLICT DO NOTHING", booking, kind); err != nil {
		return err
	}
	return job.Enqueue(ctx, tx, job.Notification, "booking_"+kind, strconv.FormatInt(booking, 10), booking)
}

func refundCharge(ctx context.Context, tx pgx.Tx, charge int64) error {
	key := strconv.FormatInt(charge, 10)
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO refunds(charge_id,receipt) VALUES($1,$2)
  ON CONFLICT(charge_id) DO NOTHING RETURNING id`, charge, "mrs_"+uuid.NewString()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return job.Enqueue(ctx, tx, job.Financial, "refund", key, id)
}
