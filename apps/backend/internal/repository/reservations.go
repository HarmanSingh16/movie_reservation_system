package repository

import (
	"context"
	"time"

	"github.com/harmansingh16/mrs/internal/database"
	"github.com/jackc/pgx/v5"
)

const ActiveStates = "('HELD','PAYMENT_PENDING','RECONCILING')"

// AvailabilitySQL expects reservation alias r and a single read timestamp in ref.at.
const AvailabilitySQL = "(r.id IS NULL OR (r.state IN " + ActiveStates + " AND r.protection_until<=ref.at) OR r.state IN ('EXPIRED','RELEASED'))"

type ReservationOwner struct {
	ID, User int64
	State    string
	Deadline time.Time
}

func (r ReservationOwner) Expired(at time.Time) bool {
	return (r.State == "HELD" || r.State == "PAYMENT_PENDING" || r.State == "RECONCILING") && !r.Deadline.After(at)
}
func FindOwners(ctx context.Context, tx pgx.Tx, show, user int64, seats []int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT reservation_id FROM show_seats WHERE show_id=$1 AND seat_id=ANY($3) AND reservation_id IS NOT NULL
 UNION SELECT id FROM reservations WHERE show_id=$1 AND user_id=$2 AND state IN `+ActiveStates, show, user, seats)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}
func LockOwners(ctx context.Context, tx pgx.Tx, show int64, ids []int64) ([]ReservationOwner, error) {
	rows, err := tx.Query(ctx, `SELECT id,user_id,state,protection_until FROM reservations WHERE show_id=$1 AND id=ANY($2)
 ORDER BY id FOR UPDATE`, show, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (v ReservationOwner, err error) {
		err = row.Scan(&v.ID, &v.User, &v.State, &v.Deadline)
		return
	})
}

type LockedSeat struct {
	ID, Price int64
	Owner     *int64
}

func LockSeats(ctx context.Context, tx pgx.Tx, show int64, seats, owners []int64) ([]LockedSeat, error) {
	rows, err := tx.Query(ctx, `SELECT ss.seat_id,p.amount,ss.reservation_id FROM show_seats ss
 JOIN seats s ON s.id=ss.seat_id JOIN show_prices p ON p.show_id=ss.show_id AND p.category=s.category
 WHERE ss.show_id=$1 AND (ss.seat_id=ANY($2) OR ss.reservation_id=ANY($3))
 ORDER BY ss.seat_id FOR UPDATE OF ss`, show, seats, owners)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (v LockedSeat, err error) {
		err = row.Scan(&v.ID, &v.Price, &v.Owner)
		return
	})
}

// ExpireOwners runs after locking the reservation rows and all affected seats.
func ExpireOwners(ctx context.Context, tx pgx.Tx, show int64, ids []int64, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `WITH expired AS (
 UPDATE reservations SET state='EXPIRED' WHERE show_id=$1 AND id=ANY($2)
 AND protection_until<=$3 AND state IN `+ActiveStates+` RETURNING id
 ) UPDATE show_seats SET reservation_id=NULL WHERE show_id=$1 AND reservation_id IN (SELECT id FROM expired)`, show, ids, at)
	return err
}

type SeatPrice struct {
	SeatID int64 `json:"seat_id"`
	Amount int64 `json:"amount"`
}
type Hold struct {
	ID              int64       `json:"id"`
	ShowID          int64       `json:"show_id"`
	State           string      `json:"state"`
	HoldUntil       time.Time   `json:"hold_until"`
	ProtectionUntil time.Time   `json:"protection_until"`
	Total           int64       `json:"total"`
	Currency        string      `json:"currency"`
	Seats           []SeatPrice `json:"seats"`
	PriceChanged    bool        `json:"price_changed"`
}

func ReadHold(ctx context.Context, db database.DBTX, user, id, show int64) (h Hold, err error) {
	err = db.QueryRow(ctx, `SELECT id,show_id,
 CASE WHEN state IN `+ActiveStates+` AND protection_until<=statement_timestamp() THEN 'EXPIRED' ELSE state END,
 hold_until,protection_until,total,currency,price_changed,
 (SELECT jsonb_agg(jsonb_build_object('seat_id',seat_id,'amount',amount) ORDER BY seat_id)
  FROM reservation_seats WHERE reservation_id=r.id)
 FROM reservations r WHERE user_id=$1 AND
 (($2::bigint>0 AND id=$2) OR ($2=0 AND show_id=$3 AND state IN `+ActiveStates+` AND protection_until>statement_timestamp()))`, user, id, show).
		Scan(&h.ID, &h.ShowID, &h.State, &h.HoldUntil, &h.ProtectionUntil, &h.Total, &h.Currency, &h.PriceChanged, &h.Seats)
	return
}
