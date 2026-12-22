package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/jackc/pgx/v5"
	"github.com/sriniously/go-boilerplate/internal/lib/job"
	"github.com/sriniously/go-boilerplate/internal/repository"
	"github.com/sriniously/go-boilerplate/internal/server"
	"time"
)

type AuthService struct{ server *server.Server }

func NewAuthService(s *server.Server) *AuthService {
	if s.Config.Auth.SecretKey != "" {
		clerk.SetKey(s.Config.Auth.SecretKey)
	}
	a := &AuthService{s}
	if s.Workers.Handlers == nil {
		s.Workers.Handlers = map[string]job.Handler{}
	}
	s.Workers.Handlers["clerk_event"] = a.process
	s.Workers.Handlers["clerk_roles"] = a.publish
	return a
}

type event struct {
	Type string `json:"type"`
	Time int64  `json:"timestamp"`
	Data struct {
		ID      string `json:"id"`
		Name    string `json:"first_name"`
		Updated int64  `json:"updated_at"`
	} `json:"data"`
}

var ErrEvent = errors.New("invalid identity event")

func (a *AuthService) Receive(ctx context.Context, id string, raw []byte) error {
	var e event
	if json.Unmarshal(raw, &e) != nil || id == "" || e.Data.ID == "" || e.Time <= 0 {
		return ErrEvent
	}
	switch e.Type {
	case "user.created", "user.updated", "user.deleted":
	default:
		return ErrEvent
	}
	// Keep only fields needed for provisioning.
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, a.server.DB.Pool, func(tx pgx.Tx) error { return job.Receive(ctx, tx, "clerk", id, body, job.Operations, "clerk_event") })
}
func syncRoles(ctx context.Context, tx pgx.Tx, id int64) error {
	var key string
	if err := tx.QueryRow(ctx, "SELECT pg_current_xact_id()::text").Scan(&key); err != nil {
		return err
	}
	return job.Enqueue(ctx, tx, job.Operations, "clerk_roles", fmt.Sprintf("%d:%s", id, key), id)
}
func (a *AuthService) process(_ context.Context, j job.Job) job.Result {
	return job.Result{Apply: func(ctx context.Context, tx pgx.Tx) error {
		if err := repository.Guard(ctx, tx); err != nil {
			return err
		}
		var e event
		err := tx.QueryRow(ctx, "UPDATE webhook_events SET processed_at=now() WHERE id=$1 AND provider='clerk' AND processed_at IS NULL RETURNING payload", j.Reference).Scan(&e)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		deleted := e.Type == "user.deleted"
		if deleted {
			e.Data.Name = ""
		}
		if e.Data.Updated == 0 {
			e.Data.Updated = e.Time
		}
		var id int64
		var super, existing bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE clerk_id=$1)", e.Data.ID).Scan(&existing)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO users(clerk_id,display_name,profile_time,deleted_at)
 VALUES($1,$2,$3,CASE WHEN $4 THEN now() END)
 ON CONFLICT(clerk_id) DO UPDATE SET display_name=excluded.display_name,profile_time=excluded.profile_time,deleted_at=excluded.deleted_at
 WHERE users.deleted_at IS NULL AND ($4 OR users.profile_time<excluded.profile_time)
 RETURNING id,'SUPER_ADMIN'=ANY(roles)`, e.Data.ID, e.Data.Name, e.Data.Updated, deleted).Scan(&id, &super)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if deleted {
			if super {
				if err := requireSuper(ctx, tx); err != nil {
					return err
				}
			}
			return repository.Audit(ctx, tx, 0, "clerk.deleted", "user", id, map[string]int64{"event": j.Reference})
		}
		// Publishing changes metadata and can itself trigger user.updated.
		if existing {
			return nil
		}
		return syncRoles(ctx, tx, id)
	}}
}
func (a *AuthService) publish(ctx context.Context, j job.Job) job.Result {
	var subject string
	var roles []string
	err := a.server.DB.Pool.QueryRow(ctx, "SELECT clerk_id,CASE WHEN suspended THEN '{}'::text[] ELSE roles::text[] END FROM users WHERE id=$1 AND deleted_at IS NULL", j.Reference).Scan(&subject, &roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return job.Result{}
	}
	if err != nil || a.server.Config.Auth.SecretKey == "" {
		return job.Result{Failed: true}
	}
	raw, err := json.Marshal(map[string][]string{"roles": roles})
	if err != nil {
		return job.Result{Permanent: true}
	}
	metadata := json.RawMessage(raw)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err = user.UpdateMetadata(ctx, subject, &user.UpdateMetadataParams{PublicMetadata: &metadata})
	return job.Result{Failed: err != nil}
}
