package service

import (
	"context"
	"strconv"
	"time"

	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/harmansingh16/mrs/internal/model"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
)

type CancellationProgress struct {
	Phase           string `json:"phase"`
	Holds           int64  `json:"processed_holds"`
	Attempts        int64  `json:"processed_attempts"`
	Bookings        int64  `json:"processed_bookings"`
	Unresolved      int64  `json:"unresolved_attempts"`
	RefundPending   int64  `json:"pending_refunds"`
	RefundCompleted int64  `json:"completed_refunds"`
	Exceptions      int64  `json:"exceptions"`
}

func (a *Admission) CancelShow(ctx context.Context, subject string, show int64) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='1s'"); err != nil {
			return err
		}
		s, err := lockShow(ctx, tx, show, true)
		if err != nil {
			return err
		}
		p, err := repository.Principal(ctx, tx, subject)
		if err != nil {
			return err
		}
		if err = repository.Scope(ctx, tx, p, s.cinema, model.Owner); err != nil {
			return err
		}
		if s.status == "CANCELLED" {
			return nil
		}
		if s.status != "SCHEDULED" {
			return cancellationClosed
		}
		if _, err = tx.Exec(ctx, "UPDATE shows SET status='CANCELLED' WHERE id=$1", show); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO show_cancellations(show_id) VALUES($1)", show); err != nil {
			return err
		}
		if err = repository.Audit(ctx, tx, p.ID, "show.cancelled", "show", show, map[string]string{"state": "CANCELLED"}); err != nil {
			return err
		}
		return job.Enqueue(ctx, tx, job.Operations, "show_cancellation", strconv.FormatInt(show, 10), show)
	})
}

func (a *Admission) CancellationStatus(ctx context.Context, subject string, show int64) (out CancellationProgress, err error) {
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := repository.SetLockTimeout(ctx, tx); err != nil {
			return err
		}
		s, err := lockShow(ctx, tx, show, false)
		if err != nil {
			return err
		}
		p, err := repository.ReadPrincipal(ctx, tx, subject)
		if err != nil {
			return err
		}
		if err = repository.Scope(ctx, tx, p, s.cinema, model.Owner); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `WITH attempts AS (
    SELECT a.id,a.state FROM payment_attempts a JOIN payments p ON p.id=a.payment_id
    JOIN reservations r ON r.id=p.reservation_id WHERE r.show_id=$1
   ), refund_progress AS (
    SELECT f.id,c.id AS charge,f.state FROM attempts a JOIN payment_charges c ON c.payment_attempt_id=a.id
    JOIN refunds f ON f.charge_id=c.id
   )
   SELECT phase,processed_holds,processed_attempts,processed_bookings,
    (SELECT count(*) FROM attempts WHERE state IN ('INITIATED','PENDING','UNKNOWN')),
    (SELECT count(*) FROM refund_progress WHERE state IN ('PENDING','PROCESSING')),
    (SELECT count(*) FROM refund_progress WHERE state='COMPLETED'),
    (SELECT count(*) FROM refund_progress WHERE state IN ('FAILED','REVIEW') OR EXISTS (
      SELECT FROM background_jobs j WHERE j.kind='refund' AND j.operation_key=refund_progress.charge::text AND j.status='DEAD'))+
    (SELECT count(*) FROM attempts a JOIN background_jobs j ON j.kind='reconcile' AND j.operation_key=a.id::text
      WHERE j.status='DEAD' AND a.state IN ('INITIATED','PENDING','UNKNOWN'))+
    (SELECT count(*) FROM bookings b JOIN reservations r ON r.id=b.reservation_id JOIN background_jobs j
     ON j.kind='booking_cancellation' AND j.operation_key=b.id::text WHERE r.show_id=$1 AND j.status='DEAD')+
    (SELECT count(*) FROM reservations r JOIN background_jobs j
     ON j.kind='show_hold_cancelled' AND j.operation_key=r.id::text WHERE r.show_id=$1 AND j.status='DEAD')+
    (SELECT count(*) FROM background_jobs j WHERE j.kind='show_cancellation' AND j.operation_key=$1::text AND j.status='DEAD')
    FROM show_cancellations WHERE show_id=$1`, show).
			Scan(&out.Phase, &out.Holds, &out.Attempts, &out.Bookings, &out.Unresolved, &out.RefundPending, &out.RefundCompleted, &out.Exceptions)
	})
	return
}

func (a *Admission) cancellationBatch(ctx context.Context, j job.Job) job.Result {
	var phase string
	if err := a.pool.QueryRow(ctx, "SELECT phase FROM show_cancellations WHERE show_id=$1", j.Reference).Scan(&phase); err != nil {
		return job.Result{Failed: true}
	}
	if phase == "complete" {
		return job.Result{}
	}
	return job.Result{Again: 10 * time.Millisecond, Apply: func(ctx context.Context, tx pgx.Tx) error {
		if _, err := lockShow(ctx, tx, j.Reference, true); err != nil {
			return err
		}
		// The exclusive show lock excludes checkout, settlement, admission and customer cancellation.
		var after int64
		if err := tx.QueryRow(ctx, "SELECT phase,cursor_id FROM show_cancellations WHERE show_id=$1 FOR UPDATE", j.Reference).Scan(&phase, &after); err != nil {
			return err
		}
		var query, next, column string
		switch phase {
		case "holds":
			query = `SELECT id FROM reservations WHERE show_id=$1 AND id>$2 AND state IN ` + repository.ActiveStates + ` ORDER BY id LIMIT 25`
			next, column = "attempts", "processed_holds"
		case "attempts":
			query = `SELECT a.id FROM payment_attempts a JOIN payments p ON p.id=a.payment_id
    JOIN reservations r ON r.id=p.reservation_id WHERE r.show_id=$1 AND a.id>$2
    AND a.state IN ('INITIATED','PENDING','UNKNOWN') ORDER BY a.id LIMIT 25`
			next, column = "bookings", "processed_attempts"
		case "bookings":
			query = `SELECT b.id FROM bookings b JOIN reservations r ON r.id=b.reservation_id WHERE r.show_id=$1 AND b.id>$2
    AND b.cancelled_at IS NULL ORDER BY b.id LIMIT 25`
			next, column = "complete", "processed_bookings"
		default:
			return nil
		}
		rows, err := tx.Query(ctx, query, j.Reference, after)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			_, err = tx.Exec(ctx, "UPDATE show_cancellations SET phase=$2,cursor_id=0 WHERE show_id=$1", j.Reference, next)
			return err
		}
		for _, id := range ids {
			switch phase {
			case "holds":
				err = releaseReservation(ctx, tx, id)
			case "attempts":
				key := strconv.FormatInt(id, 10)
				err = job.Enqueue(ctx, tx, job.Financial, "reconcile", key, id)
				if err == nil {
					_, err = tx.Exec(ctx, `UPDATE background_jobs SET next_run=clock_timestamp()
       WHERE kind='reconcile' AND operation_key=$1 AND status IN ('PENDING','RETRY_PENDING')`, key)
				}
			case "bookings":
				var reservation, charge int64
				err = tx.QueryRow(ctx, "SELECT reservation_id,charge_id FROM bookings WHERE id=$1 FOR UPDATE", id).Scan(&reservation, &charge)
				if err == nil {
					err = cancelFundedBooking(ctx, tx, id, reservation, charge)
				}
			}
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE show_cancellations SET cursor_id=$2,"+column+"="+column+"+$3 WHERE show_id=$1", j.Reference, ids[len(ids)-1], len(ids))
		return err
	}}
}

func enqueueHoldCancellationNotice(ctx context.Context, tx pgx.Tx, id int64) error {
	tag, err := tx.Exec(ctx, `INSERT INTO show_hold_notices(reservation_id)
  SELECT r.id FROM reservations r JOIN show_cancellations sc ON sc.show_id=r.show_id
  WHERE r.id=$1 AND r.state IN ('RELEASED','EXPIRED') AND r.protection_until>sc.accepted_at ON CONFLICT DO NOTHING`, id)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return job.Enqueue(ctx, tx, job.Notification, "show_hold_cancelled", strconv.FormatInt(id, 10), id)
}
