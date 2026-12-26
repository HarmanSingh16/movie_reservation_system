package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type ReportAttendance struct {
	CapacitySeats int64 `json:"capacity_seats"`
	BookedSeats   int64 `json:"booked_seats"`
	AdmittedSeats int64 `json:"admitted_seats"`
}

func ReadReportAttendance(ctx context.Context, tx pgx.Tx, cinema *int64, start, end time.Time) (out ReportAttendance, err error) {
	err = tx.QueryRow(ctx, `
WITH screenings AS (
 SELECT s.id FROM shows s JOIN screens sc ON sc.id=s.screen_id
 WHERE ($1::bigint IS NULL OR sc.cinema_id=$1)
   AND s.starts_at >= $2 AND s.starts_at < $3 AND s.status <> 'CANCELLED'
), occupied AS (
 SELECT count(*) FILTER (WHERE b.cancelled_at IS NULL AND t.invalidated_at IS NULL) AS booked,
        count(*) FILTER (WHERE t.redeemed_at IS NOT NULL) AS admitted
 FROM screenings s
 JOIN reservations r ON r.show_id=s.id
 JOIN bookings b ON b.reservation_id=r.id
 JOIN tickets t ON t.booking_id=b.id
 JOIN reservation_seats rs ON rs.reservation_id=r.id
)
SELECT (SELECT count(*) FROM screenings s JOIN show_seats ss ON ss.show_id=s.id), booked, admitted
FROM occupied`, cinema, start, end).Scan(&out.CapacitySeats, &out.BookedSeats, &out.AdmittedSeats)
	return
}

type ReportCollection struct {
	Currency          string `json:"currency"`
	ConfirmedSales    int64  `json:"confirmed_sales"`
	SalesTotal        string `json:"sales_total"`
	Collected         string `json:"collected"`
	Refunded          string `json:"refunded"`
	Net               string `json:"net"`
	OutstandingAmount string `json:"outstanding_refunds"`
	OutstandingCount  int64  `json:"outstanding_refund_count"`
}

func ReadReportCollections(ctx context.Context, tx pgx.Tx, cinema *int64, start, end time.Time) ([]ReportCollection, error) {
	// Each ledger event contributes once. Unresolved obligations are a current balance.
	rows, err := tx.Query(ctx, `
WITH scoped_charges AS (
 SELECT c.id,c.amount,c.currency,c.recorded_at
 FROM payment_charges c
 JOIN payment_attempts pa ON pa.id=c.payment_attempt_id
 JOIN payments p ON p.id=pa.payment_id
 JOIN reservations r ON r.id=p.reservation_id
 JOIN shows s ON s.id=r.show_id
 JOIN screens sc ON sc.id=s.screen_id
 WHERE ($1::bigint IS NULL OR sc.cinema_id=$1)
), activity AS (
 SELECT c.currency, c.amount, 'sale' AS kind
 FROM scoped_charges c JOIN bookings b ON b.charge_id=c.id
 WHERE b.confirmed_at >= $2 AND b.confirmed_at < $3
 UNION ALL
 SELECT currency, amount, 'collection' FROM scoped_charges
 WHERE recorded_at >= $2 AND recorded_at < $3
 UNION ALL
 SELECT c.currency, c.amount, 'refund'
 FROM scoped_charges c JOIN refunds f ON f.charge_id=c.id
 WHERE f.state='COMPLETED' AND f.completed_at >= $2 AND f.completed_at < $3
 UNION ALL
 SELECT c.currency, c.amount, 'outstanding'
 FROM scoped_charges c JOIN refunds f ON f.charge_id=c.id WHERE f.state <> 'COMPLETED'
), totals AS (
 SELECT currency,
   count(*) FILTER (WHERE kind='sale') AS sales,
   coalesce(sum(amount) FILTER (WHERE kind='sale'),0) AS sales_total,
   coalesce(sum(amount) FILTER (WHERE kind='collection'),0) AS collections,
   coalesce(sum(amount) FILTER (WHERE kind='refund'),0) AS refunds,
   coalesce(sum(amount) FILTER (WHERE kind='outstanding'),0) AS outstanding_amount,
   count(*) FILTER (WHERE kind='outstanding') AS outstanding_count
 FROM activity GROUP BY currency
)
SELECT currency,sales,sales_total::text,collections::text,refunds::text,
 (collections-refunds)::text,outstanding_amount::text,outstanding_count
FROM totals ORDER BY currency`, cinema, start, end)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows(make([]ReportCollection, 0), rows, func(row pgx.CollectableRow) (v ReportCollection, err error) {
		err = row.Scan(&v.Currency, &v.ConfirmedSales, &v.SalesTotal, &v.Collected, &v.Refunded, &v.Net, &v.OutstandingAmount, &v.OutstandingCount)
		return
	})
}
