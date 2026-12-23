package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/harmansingh16/mrs/internal/server"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
)

type Discovery struct{ Server *server.Server }

func positive(value string, fallback int64, allowZero bool) (int64, error) {
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n > 1<<53-1 || n < 0 || n == 0 && !allowZero {
		return 0, errQuery
	}
	return n, nil
}

var errQuery = &errs.HTTPError{Status: 422, Code: "INVALID_FILTER", Message: "Invalid discovery filter or pagination"}

func pagination(c echo.Context) (repository.Page, error) {
	limit, err := positive(c.QueryParam("limit"), 20, false)
	if err != nil || limit > 100 {
		return repository.Page{}, errQuery
	}
	offset, err := positive(c.QueryParam("offset"), 0, true)
	if err != nil {
		return repository.Page{}, err
	}
	return repository.Page{Limit: int(limit), Offset: int(offset)}, nil
}
func (d Discovery) Movies(c echo.Context) error {
	p, err := pagination(c)
	if err != nil {
		return err
	}
	result, err := repository.Movies(c.Request().Context(), d.Server.DB.Pool, p, strings.TrimSpace(c.QueryParam("title")))
	return discoveryResponse(c, result, err)
}
func (d Discovery) Cinemas(c echo.Context) error {
	p, err := pagination(c)
	if err != nil {
		return err
	}
	result, err := repository.Cinemas(c.Request().Context(), d.Server.DB.Pool, p, strings.TrimSpace(c.QueryParam("city")))
	return discoveryResponse(c, result, err)
}
func (d Discovery) Shows(c echo.Context) error {
	p, err := pagination(c)
	if err != nil {
		return err
	}
	q := c.QueryParam
	f := repository.ShowFilter{Page: p, Title: strings.TrimSpace(q("title")), City: strings.TrimSpace(q("city")),
		CinemaName: strings.TrimSpace(q("cinema")), Genre: strings.TrimSpace(q("genre")), Language: strings.TrimSpace(q("language")), Date: q("date"),
		FromTime: q("from_time"), UntilTime: q("until_time"), Sort: q("sort")}
	switch f.Sort {
	case "", "start", "price", "release_date", "popularity":
	default:
		return errQuery
	}
	if f.Cinema, err = positive(q("cinema_id"), 0, false); err != nil {
		return err
	}
	if f.Movie, err = positive(q("movie_id"), 0, false); err != nil {
		return err
	}
	seats, err := positive(q("min_seats"), 0, true)
	if err != nil || seats > 5000 {
		return errQuery
	}
	f.MinSeats = int(seats)
	if q("max_price") != "" {
		price, err := positive(q("max_price"), 0, true)
		if err != nil {
			return err
		}
		f.MaxPrice = &price
	}
	for _, filter := range []struct{ format, value string }{{time.DateOnly, f.Date}, {"15:04", f.FromTime}, {"15:04", f.UntilTime}} {
		if filter.value != "" {
			parsed, err := time.Parse(filter.format, filter.value)
			if err != nil || parsed.Format(filter.format) != filter.value || parsed.Year() < 1 && filter.format == time.DateOnly {
				return errQuery
			}
		}
	}
	if f.FromTime != "" && f.UntilTime != "" && f.FromTime >= f.UntilTime {
		return errQuery
	}
	result, err := repository.Shows(c.Request().Context(), d.Server.DB.Pool, f)
	return discoveryResponse(c, result, err)
}
func (d Discovery) Seats(c echo.Context) error {
	show, err := positive(c.Param("id"), 0, false)
	if err != nil || show == 0 {
		return errQuery
	}
	result, err := repository.SeatMap(c.Request().Context(), d.Server.DB.Pool, show)
	return discoveryResponse(c, result, err)
}
func discoveryResponse(c echo.Context, result any, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errs.NewNotFoundError("Show not found", true, nil)
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, result)
}
