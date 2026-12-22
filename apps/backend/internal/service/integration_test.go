//go:build integration

package service_test

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"
	"github.com/sriniously/go-boilerplate/internal/handler"
	"github.com/sriniously/go-boilerplate/internal/lib/job"
	"github.com/sriniously/go-boilerplate/internal/model"
	"github.com/sriniously/go-boilerplate/internal/repository"
	"github.com/sriniously/go-boilerplate/internal/router"
	"github.com/sriniously/go-boilerplate/internal/service"
	fixture "github.com/sriniously/go-boilerplate/internal/testing"
	"github.com/stretchr/testify/require"
	svix "github.com/svix/svix-webhooks/go"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIdentity(t *testing.T) {
	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	ctx, p := context.Background(), db.Pool
	log := zerolog.Nop()
	s := fixture.CreateTestServer(&log, db)
	s.Ready.Store(true)
	s.Config.Auth.WebhookSecret = "whsec_dGVzdA=="
	signer, err := svix.NewWebhook(s.Config.Auth.WebhookSecret)
	require.NoError(t, err)
	a := service.NewAuthService(s)
	services := &service.Services{Auth: a}
	r := router.NewRouter(s, handler.NewHandlers(s, services), services)
	for _, route := range r.Routes() {
		if strings.HasPrefix(route.Path, "/api/v1/") {
			require.Equal(t, "/api/v1/webhooks/clerk", route.Path)
			require.Equal(t, "POST", route.Method)
		}
	}
	send := func(id, subject, kind, name string, ts int, valid bool) {
		body := fmt.Sprintf(`{"type":"user.%s","timestamp":%d,"data":{"id":"%s","first_name":"%s"}}`, kind, ts, subject, name)
		now := time.Now()
		sig, e := signer.Sign(id, now, []byte(body))
		require.NoError(t, e)
		code := 200
		if !valid {
			body += " "
			code = 401
		}
		req := httptest.NewRequest("POST", "/api/v1/webhooks/clerk", strings.NewReader(body))
		req.Header.Set("svix-id", id)
		req.Header.Set("svix-timestamp", fmt.Sprint(now.Unix()))
		req.Header.Set("svix-signature", sig)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, code, w.Code, w.Body.String())
	}
	process := func() {
		for {
			j, e := job.Claim(ctx, p, job.Operations)
			if e == pgx.ErrNoRows {
				return
			}
			require.NoError(t, e)
			res := job.Result{}
			if j.Kind == "clerk_event" {
				res = s.Workers.Handlers[j.Kind](ctx, j)
			}
			require.NoError(t, job.Finish(ctx, p, j, res))
		}
	}
	_, err = a.Apply(ctx, "missing")
	require.ErrorContains(t, err, "provisioning")
	send("invalid", "bad", "created", "", 1, false)
	for _, sub := range []string{"root", "second", "owner", "staff"} {
		send(sub, sub, "created", "original", 1, true)
	}
	send("owner", "owner", "created", "original", 1, true)
	process()
	count := func(query string) int64 { var n int64; require.NoError(t, p.QueryRow(ctx, query).Scan(&n)); return n }
	require.EqualValues(t, 4, count("SELECT count(*) FROM users"))
	require.EqualValues(t, 4, count("SELECT count(*) FROM webhook_events"))
	require.NoError(t, a.Bootstrap(ctx, "root"))
	require.Error(t, a.Bootstrap(ctx, "second"))
	root := count("SELECT id FROM users WHERE clerk_id='root'")
	second := count("SELECT id FROM users WHERE clerk_id='second'")
	staff := count("SELECT id FROM users WHERE clerk_id='staff'")
	require.Error(t, a.SetAdmin(ctx, "staff", second, model.Admin, true))
	require.NoError(t, a.SetAdmin(ctx, "root", second, model.Super, true))
	id, err := a.Apply(ctx, "owner")
	require.NoError(t, err)
	require.NoError(t, a.Review(ctx, "root", id, service.Reject))
	id, err = a.Apply(ctx, "owner")
	require.NoError(t, err)
	require.NoError(t, a.Review(ctx, "root", id, service.Approve))
	venue := count("INSERT INTO cinemas(owner_id) SELECT id FROM users WHERE clerk_id='owner' RETURNING id")
	other := count("INSERT INTO cinemas(owner_id) SELECT id FROM users WHERE clerk_id='second' RETURNING id")
	require.Error(t, a.Assign(ctx, "owner", other, staff, true))
	require.NoError(t, a.Assign(ctx, "owner", venue, staff, true))
	scope := func(v int64) error {
		return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
			actor, e := repository.Principal(ctx, tx, "staff")
			if e != nil {
				return e
			}
			return repository.Scope(ctx, tx, actor, v, model.Verifier)
		})
	}
	require.NoError(t, scope(venue))
	require.Error(t, scope(other))
	require.NoError(t, a.Review(ctx, "root", id, service.Suspend))
	require.Error(t, a.Assign(ctx, "owner", venue, staff, false))
	require.NoError(t, a.Review(ctx, "root", id, service.Approve))
	require.NoError(t, a.Assign(ctx, "owner", venue, staff, false))
	require.Error(t, scope(venue))
	send("update", "owner", "updated", "new", 4, true)
	send("late", "owner", "updated", "old", 2, true)
	send("delete", "staff", "deleted", "", 5, true)
	send("replay", "staff", "created", "resurrected", 1, true)
	process()
	require.EqualValues(t, 1, count("SELECT count(*) FROM users WHERE display_name='new' AND 'OWNER'=ANY(roles)"))
	require.EqualValues(t, 1, count("SELECT count(*) FROM users WHERE clerk_id='staff' AND deleted_at IS NOT NULL"))
	start := make(chan struct{})
	ch := make(chan error, 2)
	for sub, target := range map[string]int64{"root": root, "second": second} {
		go func() { <-start; ch <- a.SetAdmin(ctx, sub, target, model.Super, false) }()
	}
	close(start)
	x, y := <-ch, <-ch
	if x != nil {
		x, y = y, x
	}
	require.NoError(t, x)
	require.ErrorIs(t, y, service.ErrLastSuper)
	require.EqualValues(t, 1, count("SELECT count(*) FROM users WHERE 'SUPER_ADMIN'=ANY(roles)"))
	require.EqualValues(t, 2, count("SELECT count(*) FROM audit_logs WHERE action='assignment'"))
}
