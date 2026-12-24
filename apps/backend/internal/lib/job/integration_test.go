//go:build integration

package job_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/harmansingh16/mrs/internal/lib/job"
	fixture "github.com/harmansingh16/mrs/internal/testing"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestQueue(t *testing.T) {
	db, closeDB := fixture.SetupTestDB(t)
	defer closeDB()
	p, ctx := db.Pool, context.Background()
	// Keep this queue test scoped to the jobs it creates.
	_, err := p.Exec(ctx, "DELETE FROM background_jobs WHERE kind='finance_scan'")
	require.NoError(t, err)
	add := func(tx pgx.Tx) error {
		return job.Receive(ctx, tx, "test", "evt", []byte("{}"), job.Financial, "charge")
	}
	tx, err := p.Begin(ctx)
	require.NoError(t, err)
	require.NoError(t, add(tx))
	require.NoError(t, tx.Rollback(ctx))
	_, err = job.Claim(ctx, p, job.Financial)
	require.ErrorIs(t, err, pgx.ErrNoRows)
	for range 2 {
		require.NoError(t, pgx.BeginFunc(ctx, p, add))
	}
	start := make(chan struct{})
	results := make(chan job.Job, 2)
	for range 2 {
		go func() {
			<-start
			j, e := job.Claim(ctx, p, job.Financial)
			if e != nil && !errors.Is(e, pgx.ErrNoRows) {
				t.Error(e)
			}
			results <- j
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.ID == 0 {
		a, b = b, a
	}
	require.NotZero(t, a.ID)
	require.Zero(t, b.ID)
	exec := func(sql string) { _, e := p.Exec(ctx, sql); require.NoError(t, e) }
	exec("UPDATE background_jobs SET lease_until=now() WHERE status='PROCESSING'")
	j, err := job.Claim(ctx, p, job.Financial)
	require.NoError(t, err)
	require.NotEqual(t, a.Token, j.Token)
	require.ErrorIs(t, job.Finish(ctx, p, a, job.Result{Apply: func(ctx context.Context, tx pgx.Tx) error {
		_, e := tx.Exec(ctx, "DELETE FROM webhook_events")
		return e
	}}), job.ErrStale)
	var count int
	require.NoError(t, p.QueryRow(ctx, "SELECT count(*) FROM webhook_events").Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, job.Finish(ctx, p, j, job.Result{Again: time.Minute}))
	for i := range 5 {
		exec("UPDATE background_jobs SET next_run=now()")
		j, err = job.Claim(ctx, p, job.Financial)
		require.NoError(t, err)
		require.Equal(t, i, j.Attempts)
		require.NoError(t, job.Finish(ctx, p, j, job.Result{Failed: true}))
	}
	exec("INSERT INTO background_jobs(kind,category,operation_key,reference,status,completed_at) VALUES('old','operations','key','{\"id\":1}','COMPLETED',now()-interval '31 days')")
	require.NoError(t, pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error { return job.Purge(ctx, tx) }))
	require.NoError(t, p.QueryRow(ctx, "SELECT count(*) FROM background_jobs WHERE kind='old'").Scan(&count))
	require.Zero(t, count)
	dead, err := job.Dead(ctx, p, 0)
	require.NoError(t, err)
	require.Len(t, dead, 1)
}

func TestDrain(t *testing.T) {
	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	ctx, p := context.Background(), db.Pool
	require.NoError(t, pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		for _, key := range []string{"first", "second"} {
			if err := job.Enqueue(ctx, tx, job.Operations, "hold", key, 1); err != nil {
				return err
			}
		}
		return nil
	}))
	started, release := make(chan struct{}), make(chan struct{})
	log := zerolog.Nop()
	w := job.Workers{Pool: p, Log: &log, Handlers: map[string]job.Handler{"hold": func(ctx context.Context, j job.Job) job.Result {
		close(started)
		select {
		case <-ctx.Done():
			return job.Result{Failed: true}
		case <-release:
			return job.Result{}
		}
	}}}
	w.Start()
	defer w.Wait()
	defer w.Stop()
	select {
	case <-started:
	case <-time.After(8 * time.Second):
		t.Fatal("worker did not claim")
	}
	w.Stop()
	close(release)
	w.Wait()
	var statuses []string
	require.NoError(t, p.QueryRow(ctx, "SELECT array_agg(status::text ORDER BY id) FROM background_jobs WHERE kind='hold'").Scan(&statuses))
	require.Equal(t, []string{"COMPLETED", "PENDING"}, statuses)
}
