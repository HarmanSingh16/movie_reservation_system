package service

import (
	"context"
	"errors"
	"strconv"

	"github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/harmansingh16/mrs/internal/lib/email"
	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/jackc/pgx/v5"
)

func commerceNotice(auth *AuthService, mail *email.Client, kind string) job.Handler {
	return func(ctx context.Context, j job.Job) job.Result {
		var subject string
		query := `SELECT u.clerk_id FROM booking_notices n
    JOIN bookings b ON b.id=n.booking_id JOIN reservations r ON r.id=b.reservation_id JOIN users u ON u.id=r.user_id
    WHERE n.booking_id=$1 AND n.kind=$2 AND n.sent_at IS NULL`
		args := []any{j.Reference, kind}
		finish := "UPDATE booking_notices SET sent_at=clock_timestamp() WHERE booking_id=$1 AND kind=$2 AND sent_at IS NULL"
		if kind == "show_hold_cancelled" {
			query = `SELECT u.clerk_id FROM show_hold_notices n JOIN reservations r ON r.id=n.reservation_id
    JOIN users u ON u.id=r.user_id WHERE n.reservation_id=$1 AND n.sent_at IS NULL`
			args = args[:1]
			finish = "UPDATE show_hold_notices SET sent_at=clock_timestamp() WHERE reservation_id=$1 AND sent_at IS NULL"
		}
		err := auth.server.DB.Pool.QueryRow(ctx, query, args...).Scan(&subject)
		if errors.Is(err, pgx.ErrNoRows) {
			return job.Result{}
		}
		if err != nil || auth.server.Config.Auth.SecretKey == "" || auth.server.Config.Integration.ResendAPIKey == "" {
			return job.Result{Failed: true}
		}
		account, err := user.Get(ctx, subject)
		if err != nil {
			return job.Result{Failed: true}
		}
		if account.PrimaryEmailAddressID == nil {
			return job.Result{Permanent: true}
		}
		for _, address := range account.EmailAddresses {
			if address.ID != *account.PrimaryEmailAddressID {
				continue
			}
			if err := mail.SendCommerceNotice(ctx, address.EmailAddress, strconv.FormatInt(j.Reference, 10), kind); err != nil {
				return job.Result{Failed: true}
			}
			return job.Result{Apply: func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, finish, args...)
				return err
			}}
		}
		return job.Result{Permanent: true}
	}
}
