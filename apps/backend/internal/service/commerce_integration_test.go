//go:build integration

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/harmansingh16/mrs/internal/lib/catalogue"
	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/harmansingh16/mrs/internal/lib/payment"
	"github.com/harmansingh16/mrs/internal/repository"
	fixture "github.com/harmansingh16/mrs/internal/testing"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	tern "github.com/jackc/tern/v2/migrate"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

type gatewayFixture struct {
	mu                       sync.Mutex
	orders                   map[string]payment.Order
	charges                  map[string][]payment.Charge
	refunds                  map[string][]payment.Refund
	createCalls, refundCalls int
	dropOrder, dropRefund    bool
}

func (g *gatewayFixture) CreateOrder(_ context.Context, o payment.Order) (payment.Order, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.createCalls++
	o.ID = fmt.Sprintf("order_%d", g.createCalls)
	g.orders[o.Receipt] = o
	if g.dropOrder {
		g.dropOrder = false
		return payment.Order{}, payment.ErrUnavailable
	}
	return o, nil
}
func (g *gatewayFixture) FindOrder(_ context.Context, r string) (payment.Order, error) {
	for _, o := range g.orders {
		if o.Receipt == r {
			return o, nil
		}
	}
	return payment.Order{}, payment.ErrUnavailable
}
func (g *gatewayFixture) FetchOrder(_ context.Context, id string) (payment.Order, error) {
	for _, o := range g.orders {
		if o.ID == id {
			return o, nil
		}
	}
	return payment.Order{}, payment.ErrUnavailable
}
func (g *gatewayFixture) Charges(_ context.Context, id string) ([]payment.Charge, error) {
	return g.charges[id], nil
}
func (g *gatewayFixture) Refunds(_ context.Context, id string) ([]payment.Refund, error) {
	return g.refunds[id], nil
}
func (g *gatewayFixture) CreateRefund(_ context.Context, id, receipt string, amount int64) (payment.Refund, error) {
	g.refundCalls++
	refund := payment.Refund{ID: fmt.Sprintf("rfnd_%d", g.refundCalls), PaymentID: id, Receipt: receipt, Amount: amount, Status: "processed"}
	g.refunds[id] = append(g.refunds[id], refund)
	if g.dropRefund {
		g.dropRefund = false
		return payment.Refund{}, payment.ErrUnavailable
	}
	return refund, nil
}

func leaseJob(t *testing.T, ctx context.Context, pool *pgxpool.Pool, kind string, reference int64) job.Job {
	t.Helper()
	var j job.Job
	j.Token = uuid.NewString()
	j.Kind, j.Reference = kind, reference
	require.NoError(t, pool.QueryRow(ctx, `UPDATE background_jobs SET status='PROCESSING',lease_token=$3,
  lease_until=clock_timestamp()+interval '30 seconds' WHERE status<>'COMPLETED' AND kind=$1 AND reference->>'id'=$2 RETURNING id,attempts`,
		kind, strconv.FormatInt(reference, 10), j.Token).Scan(&j.ID, &j.Attempts))
	return j
}

func TestCommerceRecoveryAndAdmission(t *testing.T) {
	db, closeDB := fixture.SetupTestDB(t)
	defer closeDB()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool := db.Pool
	migrate := func(up bool) {
		conn, err := pool.Acquire(ctx)
		require.NoError(t, err)
		defer conn.Release()
		m, err := tern.NewMigrator(ctx, conn.Conn(), "schema_version")
		require.NoError(t, err)
		require.NoError(t, m.LoadMigrations(os.DirFS("../database/migrations")))
		if up {
			require.NoError(t, m.Migrate(ctx))
		} else {
			require.NoError(t, m.MigrateTo(ctx, 5))
		}
	}
	migrate(false)
	log := zerolog.Nop()
	auth := NewAuthService(fixture.CreateTestServer(&log, db))
	reservations := NewReservations(auth)
	inv := &Inventory{auth: auth, provider: &localProvider{movie: catalogue.Movie{ExternalID: 77, Title: "Recovery fixture"}}}
	g := &gatewayFixture{orders: map[string]payment.Order{}, charges: map[string][]payment.Charge{}, refunds: map[string][]payment.Refund{}, dropOrder: true}
	payments := NewPayments(pool, g, "rzp_test_fixture")
	a := NewAdmission(pool, time.Hour, time.Hour, time.Minute)
	_, err := pool.Exec(ctx, `INSERT INTO users(clerk_id,display_name,profile_time,roles) VALUES
  ('owner','Owner',1,'{CUSTOMER,OWNER}'),('admin','Admin',1,'{CUSTOMER,ADMIN}'),
  ('buyer','Buyer',1,'{CUSTOMER}'),('other','Other',1,'{CUSTOMER}'),('late','Late buyer',1,'{CUSTOMER}'),('gate','Gate',1,'{VERIFIER}')`)
	require.NoError(t, err)
	var owner int64
	require.NoError(t, pool.QueryRow(ctx, "SELECT id FROM users WHERE clerk_id='owner'").Scan(&owner))
	cinema, err := inv.CreateCinema(ctx, "admin", owner, "Central", "Delhi", "Asia/Kolkata")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO verifier_assignments(user_id,cinema_id) SELECT id,$1 FROM users WHERE clerk_id='gate'", cinema)
	require.NoError(t, err)
	movie, err := inv.Import(ctx, "admin", 77)
	require.NoError(t, err)
	screen, err := inv.CreateScreen(ctx, "owner", cinema, "Main")
	require.NoError(t, err)
	layout, err := inv.PublishLayout(ctx, "owner", screen, []LayoutSeat{
		{Row: "A", Label: "1", Category: "standard", RowPosition: 1, ColumnPosition: 1},
		{Row: "A", Label: "2", Category: "standard", RowPosition: 1, ColumnPosition: 2},
		{Row: "A", Label: "3", Category: "standard", RowPosition: 1, ColumnPosition: 3},
		{Row: "A", Label: "4", Category: "standard", RowPosition: 1, ColumnPosition: 4},
		{Row: "A", Label: "5", Category: "standard", RowPosition: 1, ColumnPosition: 5},
		{Row: "A", Label: "6", Category: "standard", RowPosition: 1, ColumnPosition: 6},
		{Row: "A", Label: "7", Category: "standard", RowPosition: 1, ColumnPosition: 7},
	})
	require.NoError(t, err)
	start := time.Now().Add(30 * time.Minute)
	show, err := inv.Schedule(ctx, "owner", Schedule{Screen: screen, Movie: movie, Layout: layout, Starts: start, Ends: start.Add(time.Hour),
		Currency: "INR", Prices: map[string]int64{"standard": 90000}})
	require.NoError(t, err)
	seats, err := repository.SeatMap(ctx, pool, show)
	require.NoError(t, err)
	selectSeat := func(i int) map[int64]int64 { return map[int64]int64{seats.Seats[i].ID: 90000} }
	hold, err := reservations.Reserve(ctx, "buyer", show, selectSeat(0))
	require.NoError(t, err)
	migrate(true)
	init, err := payments.Start(ctx, "buyer", hold.ID)
	require.NoError(t, err)
	require.Empty(t, init.OrderID)
	again, err := payments.Start(ctx, "buyer", hold.ID)
	require.NoError(t, err)
	require.Equal(t, init.AttemptID, again.AttemptID)
	require.Equal(t, 1, g.createCalls)
	_, err = payments.Status(ctx, "other", hold.ID)
	require.ErrorIs(t, err, pgx.ErrNoRows)

	// Restart the service and recover the committed attempt by its receipt.
	payments = NewPayments(pool, g, "rzp_test_fixture")
	attempt, err := strconv.ParseInt(init.AttemptID, 10, 64)
	require.NoError(t, err)
	run := func(kind string, id int64, handler job.Handler) {
		t.Helper()
		j := leaseJob(t, ctx, pool, kind, id)
		require.NoError(t, job.Finish(ctx, pool, j, handler(ctx, j)))
	}
	run("reconcile", attempt, payments.reconcile)
	order, err := payments.Start(ctx, "buyer", hold.ID)
	require.NoError(t, err)
	require.NotEmpty(t, order.OrderID)
	g.charges[order.OrderID] = []payment.Charge{{ID: "pay_auth", OrderID: order.OrderID, Amount: 90000, Currency: "INR", Status: "authorized"}}
	run("reconcile", attempt, payments.reconcile)
	status, err := payments.Status(ctx, "buyer", hold.ID)
	require.NoError(t, err)
	require.Empty(t, status.BookingID)
	require.Equal(t, "PAYMENT_PENDING", status.State)

	// Provider failure allows a new attempt without moving the original clock.
	var deadline time.Time
	require.NoError(t, pool.QueryRow(ctx, "SELECT payment_until FROM reservations WHERE id=$1", hold.ID).Scan(&deadline))
	g.charges[order.OrderID][0].Status = "failed"
	run("reconcile", attempt, payments.reconcile)
	retry, err := payments.Start(ctx, "buyer", hold.ID)
	require.NoError(t, err)
	require.NotEqual(t, order.AttemptID, retry.AttemptID)
	var deadlineAfter time.Time
	require.NoError(t, pool.QueryRow(ctx, "SELECT payment_until FROM reservations WHERE id=$1", hold.ID).Scan(&deadlineAfter))
	require.Equal(t, deadline, deadlineAfter)
	retryID, err := strconv.ParseInt(retry.AttemptID, 10, 64)
	require.NoError(t, err)

	// Reordered evidence for the original attempt must preserve the current hold.
	g.charges[order.OrderID][0].Status, g.charges[order.OrderID][0].Captured = "captured", true
	run("reconcile", attempt, payments.reconcile)
	g.charges[retry.OrderID] = []payment.Charge{{ID: "pay_funded", OrderID: retry.OrderID, Amount: 90000, Currency: "INR", Status: "captured", Captured: true}}
	payload := []byte(fmt.Sprintf(`{"event":"payment.captured","payload":{"payment":{"entity":{"id":"pay_funded","order_id":%q,"amount":90000,"currency":"INR","status":"captured","captured":true}}}}`, retry.OrderID))
	require.NoError(t, payments.Receive(ctx, "webhook_funded", payload))
	var inbox int64
	require.NoError(t, pool.QueryRow(ctx, "SELECT id FROM webhook_events WHERE provider='razorpay' AND event_id='webhook_funded'").Scan(&inbox))
	run("payment_webhook", inbox, payments.paymentWebhook)
	run("reconcile", retryID, payments.reconcile)
	status, err = payments.Status(ctx, "buyer", hold.ID)
	require.NoError(t, err)
	require.Equal(t, "CONVERTED", status.State)
	var booking, funding, dupeRefund int64
	require.NoError(t, pool.QueryRow(ctx, "SELECT id,payment_attempt_id FROM bookings WHERE reservation_id=$1", hold.ID).Scan(&booking, &funding))
	require.Equal(t, retryID, funding)
	upcoming, err := a.Upcoming(ctx, "buyer", "", 2)
	require.NoError(t, err)
	require.Len(t, upcoming.Items, 1)
	require.Equal(t, status.BookingID, upcoming.Items[0].BookingID)
	require.True(t, upcoming.ServerTime.Before(upcoming.Items[0].AdmissionClosesAt))
	empty, err := a.Upcoming(ctx, "other", "", 2)
	require.NoError(t, err)
	require.Equal(t, []UpcomingTicket{}, empty.Items)
	_, err = NewAdmission(pool, 0, 0, 0).Upcoming(ctx, "buyer", "", 2)
	require.Same(t, admissionUnconfigured, err)
	require.NoError(t, pool.QueryRow(ctx, `SELECT f.id FROM refunds f JOIN payment_charges c ON c.id=f.charge_id WHERE c.provider_id='pay_auth'`).Scan(&dupeRefund))

	// Simulate accepted refund with lost response and a stale lease before local completion.
	g.dropRefund = true
	stale := leaseJob(t, ctx, pool, "refund", dupeRefund)
	result := payments.refund(ctx, stale)
	require.Positive(t, result.Again)
	_, err = pool.Exec(ctx, "UPDATE background_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", stale.ID)
	require.NoError(t, err)
	require.ErrorIs(t, job.Finish(ctx, pool, stale, result), job.ErrStale)
	payments = NewPayments(pool, g, "rzp_test_fixture")
	run("refund", dupeRefund, payments.refund)
	require.Equal(t, 1, g.refundCalls)
	require.NoError(t, a.CancelBooking(ctx, "buyer", booking))
	upcoming, err = a.Upcoming(ctx, "buyer", "", 2)
	require.NoError(t, err)
	require.Empty(t, upcoming.Items)
	page, err := a.Bookings(ctx, "buyer", "", 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, "PENDING", page.Items[0].RefundState)
	require.Len(t, page.Items[0].Seats, 1)
	var fundedRefund int64
	require.NoError(t, pool.QueryRow(ctx, `SELECT f.id FROM refunds f JOIN payment_charges c ON c.id=f.charge_id WHERE c.provider_id='pay_funded'`).Scan(&fundedRefund))
	run("refund", fundedRefund, payments.refund)
	var net int64
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT sum(amount) FROM payment_charges) -
  (SELECT sum(amount) FROM payment_charges c JOIN refunds f ON f.charge_id=c.id WHERE f.state='COMPLETED')`).Scan(&net))
	require.Zero(t, net)

	book := func(subject string, seat int, charge string) (int64, string) {
		t.Helper()
		held, err := reservations.Reserve(ctx, subject, show, selectSeat(seat))
		require.NoError(t, err)
		checkout, err := payments.Start(ctx, subject, held.ID)
		require.NoError(t, err)
		local, err := strconv.ParseInt(checkout.AttemptID, 10, 64)
		require.NoError(t, err)
		g.charges[checkout.OrderID] = []payment.Charge{{ID: charge, OrderID: checkout.OrderID, Amount: 90000, Currency: "INR", Status: "captured", Captured: true}}
		run("reconcile", local, payments.reconcile)
		var id int64
		require.NoError(t, pool.QueryRow(ctx, "SELECT id FROM bookings WHERE reservation_id=$1", held.ID).Scan(&id))
		token, err := a.Ticket(ctx, subject, id)
		require.NoError(t, err)
		return id, token
	}
	first, _ := book("buyer", 5, "pay_upcoming_1")
	second, _ := book("buyer", 6, "pay_upcoming_2")
	firstPage, err := a.Upcoming(ctx, "buyer", "", 1)
	require.NoError(t, err)
	require.Len(t, firstPage.Items, 1)
	require.Equal(t, strconv.FormatInt(first, 10), firstPage.Items[0].BookingID)
	require.NotEmpty(t, firstPage.Pagination.NextCursor)
	secondPage, err := a.Upcoming(ctx, "buyer", firstPage.Pagination.NextCursor, 1)
	require.NoError(t, err)
	require.Len(t, secondPage.Items, 1)
	require.Equal(t, strconv.FormatInt(second, 10), secondPage.Items[0].BookingID)
	require.Empty(t, secondPage.Pagination.NextCursor)
	_, err = a.Upcoming(ctx, "other", firstPage.Pagination.NextCursor, 1)
	require.Same(t, invalidCursor, err)
	_, token := book("other", 0, "pay_scans")
	barrier := make(chan struct{})
	scans := make(chan error, 1000)
	for range 1000 {
		go func() { <-barrier; _, err := a.Redeem(ctx, "gate", token, cinema, show); scans <- err }()
	}
	close(barrier)
	admitted, lockTimeouts := 0, 0
	for range 1000 {
		err := <-scans
		var pgErr *pgconn.PgError
		switch {
		case err == nil:
			admitted++
		case err == ticketClosed:
		case errors.As(err, &pgErr) && pgErr.Code == "55P03":
			lockTimeouts++
		default:
			t.Errorf("unexpected admission error: %v", err)
		}
	}
	require.Equal(t, 1, admitted)
	empty, err = a.Upcoming(ctx, "other", "", 2)
	require.NoError(t, err)
	require.Empty(t, empty.Items)
	t.Logf("1,000 concurrent scans: %d admitted, %d lock timeouts", admitted, lockTimeouts)

	raceBooking, raceToken := book("buyer", 1, "pay_race")
	ready := make(chan struct{})
	cancelResult, redeemResult := make(chan error, 1), make(chan error, 1)
	go func() { <-ready; cancelResult <- a.CancelBooking(ctx, "buyer", raceBooking) }()
	go func() { <-ready; _, err := a.Redeem(ctx, "gate", raceToken, cinema, show); redeemResult <- err }()
	close(ready)
	cancelErr, redeemErr := <-cancelResult, <-redeemResult
	if cancelErr == nil {
		require.Equal(t, ticketClosed, redeemErr)
	} else {
		require.Equal(t, cancellationClosed, cancelErr)
		require.NoError(t, redeemErr)
	}

	// A mismatched capture incurs a refund, even while all seats remain protected.
	mismatch, err := reservations.Reserve(ctx, "other", show, selectSeat(4))
	require.NoError(t, err)
	mismatchCheckout, err := payments.Start(ctx, "other", mismatch.ID)
	require.NoError(t, err)
	mismatchAttempt, err := strconv.ParseInt(mismatchCheckout.AttemptID, 10, 64)
	require.NoError(t, err)
	g.charges[mismatchCheckout.OrderID] = []payment.Charge{{ID: "pay_mismatch", OrderID: mismatchCheckout.OrderID, Amount: 91000, Currency: "INR", Status: "captured", Captured: true}}
	run("reconcile", mismatchAttempt, payments.reconcile)
	mismatchStatus, err := payments.Status(ctx, "other", mismatch.ID)
	require.NoError(t, err)
	require.Empty(t, mismatchStatus.BookingID)
	require.Len(t, mismatchStatus.Refunds, 1)
	require.EqualValues(t, 91000, mismatchStatus.Refunds[0].Amount)

	// Pass the final deadline and sell the seat to another customer before capture arrives.
	expired, err := reservations.Reserve(ctx, "other", show, selectSeat(3))
	require.NoError(t, err)
	late, err := payments.Start(ctx, "other", expired.ID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE reservations SET created_at=created_at-interval '10 minutes',hold_until=hold_until-interval '10 minutes',
   payment_until=payment_until-interval '10 minutes',protection_until=protection_until-interval '10 minutes' WHERE id=$1`, expired.ID)
	require.NoError(t, err)
	resold, _ := book("late", 3, "pay_resold")
	lateID, err := strconv.ParseInt(late.AttemptID, 10, 64)
	require.NoError(t, err)
	g.charges[late.OrderID] = []payment.Charge{{ID: "pay_late", OrderID: late.OrderID, Amount: 90000, Currency: "INR", Status: "captured", Captured: true}}
	run("reconcile", lateID, payments.reconcile)
	run("reconcile", lateID, payments.reconcile)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM bookings b JOIN show_seats s ON s.reservation_id=b.reservation_id
   WHERE b.id=$1 AND s.show_id=$2 AND s.seat_id=$3`, resold, show, seats.Seats[3].ID).Scan(&admitted))
	require.Equal(t, 1, admitted)
	lateStatus, err := payments.Status(ctx, "other", expired.ID)
	require.NoError(t, err)
	require.Empty(t, lateStatus.BookingID)
	require.Len(t, lateStatus.Refunds, 1)

	pending, err := reservations.Reserve(ctx, "other", show, selectSeat(2))
	require.NoError(t, err)
	checkout, err := payments.Start(ctx, "other", pending.ID)
	require.NoError(t, err)
	attempt, err = strconv.ParseInt(checkout.AttemptID, 10, 64)
	require.NoError(t, err)
	history, err := a.Bookings(ctx, "buyer", "", 1)
	require.NoError(t, err)
	require.Len(t, history.Items, 1)
	require.Equal(t, strconv.FormatInt(raceBooking, 10), history.Items[0].ID)
	require.NotEqual(t, "CONFIRMED", history.Items[0].State)
	upcoming, err = a.Upcoming(ctx, "buyer", "", 2)
	require.NoError(t, err)
	require.Len(t, upcoming.Items, 2)

	_, err = pool.Exec(ctx, "UPDATE tickets SET invalidated_at=clock_timestamp() WHERE booking_id=$1", second)
	require.NoError(t, err)
	upcoming, err = a.Upcoming(ctx, "buyer", "", 2)
	require.NoError(t, err)
	require.Len(t, upcoming.Items, 1)

	_, err = pool.Exec(ctx, "UPDATE shows SET starts_at=clock_timestamp()-interval '30 minutes' WHERE id=$1", show)
	require.NoError(t, err)
	upcoming, err = a.Upcoming(ctx, "buyer", "", 2)
	require.NoError(t, err)
	require.Len(t, upcoming.Items, 1)
	require.True(t, upcoming.ServerTime.After(upcoming.Items[0].StartsAt))
	_, err = pool.Exec(ctx, "UPDATE shows SET starts_at=clock_timestamp()-interval '1 hour' WHERE id=$1", show)
	require.NoError(t, err)
	upcoming, err = a.Upcoming(ctx, "buyer", "", 2)
	require.NoError(t, err)
	require.Empty(t, upcoming.Items)
	_, err = pool.Exec(ctx, "UPDATE shows SET starts_at=$2 WHERE id=$1", show, start)
	require.NoError(t, err)
	require.NoError(t, a.CancelShow(ctx, "owner", show))
	upcoming, err = a.Upcoming(ctx, "buyer", "", 2)
	require.NoError(t, err)
	require.Empty(t, upcoming.Items)
	_, err = a.Redeem(ctx, "gate", raceToken, cinema, show)
	require.Equal(t, ticketClosed, err)
	run("show_cancellation", show, a.cancellationBatch)
	a = NewAdmission(pool, time.Hour, time.Hour, time.Minute)
	g.charges[checkout.OrderID] = []payment.Charge{{ID: "pay_after_cancel", OrderID: checkout.OrderID, Amount: 90000, Currency: "INR", Status: "captured", Captured: true}}
	run("reconcile", attempt, payments.reconcile)
	for range 8 {
		var jobStatus string
		require.NoError(t, pool.QueryRow(ctx, "SELECT status FROM background_jobs WHERE kind='show_cancellation' AND operation_key=$1", strconv.FormatInt(show, 10)).Scan(&jobStatus))
		if jobStatus == "COMPLETED" {
			break
		}
		run("show_cancellation", show, a.cancellationBatch)
	}
	progress, err := a.CancellationStatus(ctx, "owner", show)
	require.NoError(t, err)
	require.Equal(t, "complete", progress.Phase)
	require.Zero(t, progress.Unresolved)
	require.GreaterOrEqual(t, progress.RefundPending, int64(2))
	var cancelledBookingCount int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM bookings WHERE reservation_id=$1", pending.ID).Scan(&cancelledBookingCount))
	require.Zero(t, cancelledBookingCount)
	var notices int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM show_hold_notices n JOIN background_jobs j
   ON j.kind='show_hold_cancelled' AND j.operation_key=n.reservation_id::text WHERE n.reservation_id=$1`, pending.ID).Scan(&notices))
	require.Equal(t, 1, notices)
}
