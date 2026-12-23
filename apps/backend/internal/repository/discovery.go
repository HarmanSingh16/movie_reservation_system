package repository

import (
	"context"
	"strings"
	"time"

	"github.com/harmansingh16/mrs/internal/database"
	"github.com/jackc/pgx/v5"
)

type Page struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}
type Pagination struct {
	Page
	HasMore bool `json:"has_more"`
}
type Collection[T any] struct {
	Items      []T        `json:"items"`
	Pagination Pagination `json:"pagination"`
}

func pageOf[T any](items []T, p Page) (Collection[T], error) {
	if items == nil {
		items = []T{}
	}
	more := len(items) > p.Limit
	if more {
		items = items[:p.Limit]
	}
	return Collection[T]{Items: items, Pagination: Pagination{Page: p, HasMore: more}}, nil
}

type Movie struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Overview    string  `json:"overview"`
	ReleaseDate *string `json:"release_date"`
	Runtime     *int    `json:"runtime_minutes"`
}
type Cinema struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	City     string `json:"city"`
	Timezone string `json:"timezone"`
}
type Show struct {
	ID        int64     `json:"id"`
	MovieID   int64     `json:"movie_id"`
	Title     string    `json:"title"`
	CinemaID  int64     `json:"cinema_id"`
	Cinema    string    `json:"cinema"`
	City      string    `json:"city"`
	Screen    string    `json:"screen"`
	Timezone  string    `json:"timezone"`
	Starts    time.Time `json:"starts_at"`
	Ends      time.Time `json:"ends_at"`
	At        time.Time `json:"as_of"`
	Available int       `json:"available_seats"`
	Price     int64     `json:"starting_price"`
	Currency  string    `json:"currency"`
}
type ShowFilter struct {
	Page
	Title, City, CinemaName, Genre, Language, Date, FromTime, UntilTime, Sort string
	Cinema, Movie                                                             int64
	MinSeats                                                                  int
	MaxPrice                                                                  *int64
}

func literalPattern(value string) string {
	return "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(value) + "%"
}

func Movies(ctx context.Context, db database.DBTX, p Page, title string) (Collection[Movie], error) {
	rows, err := db.Query(ctx, `SELECT id,title,overview,to_char(release_date,'YYYY-MM-DD'),runtime_minutes FROM movies
 WHERE title ILIKE $1 ORDER BY lower(title),id LIMIT $2 OFFSET $3`, literalPattern(title), p.Limit+1, p.Offset)
	if err != nil {
		return Collection[Movie]{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m Movie, err error) {
		err = row.Scan(&m.ID, &m.Title, &m.Overview, &m.ReleaseDate, &m.Runtime)
		return
	})
	if err != nil {
		return Collection[Movie]{}, err
	}
	return pageOf(items, p)
}
func Cinemas(ctx context.Context, db database.DBTX, p Page, city string) (Collection[Cinema], error) {
	rows, err := db.Query(ctx, `SELECT id,name,city,timezone FROM cinemas WHERE name<>'' AND ($1='' OR lower(city)=lower($1))
 ORDER BY lower(name),id LIMIT $2 OFFSET $3`, city, p.Limit+1, p.Offset)
	if err != nil {
		return Collection[Cinema]{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c Cinema, err error) {
		err = row.Scan(&c.ID, &c.Name, &c.City, &c.Timezone)
		return
	})
	if err != nil {
		return Collection[Cinema]{}, err
	}
	return pageOf(items, p)
}
func Shows(ctx context.Context, db database.DBTX, f ShowFilter) (Collection[Show], error) {
	order := "e.starts_at,e.id"
	switch f.Sort {
	case "price":
		order = "prices.amount,e.id"
	case "release_date":
		order = "e.release_date DESC NULLS LAST,e.id"
	case "popularity":
		order = "coalesce(popularity.sales,0) DESC,e.id"
	}
	// Popularity counts confirmed reservations per movie over the last 30 days.
	salesCTE := "SELECT NULL::bigint AS movie_id, NULL::bigint AS sales WHERE false"
	if f.Sort == "popularity" {
		salesCTE = `SELECT sh.movie_id,count(*) AS sales FROM reservations r JOIN shows sh ON sh.id=r.show_id
  CROSS JOIN ref WHERE r.state='CONVERTED' AND r.converted_at>ref.at-interval '30 days'
  GROUP BY sh.movie_id`
	}
	rows, err := db.Query(ctx, `WITH ref AS (SELECT statement_timestamp() AS at),
 eligible AS (
 SELECT sh.id,sh.movie_id,m.title,m.release_date,c.id AS cinema_id,c.name AS cinema,c.city,sc.name AS screen,
 sh.starts_at,sh.ends_at,sh.currency,c.timezone,ref.at
 FROM shows sh JOIN movies m ON m.id=sh.movie_id JOIN screens sc ON sc.id=sh.screen_id
 JOIN cinemas c ON c.id=sc.cinema_id CROSS JOIN ref
 WHERE sh.status='SCHEDULED' AND sh.starts_at>ref.at AND m.title ILIKE $1
 AND ($2='' OR lower(c.city)=lower($2)) AND ($3::bigint=0 OR c.id=$3)
 AND ($4='' OR EXISTS(SELECT FROM movie_genres g WHERE g.movie_id=m.id AND lower(g.genre)=lower($4)))
 AND ($5='' OR EXISTS(SELECT FROM movie_languages l WHERE l.movie_id=m.id AND l.language=lower($5)))
 AND ($6='' OR (sh.starts_at AT TIME ZONE c.timezone)::date=nullif($6,'')::date)
 AND ($7='' OR (sh.starts_at AT TIME ZONE c.timezone)::time>=nullif($7,'')::time)
 AND ($8='' OR (sh.starts_at AT TIME ZONE c.timezone)::time<nullif($8,'')::time)
 AND ($9::bigint=0 OR m.id=$9)
 AND ($14='' OR lower(c.name)=lower($14))
 ), counts AS (
 SELECT e.id,count(*) FILTER(WHERE `+AvailabilitySQL+`) AS available
 FROM eligible e JOIN show_seats ss ON ss.show_id=e.id
 LEFT JOIN reservations r ON r.show_id=ss.show_id AND r.id=ss.reservation_id CROSS JOIN ref
 GROUP BY e.id
 ), prices AS (
 SELECT p.show_id,min(p.amount) AS amount FROM eligible e JOIN show_prices p ON p.show_id=e.id GROUP BY p.show_id
 ), popularity AS (`+salesCTE+`)
 SELECT e.id,e.movie_id,e.title,e.cinema_id,e.cinema,e.city,e.screen,e.timezone,e.starts_at,e.ends_at,e.at,
 coalesce(counts.available,0),prices.amount,e.currency
 FROM eligible e LEFT JOIN counts ON counts.id=e.id JOIN prices ON prices.show_id=e.id
 LEFT JOIN popularity ON popularity.movie_id=e.movie_id
 WHERE coalesce(counts.available,0)>=$10 AND ($11::bigint IS NULL OR prices.amount<=$11)
 ORDER BY `+order+` LIMIT $12 OFFSET $13`,
		literalPattern(f.Title), f.City, f.Cinema, f.Genre, f.Language, f.Date, f.FromTime, f.UntilTime, f.Movie, f.MinSeats, f.MaxPrice, f.Limit+1, f.Offset, f.CinemaName)
	if err != nil {
		return Collection[Show]{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sh Show, err error) {
		err = row.Scan(&sh.ID, &sh.MovieID, &sh.Title, &sh.CinemaID, &sh.Cinema, &sh.City, &sh.Screen, &sh.Timezone, &sh.Starts, &sh.Ends, &sh.At, &sh.Available, &sh.Price, &sh.Currency)
		return
	})
	if err != nil {
		return Collection[Show]{}, err
	}
	return pageOf(items, f.Page)
}

type Seat struct {
	ID             int64  `json:"id"`
	Row            string `json:"row"`
	Label          string `json:"label"`
	Category       string `json:"category"`
	RowPosition    int    `json:"row_position"`
	ColumnPosition int    `json:"column_position"`
	Amount         int64  `json:"amount"`
	Available      bool   `json:"available"`
}
type Map struct {
	ShowID   int64     `json:"show_id"`
	At       time.Time `json:"as_of"`
	Currency string    `json:"currency"`
	Seats    []Seat    `json:"seats"`
}

func SeatMap(ctx context.Context, db database.DBTX, show int64) (m Map, err error) {
	err = db.QueryRow(ctx, `WITH ref AS (SELECT statement_timestamp() AS at)
 SELECT sh.id,ref.at,sh.currency,coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',s.id,'row',s.row_label,'label',s.seat_label,'category',s.category,
 'row_position',s.row_position,'column_position',s.column_position,'amount',p.amount,'available',`+AvailabilitySQL+`)
 ORDER BY s.row_position,s.column_position)
 FROM show_seats ss JOIN seats s ON s.id=ss.seat_id JOIN show_prices p ON p.show_id=ss.show_id AND p.category=s.category
 LEFT JOIN reservations r ON r.show_id=ss.show_id AND r.id=ss.reservation_id
 WHERE ss.show_id=sh.id),'[]'::jsonb)
 FROM shows sh CROSS JOIN ref WHERE sh.id=$1 AND sh.status='SCHEDULED' AND sh.starts_at>ref.at`, show).
		Scan(&m.ShowID, &m.At, &m.Currency, &m.Seats)
	return
}
