package job

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/harmansingh16/mrs/internal/logger"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
)

type Handler func(context.Context, Job) Result
type Workers struct {
	Pool     *pgxpool.Pool
	Log      *zerolog.Logger
	Handlers map[string]Handler
	stop     context.CancelFunc
	wg       sync.WaitGroup
}

func (w *Workers) Start() {
	ctx, cancel := context.WithCancel(logger.WithQuietDatabaseLogs(context.Background()))
	w.stop = cancel
	for cat, n := range map[Category]int{Financial: 2, Operations: 1, Notification: 2} {
		for range n {
			w.wg.Add(1)
			go w.poll(ctx, cat)
		}
	}
}
func (w *Workers) Stop() {
	if w.stop != nil {
		w.stop()
	}
}
func (w *Workers) Wait() { w.wg.Wait() }
func (w *Workers) poll(ctx context.Context, cat Category) {
	defer w.wg.Done()
	const base = 250 * time.Millisecond
	delay := base
	for ctx.Err() == nil {
		claimCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		j, err := Claim(claimCtx, w.Pool, cat)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				w.Log.Warn().Str("category", string(cat)).Msg("job claim failed")
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(base + rand.N(delay-base+1)):
			}
			delay = min(5*time.Second, delay*2)
			continue
		}
		delay = base
		w.run(j)
	}
}
func (w *Workers) run(j Job) {
	ctx, cancel := context.WithTimeout(logger.WithQuietDatabaseLogs(context.Background()), 20*time.Second)
	defer cancel()
	r := Result{Permanent: true}
	if j.Kind == "retention" {
		r = Result{Apply: Purge, Again: 24 * time.Hour}
	} else if h := w.Handlers[j.Kind]; h != nil {
		r = h(ctx, j)
	}
	err := Finish(ctx, w.Pool, j, r)
	if err != nil && !errors.Is(err, ErrStale) {
		w.Log.Warn().Int64("job_id", j.ID).Msg("job transaction failed")
		if ctx.Err() == nil && r.Apply != nil {
			_ = Finish(ctx, w.Pool, j, Result{Failed: true})
		}
	}
}
