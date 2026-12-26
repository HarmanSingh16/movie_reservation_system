package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type OwnerApplication struct {
	ID        int64     `json:"id,string"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type PendingOwnerApplication struct {
	ID        int64     `json:"id,string"`
	UserID    int64     `json:"user_id,string"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	CanReview bool      `json:"can_review"`
}

func LatestOwnerApplication(ctx context.Context, tx pgx.Tx, userID int64) (*OwnerApplication, error) {
	var application OwnerApplication
	err := tx.QueryRow(ctx, `SELECT id,status::text,created_at FROM owner_applications
WHERE user_id=$1 ORDER BY id DESC LIMIT 1`, userID).
		Scan(&application.ID, &application.Status, &application.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &application, nil
}

func PendingOwnerApplications(ctx context.Context, tx pgx.Tx, adminID int64, page Page) (Collection[PendingOwnerApplication], error) {
	rows, err := tx.Query(ctx, `SELECT a.id,a.user_id,u.display_name,a.created_at,a.user_id<>$1
FROM owner_applications a JOIN users u ON u.id=a.user_id
WHERE a.status='PENDING' AND NOT u.suspended AND u.deleted_at IS NULL
ORDER BY a.id LIMIT $2 OFFSET $3`, adminID, page.Limit+1, page.Offset)
	if err != nil {
		return Collection[PendingOwnerApplication]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PendingOwnerApplication])
	if err != nil {
		return Collection[PendingOwnerApplication]{}, err
	}
	return pageOf(items, page)
}
