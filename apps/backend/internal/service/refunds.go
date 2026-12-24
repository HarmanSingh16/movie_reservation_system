package service

import (
	"context"
	"errors"
	"time"

	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/harmansingh16/mrs/internal/lib/payment"
	"github.com/jackc/pgx/v5"
)

func (s *Payments) refund(ctx context.Context, j job.Job) job.Result {
	var charge, receipt, state, providerID string
	var amount int64
	var submitted *time.Time
	err := s.pool.QueryRow(ctx, `SELECT c.provider_id,c.amount,r.receipt,r.state,coalesce(r.provider_refund_id,''),r.submitted_at
  FROM refunds r JOIN payment_charges c ON c.id=r.charge_id WHERE r.id=$1`, j.Reference).
		Scan(&charge, &amount, &receipt, &state, &providerID, &submitted)
	if errors.Is(err, pgx.ErrNoRows) || state == "COMPLETED" || state == "REVIEW" || state == "FAILED" {
		return job.Result{}
	}
	gateway, ok := s.gateway.(payment.SettlementGateway)
	if err != nil || !ok {
		return job.Result{Failed: true}
	}
	results, err := gateway.Refunds(ctx, charge)
	if err != nil {
		return job.Result{Failed: true}
	}
	for _, refund := range results {
		if refund.Receipt == receipt || refund.ID == providerID && providerID != "" {
			return recordRefund(j, charge, refund.Receipt, amount, refund)
		}
	}
	// A full refund issued by the provider or outside this process settles the same charge.
	for _, refund := range results {
		if refund.PaymentID == charge && refund.Amount == amount && refund.ID != "" && (refund.Status == "processed" || refund.Status == "pending") {
			return recordRefund(j, charge, refund.Receipt, amount, refund)
		}
		if refund.Status != "failed" {
			return refundState(j, "", "REVIEW", 0)
		}
	}
	if submitted != nil {
		if time.Since(*submitted) >= 5*time.Minute {
			return refundState(j, "", "REVIEW", 0)
		}
		if !s.retryRefund {
			return job.Result{Again: paymentCheck}
		}
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Record dispatch authorization before the external request and require this lease.
		var id int64
		if err := tx.QueryRow(ctx, `SELECT id FROM background_jobs WHERE id=$1 AND lease_token=$2
    AND status='PROCESSING' AND lease_until>clock_timestamp() FOR UPDATE`, j.ID, j.Token).Scan(&id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE refunds SET submitted_at=coalesce(submitted_at,clock_timestamp()),state='PROCESSING'
    WHERE id=$1 AND (state='PENDING' AND submitted_at IS NULL OR
      $2 AND state='PROCESSING' AND provider_refund_id IS NULL)`, j.Reference, s.retryRefund)
		if err == nil && tag.RowsAffected() != 1 {
			return job.ErrStale
		}
		return err
	})
	if err != nil {
		return job.Result{Failed: true}
	}
	result, err := gateway.CreateRefund(ctx, charge, receipt, amount)
	if err != nil {
		if s.retryRefund {
			return job.Result{Failed: true}
		}
		return job.Result{Again: paymentCheck}
	}
	return recordRefund(j, charge, receipt, amount, result)
}

func recordRefund(j job.Job, charge, receipt string, amount int64, refund payment.Refund) job.Result {
	if refund.ID == "" || refund.PaymentID != charge || refund.Receipt != receipt || refund.Amount != amount {
		return refundState(j, "", "REVIEW", 0)
	}
	switch refund.Status {
	case "processed":
		return refundState(j, refund.ID, "COMPLETED", 0)
	case "failed":
		return refundState(j, refund.ID, "FAILED", 0)
	case "pending":
		return refundState(j, refund.ID, "PROCESSING", paymentCheck)
	default:
		return refundState(j, "", "REVIEW", 0)
	}
}

func refundState(j job.Job, id, state string, again time.Duration) job.Result {
	return job.Result{Again: again, Apply: func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE refunds SET provider_refund_id=coalesce(nullif($2,''),provider_refund_id),state=$3,
   completed_at=CASE WHEN $3::refund_state='COMPLETED' THEN clock_timestamp() END
   WHERE id=$1 AND state IN ('PENDING','PROCESSING') AND (provider_refund_id IS NULL OR $2='' OR provider_refund_id=$2)`, j.Reference, id, state)
		if err == nil && tag.RowsAffected() != 1 {
			return job.ErrStale
		}
		return err
	}}
}

func (s *Payments) financeScan(_ context.Context, _ job.Job) job.Result {
	return job.Result{Again: 5 * time.Minute, Apply: func(ctx context.Context, tx pgx.Tx) error {
		if s.gateway == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO background_jobs(kind,category,operation_key,reference)
   SELECT 'reconcile','financial',a.id::text,jsonb_build_object('id',a.id) FROM payment_attempts a
   WHERE a.state IN ('INITIATED','PENDING','UNKNOWN') AND NOT EXISTS
    (SELECT FROM background_jobs j WHERE j.kind='reconcile' AND j.operation_key=a.id::text)
   ORDER BY a.id LIMIT 100 ON CONFLICT DO NOTHING`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO background_jobs(kind,category,operation_key,reference)
   SELECT 'refund','financial',r.charge_id::text,jsonb_build_object('id',r.id) FROM refunds r
   WHERE r.state IN ('PENDING','PROCESSING') AND NOT EXISTS
    (SELECT FROM background_jobs j WHERE j.kind='refund' AND j.operation_key=r.charge_id::text)
   ORDER BY r.id LIMIT 100 ON CONFLICT DO NOTHING`)
		return err
	}}
}
