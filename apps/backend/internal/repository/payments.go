package repository

import (
	"context"
	"time"

	"github.com/harmansingh16/mrs/internal/database"
	"github.com/harmansingh16/mrs/internal/lib/payment"
	"github.com/jackc/pgx/v5"
)

type PaymentReservation struct {
	ID, Show, User, Total      int64
	Currency, State            string
	HoldUntil, ProtectionUntil time.Time
	PaymentUntil               *time.Time
}

func LockPaymentReservation(ctx context.Context, tx pgx.Tx, id int64) (v PaymentReservation, err error) {
	err = tx.QueryRow(ctx, `SELECT id,show_id,user_id,total,currency,state,hold_until,protection_until,payment_until
 FROM reservations WHERE id=$1 FOR UPDATE`, id).Scan(&v.ID, &v.Show, &v.User, &v.Total, &v.Currency, &v.State, &v.HoldUntil, &v.ProtectionUntil, &v.PaymentUntil)
	return
}

type PaymentAttempt struct {
	ID, Payment, Reservation int64
	Order                    payment.Order
	State                    string
	OrderValid               bool
}

const attemptFields = "a.id,a.payment_id,p.reservation_id,coalesce(a.order_id,''),a.receipt,r.total,r.currency,a.state,a.order_valid"

func readAttempt(row pgx.Row) (a PaymentAttempt, err error) {
	err = row.Scan(&a.ID, &a.Payment, &a.Reservation, &a.Order.ID, &a.Order.Receipt, &a.Order.Amount, &a.Order.Currency, &a.State, &a.OrderValid)
	return
}

func UnresolvedAttempt(ctx context.Context, tx pgx.Tx, id int64) (PaymentAttempt, error) {
	return readAttempt(tx.QueryRow(ctx, "SELECT "+attemptFields+` FROM payment_attempts a
 JOIN payments p ON p.id=a.payment_id JOIN reservations r ON r.id=p.reservation_id
 WHERE p.reservation_id=$1 AND a.state IN ('INITIATED','PENDING','UNKNOWN')`, id))
}
func Attempt(ctx context.Context, db database.DBTX, id int64) (PaymentAttempt, error) {
	return readAttempt(db.QueryRow(ctx, "SELECT "+attemptFields+` FROM payment_attempts a
 JOIN payments p ON p.id=a.payment_id JOIN reservations r ON r.id=p.reservation_id WHERE a.id=$1`, id))
}

func AttachOrder(ctx context.Context, db database.DBTX, a PaymentAttempt, order payment.Order) error {
	if order.ID == "" || order.Receipt != a.Order.Receipt {
		return payment.ErrUnavailable
	}
	tag, err := db.Exec(ctx, `UPDATE payment_attempts SET order_id=$2,order_valid=$3,
 state=CASE WHEN state IN ('INITIATED','UNKNOWN') THEN 'PENDING'::payment_attempt_state ELSE state END
 WHERE id=$1 AND (order_id IS NULL OR order_id=$2)`, a.ID, order.ID, order.Amount == a.Order.Amount && order.Currency == a.Order.Currency)
	if err == nil && tag.RowsAffected() != 1 {
		return payment.ErrUnavailable
	}
	return err
}
