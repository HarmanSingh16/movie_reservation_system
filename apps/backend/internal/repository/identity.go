package repository

import (
	"context"
	"errors"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/model"
	"github.com/jackc/pgx/v5"
)

var Denied = errs.NewForbiddenError("Access denied", false)

func SetLockTimeout(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SET LOCAL lock_timeout='500ms'")
	return err
}

func Guard(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT singleton FROM privilege_guard FOR UPDATE")
	return err
}

func Principal(ctx context.Context, tx pgx.Tx, subject string) (p model.Principal, err error) {
	return scanPrincipal(tx.QueryRow(ctx, principalQuery+" FOR NO KEY UPDATE", subject))
}

func ReadPrincipal(ctx context.Context, tx pgx.Tx, subject string) (model.Principal, error) {
	return scanPrincipal(tx.QueryRow(ctx, principalQuery, subject))
}

const principalQuery = "SELECT id, roles::text[], suspended OR deleted_at IS NOT NULL FROM users WHERE clerk_id=$1"

func scanPrincipal(row pgx.Row) (p model.Principal, err error) {
	var disabled bool
	err = row.Scan(&p.ID, &p.Roles, &disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		err = &errs.HTTPError{Status: 409, Code: "ACCOUNT_PROVISIONING_PENDING", Message: "Account provisioning pending"}
	}
	if disabled {
		err = Denied
	}
	return
}
func Audit(ctx context.Context, tx pgx.Tx, actor int64, action, resource string, id int64, details any) error {
	_, err := tx.Exec(ctx, "INSERT INTO audit_logs(actor_id,action,resource,resource_id,details) VALUES(nullif($1::bigint,0),$2,$3,$4,$5)", actor, action, resource, id, details)
	return err
}
func HasSuper(ctx context.Context, tx pgx.Tx) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE 'SUPER_ADMIN'=ANY(roles) AND NOT suspended AND deleted_at IS NULL)").Scan(&ok)
	return ok, err
}
func Scope(ctx context.Context, tx pgx.Tx, p model.Principal, venue int64, role model.Role) error {
	if !p.Has(role) {
		return Denied
	}
	var sql string
	switch role {
	case model.Owner:
		sql = "SELECT id FROM cinemas WHERE id=$1 AND owner_id=$2 FOR SHARE"
	case model.Verifier:
		sql = "SELECT cinema_id FROM verifier_assignments WHERE cinema_id=$1 AND user_id=$2 FOR SHARE"
	default:
		return Denied
	}
	var id int64
	err := tx.QueryRow(ctx, sql, venue, p.ID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Denied
	}
	return err
}
