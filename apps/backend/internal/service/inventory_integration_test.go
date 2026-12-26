//go:build integration

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/harmansingh16/mrs/internal/lib/catalogue"
	"github.com/harmansingh16/mrs/internal/lib/job"
	"github.com/harmansingh16/mrs/internal/repository"
	fixture "github.com/harmansingh16/mrs/internal/testing"
	tern "github.com/jackc/tern/v2/migrate"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

type localProvider struct {
	movie catalogue.Movie
	err   error
}

func (p *localProvider) Movie(context.Context, int64) (catalogue.Movie, error) { return p.movie, p.err }

func TestInventoryReservationDiscovery(t *testing.T) {
	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	pool := db.Pool
	log := zerolog.Nop()
	s := fixture.CreateTestServer(&log, db)
	provider := &localProvider{movie: catalogue.Movie{ExternalID: 20, Title: "Night %_ Show", Genres: []string{"Drama"}, Languages: []string{"en"}}}
	auth := NewAuthService(s)
	inv := &Inventory{auth: auth, provider: provider}
	holds := NewReservations(auth)

	// Exercise the upgrade with committed Phase 1 venue and identity rows.
	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	migrator, err := tern.NewMigrator(ctx, conn.Conn(), "schema_version")
	require.NoError(t, err)
	require.NoError(t, migrator.LoadMigrations(os.DirFS("../database/migrations")))
	require.NoError(t, migrator.MigrateTo(ctx, 3))
	conn.Release()
	_, err = pool.Exec(ctx, `INSERT INTO users(clerk_id,display_name,profile_time,roles) VALUES
 ('owner','Owner',1,'{CUSTOMER,OWNER}'),('admin','Admin',1,'{CUSTOMER,ADMIN}'),
 ('first','First',1,'{CUSTOMER}'),('second','Second',1,'{CUSTOMER}'),('third','Third',1,'{CUSTOMER}');
 INSERT INTO cinemas(owner_id) SELECT id FROM users WHERE clerk_id='owner'`)
	require.NoError(t, err)
	conn, err = pool.Acquire(ctx)
	require.NoError(t, err)
	migrator, err = tern.NewMigrator(ctx, conn.Conn(), "schema_version")
	require.NoError(t, err)
	require.NoError(t, migrator.LoadMigrations(os.DirFS("../database/migrations")))
	require.NoError(t, migrator.Migrate(ctx))
	conn.Release()
	var owner int64
	require.NoError(t, pool.QueryRow(ctx, "SELECT id FROM users WHERE clerk_id='owner'").Scan(&owner))

	_, err = inv.Preview(ctx, "owner", 20)
	require.ErrorIs(t, err, repository.Denied)
	movie, err := inv.Import(ctx, "admin", 20)
	require.NoError(t, err)
	same, err := inv.Import(ctx, "admin", 20)
	require.NoError(t, err)
	require.Equal(t, movie, same)
	cinema, err := inv.CreateCinema(ctx, "admin", owner, "Central", "Delhi", "Asia/Kolkata")
	require.NoError(t, err)
	screen, err := inv.CreateScreen(ctx, "owner", cinema, "Main")
	require.NoError(t, err)
	other, err := inv.CreateScreen(ctx, "owner", cinema, "Second")
	require.NoError(t, err)
	_, err = inv.CreateScreen(ctx, "first", cinema, "Unauthorized")
	require.ErrorIs(t, err, repository.Denied)
	_, err = pool.Exec(ctx, `INSERT INTO users(clerk_id,display_name,profile_time,roles)
VALUES('unassigned-owner','Unassigned owner',1,'{CUSTOMER,OWNER}')`)
	require.NoError(t, err)
	owners, err := inv.ApprovedOwners(ctx, "admin", repository.Page{Limit: 20})
	require.NoError(t, err)
	require.Len(t, owners, 2)
	_, err = inv.ApprovedOwners(ctx, "owner", repository.Page{Limit: 20})
	require.ErrorIs(t, err, repository.Denied)

	seats := []LayoutSeat{
		{Row: "A", Label: "1", Category: "standard", RowPosition: 1, ColumnPosition: 1},
		{Row: "A", Label: "2", Category: "standard", RowPosition: 1, ColumnPosition: 2},
		{Row: "A", Label: "3", Category: "premium", RowPosition: 1, ColumnPosition: 4},
		{Row: "A", Label: "4", Category: "premium", RowPosition: 1, ColumnPosition: 5},
	}
	v1, err := inv.PublishLayout(ctx, "owner", screen, seats)
	require.NoError(t, err)
	vOther, err := inv.PublishLayout(ctx, "owner", other, seats)
	require.NoError(t, err)
	venues, err := inv.OwnerCinemas(ctx, "owner")
	require.NoError(t, err)
	require.Len(t, venues, 2) // Includes the venue that existed before the inventory migration.
	var configured *OwnerCinema
	for i := range venues {
		if venues[i].Name == "Central" {
			configured = &venues[i]
			break
		}
	}
	require.NotNil(t, configured)
	require.Equal(t, "Asia/Kolkata", configured.Timezone)
	require.Len(t, configured.Screens, 2)
	require.Equal(t, []string{"premium", "standard"}, configured.Screens[0].Layouts[0].Categories)
	venues, err = inv.OwnerCinemas(ctx, "unassigned-owner")
	require.NoError(t, err)
	require.Empty(t, venues)
	_, err = inv.OwnerCinemas(ctx, "first")
	require.ErrorIs(t, err, repository.Denied)
	local, _ := time.LoadLocation("Asia/Kolkata")
	y, m, d := time.Now().In(local).AddDate(0, 0, 2).Date()
	at := time.Date(y, m, d, 23, 30, 0, 0, local)
	in := Schedule{Screen: screen, Movie: movie, Layout: v1, Starts: at, Ends: at.Add(2 * time.Hour), Currency: "INR",
		Prices: map[string]int64{"standard": 10000, "premium": 20000}}
	incomplete := in
	incomplete.Prices = map[string]int64{"standard": 10000}
	_, err = inv.Schedule(ctx, "owner", incomplete)
	require.ErrorIs(t, err, invalidInventory)
	var showCount int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM shows").Scan(&showCount))
	require.Zero(t, showCount)
	type scheduleResult struct {
		id  int64
		err error
	}
	release := make(chan struct{})
	scheduled := make(chan scheduleResult, 2)
	for range 2 {
		go func() {
			<-release
			id, err := inv.Schedule(ctx, "owner", in)
			scheduled <- scheduleResult{id, err}
		}()
	}
	close(release)
	var show int64
	for range 2 {
		result := <-scheduled
		if result.err == nil {
			require.Zero(t, show)
			show = result.id
		} else {
			require.ErrorIs(t, result.err, overlap)
		}
	}
	require.Positive(t, show)
	different := in
	different.Screen, different.Layout = other, vOther
	const wall = "2006-01-02T15:04"
	_, err = inv.ScheduleLocal(ctx, "unassigned-owner", different, at.Format(wall), different.Ends.Format(wall))
	require.ErrorIs(t, err, repository.Denied)
	localShow, err := inv.ScheduleLocal(ctx, "owner", different, at.Format(wall), different.Ends.Format(wall))
	require.NoError(t, err)
	var storedStart time.Time
	require.NoError(t, pool.QueryRow(ctx, "SELECT starts_at FROM shows WHERE id=$1", localShow).Scan(&storedStart))
	require.True(t, storedStart.Equal(at))
	v2, err := inv.PublishLayout(ctx, "owner", screen, seats[:2])
	require.NoError(t, err)
	next := in
	next.Layout, next.Starts, next.Ends, next.Prices = v2, in.Ends, in.Ends.Add(time.Hour), incomplete.Prices
	nextID, err := inv.Schedule(ctx, "owner", next)
	require.NoError(t, err)
	refreshRuntime := 135
	provider.movie.Runtime = &refreshRuntime
	require.Equal(t, movie, requireMovie(t, inv, ctx))
	provider.err = catalogue.Unavailable
	_, err = inv.Preview(ctx, "admin", 20)
	require.ErrorIs(t, err, catalogue.Unavailable)
	oldMap, err := repository.SeatMap(ctx, pool, show)
	require.NoError(t, err)
	require.Len(t, oldMap.Seats, 4)
	newMap, err := repository.SeatMap(ctx, pool, nextID)
	require.NoError(t, err)
	require.Len(t, newMap.Seats, 2)
	require.NotEqual(t, oldMap.Seats[0].ID, newMap.Seats[0].ID)
	a, b, c, dSeat := oldMap.Seats[0].ID, oldMap.Seats[1].ID, oldMap.Seats[2].ID, oldMap.Seats[3].ID

	require.NoError(t, inv.SetPrices(ctx, "owner", show, map[string]int64{"standard": 11000, "premium": 21000}))
	type holdResult struct {
		hold repository.Hold
		err  error
	}
	runRace := func(users []string, prices []map[int64]int64) []holdResult {
		start := make(chan struct{})
		out := make([]holdResult, len(users))
		var wg sync.WaitGroup
		for i, user := range users {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				out[i].hold, out[i].err = holds.Reserve(ctx, user, show, prices[i])
			}()
		}
		close(start)
		wg.Wait()
		return out
	}
	results := runRace([]string{"first", "second"}, []map[int64]int64{{a: 10000, b: 10000}, {b: 10000, c: 20000}})
	var winner repository.Hold
	for _, result := range results {
		if result.err == nil {
			require.Zero(t, winner.ID)
			winner = result.hold
			continue
		}
		var conflict *InventoryConflict
		require.ErrorAs(t, result.err, &conflict)
		require.Equal(t, []int64{b}, conflict.Seats)
		require.Len(t, conflict.Availability, 4)
	}
	require.Positive(t, winner.ID)
	require.True(t, winner.PriceChanged)
	var owned int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM show_seats WHERE show_id=$1 AND reservation_id IS NOT NULL", show).Scan(&owned))
	require.Equal(t, 2, owned)
	require.NoError(t, inv.SetPrices(ctx, "owner", show, map[string]int64{"standard": 12000, "premium": 22000}))
	var total int64
	require.NoError(t, pool.QueryRow(ctx, "SELECT sum(amount) FROM reservation_seats WHERE reservation_id=$1", winner.ID).Scan(&total))
	require.Equal(t, winner.Total, total)

	filter := repository.ShowFilter{Page: repository.Page{Limit: 1}, Title: "%_", City: "delhi", Genre: "drama", Language: "en",
		Date: at.Format(time.DateOnly), FromTime: "23:00", MinSeats: 4, Cinema: cinema, Sort: "price"}
	before, err := repository.Shows(ctx, pool, filter)
	require.NoError(t, err)
	require.Len(t, before.Items, 1)
	require.NotEqual(t, show, before.Items[0].ID)
	require.False(t, before.Pagination.HasMore)
	_, err = pool.Exec(ctx, `UPDATE reservations SET created_at=now()-interval '6 minutes',hold_until=now()-interval '1 minute',
 protection_until=now()-interval '1 minute' WHERE id=$1`, winner.ID)
	require.NoError(t, err)
	after, err := repository.Shows(ctx, pool, filter)
	require.NoError(t, err)
	require.Len(t, after.Items, 1)
	require.True(t, after.Pagination.HasMore)
	filter.Offset = 1
	nextPage, err := repository.Shows(ctx, pool, filter)
	require.NoError(t, err)
	require.Len(t, nextPage.Items, 1)
	require.NotEqual(t, after.Items[0].ID, nextPage.Items[0].ID)
	filter.Sort = "popularity"
	_, err = repository.Shows(ctx, pool, filter)
	require.NoError(t, err)
	filter.Sort = "release_date"
	_, err = repository.Shows(ctx, pool, filter)
	require.NoError(t, err)

	available, err := repository.SeatMap(ctx, pool, show)
	require.NoError(t, err)
	for _, seat := range available.Seats {
		require.True(t, seat.Available)
	}
	newHold, err := holds.Reserve(ctx, "third", show, map[int64]int64{b: 12000})
	require.NoError(t, err)
	_, err = holds.Reserve(ctx, "third", show, map[int64]int64{a: 12000})
	require.ErrorIs(t, err, activeHold)
	recovered, err := holds.Status(ctx, "third", 0, show)
	require.NoError(t, err)
	require.Equal(t, newHold.ID, recovered.ID)
	_, err = holds.Status(ctx, "first", newHold.ID, 0)
	require.Error(t, err)

	// Exercise last-seat contention through the bounded service entry point.
	_, err = pool.Exec(ctx, `INSERT INTO users(clerk_id,display_name,profile_time)
 SELECT 'race-'||i,'Race',1 FROM generate_series(0,999) i`)
	require.NoError(t, err)
	subjects := make([]string, 1000)
	prices := make([]map[int64]int64, 1000)
	for i := range subjects {
		subjects[i] = fmt.Sprintf("race-%d", i)
		prices[i] = map[int64]int64{dSeat: 22000}
	}
	wins := 0
	for _, result := range runRace(subjects, prices) {
		if result.err == nil {
			wins++
			continue
		}
		var busy *RetryBooking
		var conflict *InventoryConflict
		require.True(t, errors.As(result.err, &busy) || errors.As(result.err, &conflict), "%v", result.err)
	}
	require.Equal(t, 1, wins)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM reservation_seats WHERE show_id=$1 AND seat_id=$2", show, dSeat).Scan(&owned))
	require.Equal(t, 1, owned)

	// An expired row discovered by cleanup cannot displace a newer owner.
	expire := func(id int64) {
		_, err := pool.Exec(ctx, `UPDATE reservations SET created_at=now()-interval '6 minutes',hold_until=now()-interval '1 minute',
  protection_until=now()-interval '1 minute' WHERE id=$1`, id)
		require.NoError(t, err)
	}
	expire(newHold.ID)
	late := holds.ExpiryJob(ctx, job.Job{})
	require.NotNil(t, late.Apply)
	replacement, err := holds.Reserve(ctx, "third", show, map[int64]int64{b: 12000})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "DELETE FROM background_jobs WHERE kind='retention'")
	require.NoError(t, err)
	j, err := job.Claim(ctx, pool, job.Operations)
	require.NoError(t, err)
	require.Equal(t, "reservation_expiry", j.Kind)
	require.NoError(t, job.Finish(ctx, pool, j, late))
	var current int64
	require.NoError(t, pool.QueryRow(ctx, "SELECT reservation_id FROM show_seats WHERE show_id=$1 AND seat_id=$2", show, b).Scan(&current))
	require.Equal(t, replacement.ID, current)

	// Count logical expiry before cleanup and exclude a genuine payment failure.
	expire(replacement.ID)
	last, err := holds.Reserve(ctx, "third", show, map[int64]int64{b: 12000})
	require.NoError(t, err)
	expire(last.ID)
	_, err = holds.Reserve(ctx, "third", show, map[int64]int64{b: 12000})
	var cooldown *RetryBooking
	require.ErrorAs(t, err, &cooldown)
	require.Equal(t, "ABANDONMENT_COOLDOWN", cooldown.Code)
	_, err = pool.Exec(ctx, "UPDATE reservations SET payment_failed=true WHERE id=$1", last.ID)
	require.NoError(t, err)
	_, err = holds.Reserve(ctx, "third", show, map[int64]int64{b: 12000})
	require.NoError(t, err)

	pending, err := holds.Reserve(ctx, "second", show, map[int64]int64{c: 22000})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE reservations SET state='PAYMENT_PENDING',
 created_at=now()-interval '7 minutes',hold_until=now()-interval '2 minutes',
 payment_until=now()-interval '30 seconds',protection_until=now()+interval '30 seconds' WHERE id=$1`, pending.ID)
	require.NoError(t, err)
	protected, err := repository.SeatMap(ctx, pool, show)
	require.NoError(t, err)
	require.False(t, protected.Seats[2].Available)
	_, err = holds.Reserve(ctx, "first", show, map[int64]int64{c: 22000})
	var pendingConflict *InventoryConflict
	require.ErrorAs(t, err, &pendingConflict)
	require.Equal(t, []int64{c}, pendingConflict.Seats)
	_, err = pool.Exec(ctx, "UPDATE reservations SET protection_until=statement_timestamp() WHERE id=$1", pending.ID)
	require.NoError(t, err)
	released, err := repository.SeatMap(ctx, pool, show)
	require.NoError(t, err)
	require.True(t, released.Seats[2].Available)
	_, err = holds.Reserve(ctx, "first", show, map[int64]int64{c: 22000})
	require.NoError(t, err)
}

func requireMovie(t *testing.T, inv *Inventory, ctx context.Context) int64 {
	t.Helper()
	id, err := inv.Refresh(ctx, "admin", 20)
	require.NoError(t, err)
	return id
}
