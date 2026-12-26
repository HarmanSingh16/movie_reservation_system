package service

import (
	"context"
	"errors"

	"github.com/harmansingh16/mrs/internal/model"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
)

var ErrLastSuper = errors.New("cannot remove last active super admin")

type WorkspaceAccess struct {
	Workspaces      []string `json:"workspaces"`
	CanManageAdmins bool     `json:"can_manage_admins"`
}

func (a *AuthService) Workspaces(ctx context.Context, subject string) (out WorkspaceAccess, err error) {
	out.Workspaces = make([]string, 0, 3)
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, a.server.DB.Pool, options, func(tx pgx.Tx) error {
		p, err := repository.ReadPrincipal(ctx, tx, subject)
		if err != nil {
			return err
		}
		if p.Has(model.Owner) {
			out.Workspaces = append(out.Workspaces, "owner")
		}
		if p.Has(model.Verifier) {
			var assigned bool
			err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM verifier_assignments WHERE user_id=$1)", p.ID).Scan(&assigned)
			if err != nil {
				return err
			}
			if assigned {
				out.Workspaces = append(out.Workspaces, "verifier")
			}
		}
		if p.Has(model.Admin) {
			out.Workspaces = append(out.Workspaces, "admin")
		}
		out.CanManageAdmins = p.Has(model.Super)
		return nil
	})
	return
}

func requireSuper(ctx context.Context, tx pgx.Tx) error {
	// Run after the tentative removal. Under Read Committed, the check below
	// sees any removal that committed while this transaction waited for the guard.
	if err := repository.Guard(ctx, tx); err != nil {
		return err
	}
	ok, err := repository.HasSuper(ctx, tx)
	if err != nil {
		return err
	}
	if !ok {
		return ErrLastSuper
	}
	return nil
}

// Subject must come from a verified identity. The HTTP adapter remains gated.
func (a *AuthService) change(ctx context.Context, subject string, fn func(pgx.Tx, model.Principal) error) error {
	return pgx.BeginFunc(ctx, a.server.DB.Pool, func(tx pgx.Tx) error {
		if err := repository.SetLockTimeout(ctx, tx); err != nil {
			return err
		}
		actor, err := repository.Principal(ctx, tx, subject)
		if err != nil {
			return err
		}
		return fn(tx, actor)
	})
}
func (a *AuthService) Bootstrap(ctx context.Context, subject string) error {
	return a.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		// Serialize concurrent first-admin requests independently of revocations.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('movie-reservation/bootstrap-super-admin', 0))"); err != nil {
			return err
		}
		ok, err := repository.HasSuper(ctx, tx)
		if err != nil {
			return err
		}
		if ok {
			return repository.Denied
		}
		return role(ctx, tx, 0, p.ID, model.Super, true)
	})
}
func role(ctx context.Context, tx pgx.Tx, actor, target int64, r model.Role, on bool) error {
	var active bool
	err := tx.QueryRow(ctx, `UPDATE users SET roles=CASE WHEN $3 THEN array_append(roles,$2::app_role) ELSE array_remove(roles,$2::app_role) END
 WHERE id=$1 AND deleted_at IS NULL AND ($2::app_role=ANY(roles))<>$3 AND (NOT suspended OR NOT $3)
 RETURNING NOT suspended`, target, r, on).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.Denied
	}
	if err != nil {
		return err
	}
	if r == model.Super && !on && active {
		if err := requireSuper(ctx, tx); err != nil {
			return err
		}
	}
	if err := repository.Audit(ctx, tx, actor, "role", "user", target, map[string]any{"role": r, "enabled": on}); err != nil {
		return err
	}
	return syncRoles(ctx, tx, target)
}
func (a *AuthService) SetAdmin(ctx context.Context, subject string, target int64, r model.Role, on bool) error {
	return a.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		if !p.Has(model.Super) || (r != model.Super && r != model.Admin) {
			return repository.Denied
		}
		return role(ctx, tx, p.ID, target, r, on)
	})
}
func (a *AuthService) SetSuspended(ctx context.Context, subject string, target int64, on bool) error {
	return a.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		if !p.Has(model.Admin) {
			return repository.Denied
		}
		var super bool
		err := tx.QueryRow(ctx, `UPDATE users SET suspended=$2 WHERE id=$1 AND deleted_at IS NULL AND suspended<>$2 AND ($3 OR NOT roles && '{ADMIN,SUPER_ADMIN}'::app_role[])
 RETURNING 'SUPER_ADMIN'=ANY(roles)`, target, on, p.Has(model.Super)).Scan(&super)
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.Denied
		}
		if err != nil {
			return err
		}
		if super && on {
			if err := requireSuper(ctx, tx); err != nil {
				return err
			}
		}
		if err := repository.Audit(ctx, tx, p.ID, "suspension", "user", target, map[string]bool{"suspended": on}); err != nil {
			return err
		}
		return syncRoles(ctx, tx, target)
	})
}
func (a *AuthService) Apply(ctx context.Context, subject string) (int64, error) {
	var id int64
	err := a.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		return tx.QueryRow(ctx, "INSERT INTO owner_applications(user_id) VALUES($1) RETURNING id", p.ID).Scan(&id)
	})
	return id, err
}

type Decision string

const (
	Approve Decision = "APPROVED"
	Reject  Decision = "REJECTED"
	Suspend Decision = "SUSPENDED"
)

func (a *AuthService) Review(ctx context.Context, subject string, id int64, next Decision) error {
	return a.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		if !p.Has(model.Admin) {
			return repository.Denied
		}
		var target int64
		var prev string
		err := tx.QueryRow(ctx, "SELECT user_id,status::text FROM owner_applications WHERE id=$1 FOR UPDATE", id).Scan(&target, &prev)
		if err != nil {
			return err
		}
		valid := prev == "PENDING" && (next == Approve || next == Reject) || prev == string(Approve) && next == Suspend || prev == string(Suspend) && next == Approve
		if !valid || target == p.ID {
			return repository.Denied
		}
		if _, err = tx.Exec(ctx, "UPDATE owner_applications SET status=$2 WHERE id=$1", id, next); err != nil {
			return err
		}
		if next != Reject {
			if err = role(ctx, tx, p.ID, target, model.Owner, next == Approve); err != nil {
				return err
			}
		}
		return repository.Audit(ctx, tx, p.ID, "review", "application", id, map[string]any{"from": prev, "to": next})
	})
}
func (a *AuthService) Assign(ctx context.Context, subject string, venue, target int64, on bool) error {
	return pgx.BeginFunc(ctx, a.server.DB.Pool, func(tx pgx.Tx) error {
		if err := repository.SetLockTimeout(ctx, tx); err != nil {
			return err
		}
		// Serialize writes to this user's assignments before touching any venue.
		var has bool
		err := tx.QueryRow(ctx, "SELECT 'VERIFIER'=ANY(roles) FROM users WHERE id=$1 AND deleted_at IS NULL FOR NO KEY UPDATE", target).Scan(&has)
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.Denied
		}
		if err != nil {
			return err
		}
		p, err := repository.ReadPrincipal(ctx, tx, subject)
		if err != nil {
			return err
		}
		if err := repository.Scope(ctx, tx, p, venue, model.Owner); err != nil {
			return err
		}
		sql := "DELETE FROM verifier_assignments WHERE cinema_id=$1 AND user_id=$2"
		if on {
			sql = "INSERT INTO verifier_assignments(cinema_id,user_id) SELECT $1,id FROM users WHERE id=$2 AND deleted_at IS NULL AND NOT suspended ON CONFLICT DO NOTHING"
		}
		tag, err := tx.Exec(ctx, sql, venue, target)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return repository.Denied
		}
		var needed bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM verifier_assignments WHERE user_id=$1)", target).Scan(&needed)
		if err != nil {
			return err
		}
		if has != needed {
			if err = role(ctx, tx, p.ID, target, model.Verifier, needed); err != nil {
				return err
			}
		}
		return repository.Audit(ctx, tx, p.ID, "assignment", "cinema", venue, map[string]any{"user": target, "enabled": on})
	})
}
func (a *AuthService) Requeue(ctx context.Context, subject string, id int64) error {
	return a.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		if !p.Has(model.Admin) {
			return repository.Denied
		}
		tag, err := tx.Exec(ctx, "UPDATE background_jobs SET status='PENDING',attempts=0,next_run=now(),last_error=NULL WHERE id=$1 AND status='DEAD'", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return repository.Denied
		}
		return repository.Audit(ctx, tx, p.ID, "requeue", "job", id, map[string]string{"from": "DEAD"})
	})
}
