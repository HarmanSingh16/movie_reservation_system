//go:build integration

package service_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/harmansingh16/mrs/internal/handler"
	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/harmansingh16/mrs/internal/model"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/harmansingh16/mrs/internal/router"
	"github.com/harmansingh16/mrs/internal/service"
	fixture "github.com/harmansingh16/mrs/internal/testing"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	svix "github.com/svix/svix-webhooks/go"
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
	public := map[string]string{
		"/api/v1/webhooks/clerk":     "POST",
		"/api/v1/account/workspaces": "GET",
		"/api/v1/movies":             "GET", "/api/v1/cinemas": "GET",
		"/api/v1/shows": "GET", "/api/v1/shows/:id/seats": "GET",
	}
	for _, route := range r.Routes() {
		if strings.HasPrefix(route.Path, "/api/v1/") {
			require.Equal(t, public[route.Path], route.Method)
			delete(public, route.Path)
		}
	}
	require.Empty(t, public)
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
	checkWorkspaces := func(subject string, super bool, keys ...string) {
		t.Helper()
		out, err := a.Workspaces(ctx, subject)
		require.NoError(t, err)
		require.Equal(t, super, out.CanManageAdmins)
		require.NotNil(t, out.Workspaces)
		require.ElementsMatch(t, keys, out.Workspaces)
	}
	checkWorkspaces("staff", false)
	checkWorkspaces("owner", false, "owner")
	require.NoError(t, a.SetAdmin(ctx, "root", second, model.Admin, true))
	checkWorkspaces("second", true, "admin")
	venue := count("INSERT INTO cinemas(owner_id) SELECT id FROM users WHERE clerk_id='owner' RETURNING id")
	other := count("INSERT INTO cinemas(owner_id) SELECT id FROM users WHERE clerk_id='second' RETURNING id")
	require.Error(t, a.Assign(ctx, "owner", other, staff, true))
	require.NoError(t, a.Assign(ctx, "owner", venue, staff, true))
	checkWorkspaces("staff", false, "verifier")
	checkWorkspaces("owner", false, "owner")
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
	_, err = p.Exec(ctx, "UPDATE users SET roles='{CUSTOMER,VERIFIER}' WHERE id=$1", staff)
	require.NoError(t, err)
	checkWorkspaces("staff", false)
	require.NoError(t, a.SetSuspended(ctx, "root", staff, true))
	_, err = a.Workspaces(ctx, "staff")
	require.Same(t, repository.Denied, err)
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

func TestVerifierAssignmentsLockByTarget(t *testing.T) {
	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	log := zerolog.Nop()
	a := service.NewAuthService(fixture.CreateTestServer(&log, db))

	addUser := func(subject string, roles []string) int64 {
		var id int64
		err := db.Pool.QueryRow(ctx, `INSERT INTO users(clerk_id, display_name, profile_time, roles)
 VALUES ($1, '', 0, $2::text[]::app_role[]) RETURNING id`, subject, roles).Scan(&id)
		require.NoError(t, err)
		return id
	}
	addVenue := func(owner int64) int64 {
		var id int64
		require.NoError(t, db.Pool.QueryRow(ctx, "INSERT INTO cinemas(owner_id) VALUES ($1) RETURNING id", owner).Scan(&id))
		return id
	}
	alice := addUser("alice", []string{"CUSTOMER", "OWNER"})
	bob := addUser("bob", []string{"CUSTOMER", "OWNER"})
	staff := addUser("staff", []string{"CUSTOMER"})
	otherStaff := addUser("other-staff", []string{"CUSTOMER"})
	first := addVenue(alice)
	second := addVenue(bob)

	// An unrelated privilege change and user write must not block this assignment.
	blocker, err := db.Pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback(ctx) }()
	require.NoError(t, repository.Guard(ctx, blocker))
	_, err = blocker.Exec(ctx, "SELECT id FROM users WHERE id IN ($1,$2) FOR NO KEY UPDATE", alice, otherStaff)
	require.NoError(t, err)
	require.NoError(t, a.Assign(ctx, "alice", first, staff, true))
	require.NoError(t, a.Assign(ctx, "bob", second, staff, true))
	require.NoError(t, blocker.Rollback(ctx))

	// Concurrent revocations from two venues must remove the shared role after the last assignment.
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() { <-start; results <- a.Assign(ctx, "alice", first, staff, false) }()
	go func() { <-start; results <- a.Assign(ctx, "bob", second, staff, false) }()
	close(start)
	require.NoError(t, <-results)
	require.NoError(t, <-results)

	var remaining int
	var hasRole bool
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT 'VERIFIER'=ANY(roles),
 (SELECT count(*) FROM verifier_assignments WHERE user_id=$1) FROM users WHERE id=$1`, staff).Scan(&hasRole, &remaining))
	require.Zero(t, remaining)
	require.False(t, hasRole)
}
