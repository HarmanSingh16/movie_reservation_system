package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/lib/catalogue"
	"github.com/harmansingh16/mrs/internal/model"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Inventory struct {
	auth     *AuthService
	provider catalogue.Provider
}

func NewInventory(auth *AuthService, provider catalogue.Provider) *Inventory {
	return &Inventory{auth: auth, provider: provider}
}

var invalidInventory = &errs.HTTPError{Status: 422, Code: "INVALID_INVENTORY", Message: "Invalid inventory or pricing"}
var overlap = &errs.HTTPError{Status: 409, Code: "SHOW_OVERLAP", Message: "Screen already has a screening in this interval"}
var currencyCode = regexp.MustCompile("^[A-Z]{3}$")

const maxSeatPrice int64 = 1501199875790165

func (s *Inventory) admin(ctx context.Context, subject string, fn func(pgx.Tx, model.Principal) error) error {
	return s.auth.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		if !p.Has(model.Admin) {
			return repository.Denied
		}
		return fn(tx, p)
	})
}
func (s *Inventory) Preview(ctx context.Context, subject string, external int64) (catalogue.Movie, error) {
	if err := s.admin(ctx, subject, func(pgx.Tx, model.Principal) error { return nil }); err != nil {
		return catalogue.Movie{}, err
	}
	return s.provider.Movie(ctx, external)
}
func (s *Inventory) Import(ctx context.Context, subject string, external int64) (int64, error) {
	return s.saveMovie(ctx, subject, external, false)
}
func (s *Inventory) Refresh(ctx context.Context, subject string, external int64) (int64, error) {
	return s.saveMovie(ctx, subject, external, true)
}
func (s *Inventory) saveMovie(ctx context.Context, subject string, external int64, refresh bool) (id int64, err error) {
	movie, err := s.Preview(ctx, subject, external)
	if err != nil {
		return 0, err
	}
	err = s.admin(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		action := "import"
		if refresh {
			action = "refresh"
			err = tx.QueryRow(ctx, `UPDATE movies SET title=$2,overview=$3,release_date=$4,runtime_minutes=$5
    WHERE provider='tmdb' AND external_id=$1 RETURNING id`, external, movie.Title, movie.Overview, movie.ReleaseDate, movie.Runtime).Scan(&id)
		} else {
			err = tx.QueryRow(ctx, `INSERT INTO movies(provider,external_id,title,overview,release_date,runtime_minutes)
    VALUES('tmdb',$1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING id`, external, movie.Title, movie.Overview, movie.ReleaseDate, movie.Runtime).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return tx.QueryRow(ctx, "SELECT id FROM movies WHERE provider='tmdb' AND external_id=$1", external).Scan(&id)
			}
		}
		if err != nil {
			return err
		}
		for _, query := range []struct {
			sql  string
			args []any
		}{
			{"DELETE FROM movie_genres WHERE movie_id=$1", []any{id}},
			{"DELETE FROM movie_languages WHERE movie_id=$1", []any{id}},
			{"INSERT INTO genres SELECT unnest($1::text[]) ON CONFLICT DO NOTHING", []any{movie.Genres}},
			{"INSERT INTO languages SELECT unnest($1::text[]) ON CONFLICT DO NOTHING", []any{movie.Languages}},
			{"INSERT INTO movie_genres SELECT $1,unnest($2::text[]) ON CONFLICT DO NOTHING", []any{id, movie.Genres}},
			{"INSERT INTO movie_languages SELECT $1,unnest($2::text[]) ON CONFLICT DO NOTHING", []any{id, movie.Languages}},
		} {
			if _, err := tx.Exec(ctx, query.sql, query.args...); err != nil {
				return err
			}
		}
		return repository.Audit(ctx, tx, p.ID, action, "movie", id, map[string]int64{"tmdb_id": external})
	})
	return
}
func (s *Inventory) CreateCinema(ctx context.Context, subject string, owner int64, name, city, zone string) (id int64, err error) {
	name, city = strings.TrimSpace(name), strings.TrimSpace(city)
	if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" || name == "" || city == "" {
		return 0, invalidInventory
	}
	err = s.admin(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		err := tx.QueryRow(ctx, `INSERT INTO cinemas(owner_id,name,city,timezone)
   SELECT id,$2,$3,$4 FROM users WHERE id=$1 AND 'OWNER'=ANY(roles) AND NOT suspended AND deleted_at IS NULL
   RETURNING id`, owner, name, city, zone).Scan(&id)
		if err != nil {
			return err
		}
		return repository.Audit(ctx, tx, p.ID, "create", "cinema", id, map[string]any{"owner_id": owner, "name": name, "city": city, "timezone": zone})
	})
	return
}
func (s *Inventory) CreateScreen(ctx context.Context, subject string, cinema int64, name string) (id int64, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, invalidInventory
	}
	err = s.auth.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		if err := repository.Scope(ctx, tx, p, cinema, model.Owner); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "INSERT INTO screens(cinema_id,name) VALUES($1,$2) RETURNING id", cinema, name).Scan(&id); err != nil {
			return err
		}
		return repository.Audit(ctx, tx, p.ID, "create", "screen", id, map[string]any{"name": name})
	})
	return
}

type LayoutSeat struct {
	Row, Label, Category        string
	RowPosition, ColumnPosition int
}

func (s *Inventory) screen(ctx context.Context, subject string, screen int64, fn func(pgx.Tx, model.Principal) error) error {
	return s.auth.change(ctx, subject, func(tx pgx.Tx, p model.Principal) error {
		var cinema int64
		if err := tx.QueryRow(ctx, "SELECT cinema_id FROM screens WHERE id=$1", screen).Scan(&cinema); err != nil {
			return err
		}
		if err := repository.Scope(ctx, tx, p, cinema, model.Owner); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT id FROM screens WHERE id=$1 AND cinema_id=$2 FOR NO KEY UPDATE", screen, cinema).Scan(&screen); err != nil {
			return err
		}
		return fn(tx, p)
	})
}
func (s *Inventory) PublishLayout(ctx context.Context, subject string, screen int64, seats []LayoutSeat) (id int64, err error) {
	if len(seats) == 0 || len(seats) > 5000 {
		return 0, invalidInventory
	}
	categories := map[string]bool{}
	positions := map[[2]int]bool{}
	labels := map[[2]string]bool{}
	rowPositions := map[string]int{}
	rowLabels := map[int]string{}
	for _, seat := range seats {
		pos := [2]int{seat.RowPosition, seat.ColumnPosition}
		label := [2]string{seat.Row, seat.Label}
		if strings.TrimSpace(seat.Row) == "" || strings.TrimSpace(seat.Label) == "" || strings.TrimSpace(seat.Category) == "" ||
			seat.RowPosition <= 0 || seat.ColumnPosition <= 0 || seat.RowPosition > 5000 || seat.ColumnPosition > 5000 ||
			positions[pos] || labels[label] || (rowPositions[seat.Row] != 0 && rowPositions[seat.Row] != seat.RowPosition) ||
			(rowLabels[seat.RowPosition] != "" && rowLabels[seat.RowPosition] != seat.Row) {
			return 0, invalidInventory
		}
		categories[seat.Category], positions[pos], labels[label] = true, true, true
		rowPositions[seat.Row], rowLabels[seat.RowPosition] = seat.RowPosition, seat.Row
	}
	err = s.screen(ctx, subject, screen, func(tx pgx.Tx, p model.Principal) error {
		var version int
		if err := tx.QueryRow(ctx, `INSERT INTO seat_layouts(screen_id,version)
   SELECT $1,coalesce(max(version),0)+1 FROM seat_layouts WHERE screen_id=$1 RETURNING id,version`, screen).Scan(&id, &version); err != nil {
			return err
		}
		rows := make([][]any, 0, len(categories))
		for name := range categories {
			rows = append(rows, []any{id, name})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"seat_categories"}, []string{"layout_id", "name"}, pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		rows = make([][]any, 0, len(seats))
		for _, seat := range seats {
			rows = append(rows, []any{id, seat.Category, seat.Row, seat.Label, seat.RowPosition, seat.ColumnPosition})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"seats"}, []string{"layout_id", "category", "row_label", "seat_label", "row_position", "column_position"}, pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		return repository.Audit(ctx, tx, p.ID, "publish", "layout", id, map[string]any{"screen_id": screen, "version": version, "seats": len(seats)})
	})
	return
}

type Schedule struct {
	Screen, Movie, Layout int64
	Starts, Ends          time.Time
	Currency              string
	Prices                map[string]int64
}

func savePrices(ctx context.Context, tx pgx.Tx, show, layout int64, prices map[string]int64) error {
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM seat_categories WHERE layout_id=$1", layout).Scan(&count); err != nil {
		return err
	}
	if count != len(prices) || count == 0 {
		return invalidInventory
	}
	for category, amount := range prices {
		if amount < 0 || amount > maxSeatPrice {
			return invalidInventory
		}
		tag, err := tx.Exec(ctx, `INSERT INTO show_prices(show_id,layout_id,category,amount)
   SELECT $1,layout_id,name,$4 FROM seat_categories WHERE layout_id=$2 AND name=$3
   ON CONFLICT(show_id,category) DO UPDATE SET amount=excluded.amount`, show, layout, category, amount)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return invalidInventory
		}
	}
	return nil
}
func (s *Inventory) Schedule(ctx context.Context, subject string, in Schedule) (id int64, err error) {
	return s.schedule(ctx, subject, in, "", "")
}

func (s *Inventory) ScheduleLocal(ctx context.Context, subject string, in Schedule, starts, ends string) (int64, error) {
	if starts == "" || ends == "" {
		return 0, invalidInventory
	}
	return s.schedule(ctx, subject, in, starts, ends)
}

func (s *Inventory) schedule(ctx context.Context, subject string, in Schedule, starts, ends string) (id int64, err error) {
	if !currencyCode.MatchString(in.Currency) {
		return 0, invalidInventory
	}
	err = s.screen(ctx, subject, in.Screen, func(tx pgx.Tx, p model.Principal) error {
		if starts != "" {
			var zone string
			if err := tx.QueryRow(ctx, `SELECT c.timezone FROM cinemas c JOIN screens sc ON sc.cinema_id=c.id WHERE sc.id=$1`, in.Screen).Scan(&zone); err != nil {
				return err
			}
			location, err := time.LoadLocation(zone)
			if err != nil {
				return err
			}
			in.Starts, err = screeningTime(starts, location)
			if err != nil {
				return err
			}
			in.Ends, err = screeningTime(ends, location)
			if err != nil {
				return err
			}
		}
		if !in.Ends.After(in.Starts) {
			return invalidInventory
		}
		err := tx.QueryRow(ctx, `INSERT INTO shows(movie_id,screen_id,layout_id,starts_at,ends_at,currency)
   SELECT $1,screen_id,id,$4,$5,$6 FROM seat_layouts WHERE screen_id=$2 AND id=$3 AND $4>clock_timestamp()
   AND EXISTS(SELECT 1 FROM movies WHERE id=$1)
   RETURNING id`, in.Movie, in.Screen, in.Layout, in.Starts.UTC(), in.Ends.UTC(), in.Currency).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidInventory
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23P01" {
			return overlap
		}
		if err != nil {
			return err
		}
		if err := savePrices(ctx, tx, id, in.Layout, in.Prices); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO show_seats(show_id,seat_id,layout_id) SELECT $1,id,layout_id FROM seats WHERE layout_id=$2", id, in.Layout); err != nil {
			return err
		}
		return repository.Audit(ctx, tx, p.ID, "schedule", "show", id, in)
	})
	return
}

var invalidScreeningTime = &errs.HTTPError{Status: 422, Code: "INVALID_SCREENING_TIME", Message: "Choose an unambiguous local time in the cinema's time zone."}

func screeningTime(value string, location *time.Location) (time.Time, error) {
	const format = "2006-01-02T15:04"
	parsed, err := time.ParseInLocation(format, value, location)
	if err != nil || parsed.Format(format) != value {
		return time.Time{}, invalidScreeningTime
	}
	// Check the offsets around the selected time for a repeated wall time.
	_, selectedOffset := parsed.Zone()
	for _, nearby := range []time.Time{parsed.Add(-24 * time.Hour), parsed.Add(24 * time.Hour)} {
		_, offset := nearby.Zone()
		if offset != selectedOffset && parsed.Add(time.Duration(selectedOffset-offset)*time.Second).Format(format) == value {
			return time.Time{}, invalidScreeningTime
		}
	}
	return parsed, nil
}
func (s *Inventory) SetPrices(ctx context.Context, subject string, show int64, prices map[string]int64) error {
	return pgx.BeginFunc(ctx, s.auth.server.DB.Pool, func(tx pgx.Tx) error {
		if err := repository.SetLockTimeout(ctx, tx); err != nil {
			return err
		}
		var layout, cinema int64
		if err := tx.QueryRow(ctx, `SELECT sh.layout_id,sc.cinema_id FROM shows sh JOIN screens sc ON sc.id=sh.screen_id
   WHERE sh.id=$1 AND sh.status='SCHEDULED' FOR NO KEY UPDATE OF sh`, show).Scan(&layout, &cinema); err != nil {
			return err
		}
		p, err := repository.Principal(ctx, tx, subject)
		if err != nil {
			return err
		}
		if err := repository.Scope(ctx, tx, p, cinema, model.Owner); err != nil {
			return err
		}
		if err := savePrices(ctx, tx, show, layout, prices); err != nil {
			return err
		}
		return repository.Audit(ctx, tx, p.ID, "price", "show", show, prices)
	})
}
