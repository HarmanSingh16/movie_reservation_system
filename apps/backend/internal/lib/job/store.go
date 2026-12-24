package job

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/harmansingh16/mrs/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Category string

const (
	Financial    Category = "financial"
	Operations   Category = "operations"
	Notification Category = "notification"
)

type Job struct {
	ID, Reference int64
	Kind, Token   string
	Attempts      int
}

func Enqueue(ctx context.Context, tx pgx.Tx, cat Category, kind, key string, id int64) error {
	return EnqueueAfter(ctx, tx, cat, kind, key, id, 0)
}

func EnqueueAfter(ctx context.Context, tx pgx.Tx, cat Category, kind, key string, id int64, delay time.Duration) error {
	_, err := tx.Exec(ctx, `INSERT INTO background_jobs(category,kind,operation_key,reference,next_run)
 VALUES($1,$2,$3,jsonb_build_object('id',$4::bigint),clock_timestamp()+$5::interval) ON CONFLICT(kind,operation_key) DO NOTHING`, cat, kind, key, id, delay)
	return err
}

func Receive(ctx context.Context, tx pgx.Tx, provider, event string, body []byte, cat Category, kind string) error {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO webhook_events(provider,event_id,payload) VALUES($1,$2,$3)
 ON CONFLICT DO NOTHING RETURNING id`, provider, event, body).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return Enqueue(ctx, tx, cat, kind, provider+":"+event, id)
}

func Claim(ctx context.Context, pool *pgxpool.Pool, cat Category) (j Job, err error) {
	j.Token = uuid.NewString()
	err = pool.QueryRow(ctx, `WITH candidate AS (
 SELECT id FROM background_jobs WHERE category=$1 AND
 ((status IN ('PENDING','RETRY_PENDING') AND next_run<=now()) OR
 (status='PROCESSING' AND lease_until<=now()))
 ORDER BY CASE WHEN kind='refund' AND next_run<now()-interval '1 minute' THEN 0
 WHEN kind IN ('reconcile','payment_webhook') THEN 1 ELSE 2 END,next_run,id
 LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE background_jobs j SET status='PROCESSING',lease_token=$2,lease_until=clock_timestamp()+interval '30 seconds'
 FROM candidate c WHERE c.id=j.id RETURNING j.id,j.kind,(reference->>'id')::bigint,j.attempts`, cat, j.Token).Scan(&j.ID, &j.Kind, &j.Reference, &j.Attempts)
	return
}

var ErrStale = errors.New("lost job lease")

type Mutation func(context.Context, pgx.Tx) error
type Result struct {
	Apply             Mutation
	Again             time.Duration
	Failed, Permanent bool
}

func retry(attempt int) time.Duration {
	return rand.N(min(5*time.Second<<min(attempt, 6), 5*time.Minute))
}

// Finish rolls back dependent writes if ownership changed during processing.
func Finish(ctx context.Context, pool *pgxpool.Pool, j Job, r Result) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='500ms'"); err != nil {
			return err
		}
		status, reason, delay, attempts := "COMPLETED", "", r.Again, j.Attempts
		switch {
		case r.Permanent || r.Failed:
			attempts++
			status, reason, delay = "RETRY_PENDING", "processing_failed", retry(j.Attempts)
			if r.Permanent || attempts >= 5 {
				status = "DEAD"
			}
		default:
			if r.Apply != nil {
				if err := r.Apply(ctx, tx); err != nil {
					return err
				}
			}
			if delay > 0 {
				status = "PENDING"
				attempts = 0
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE background_jobs SET status=$3,attempts=$4,
 last_error=nullif($5,''),next_run=clock_timestamp()+$6::interval,
 completed_at=CASE WHEN $3::job_status='COMPLETED' THEN clock_timestamp() END,lease_token=NULL,lease_until=NULL
 WHERE id=$1 AND lease_token=$2 AND status='PROCESSING' AND lease_until>clock_timestamp()`,
			j.ID, j.Token, status, attempts, reason, delay)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrStale
		}
		return nil
	})
}
func Dead(ctx context.Context, db database.DBTX, after int64) ([]Job, error) {
	rows, err := db.Query(ctx, `SELECT id,kind,(reference->>'id')::bigint,attempts FROM background_jobs WHERE status='DEAD' AND id>$1 ORDER BY id LIMIT 100`, after)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (j Job, err error) {
		err = row.Scan(&j.ID, &j.Kind, &j.Reference, &j.Attempts)
		return
	})
}
func Purge(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `DELETE FROM background_jobs WHERE id IN (SELECT id FROM background_jobs
 WHERE status='COMPLETED' AND completed_at<now()-interval '30 days' ORDER BY completed_at LIMIT 100 FOR UPDATE SKIP LOCKED)`)
	return err
}
