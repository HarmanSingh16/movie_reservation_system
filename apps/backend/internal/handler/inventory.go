package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/lib/catalogue"
	"github.com/harmansingh16/mrs/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v4"
)

type Inventory struct{ Service *service.Inventory }

func inventoryResponse(c echo.Context, result any, err error) error {
	var database *pgconn.PgError
	switch {
	case errors.Is(err, catalogue.Unavailable):
		return &errs.HTTPError{Status: 503, Code: "CATALOGUE_UNAVAILABLE", Message: "TMDB could not provide this movie. Check the ID and try again."}
	case errors.Is(err, pgx.ErrNoRows):
		return errs.NewNotFoundError("Resource not found", true, nil)
	case errors.As(err, &database) && database.Code == "23505":
		return &errs.HTTPError{Status: 409, Code: "DUPLICATE_INVENTORY", Message: "This inventory record already exists."}
	case errors.As(err, &database) && (database.Code == "55P03" || database.Code == "40P01" || database.Code == "40001"):
		c.Response().Header().Set("Retry-After", "1")
		return &errs.HTTPError{Status: 503, Code: "INVENTORY_BUSY", Message: "Inventory is busy. Try again shortly."}
	case err != nil:
		return err
	default:
		return c.JSON(http.StatusOK, result)
	}
}

func inventoryID(c echo.Context, id int64, err error) error {
	return inventoryResponse(c, echo.Map{"id": strconv.FormatInt(id, 10)}, err)
}

func bindInventory(c echo.Context, destination any, limit int64) error {
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, limit)
	if err := c.Bind(destination); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid inventory request")
	}
	return nil
}

func (h Inventory) Preview(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	id, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	movie, err := h.Service.Preview(c.Request().Context(), subject, id)
	var date *string
	if movie.ReleaseDate != nil {
		formatted := movie.ReleaseDate.Format(time.DateOnly)
		date = &formatted
	}
	return inventoryResponse(c, echo.Map{
		"external_id": strconv.FormatInt(movie.ExternalID, 10),
		"title":       movie.Title, "overview": movie.Overview, "release_date": date,
		"runtime_minutes": movie.Runtime,
		"genres":          append([]string{}, movie.Genres...), "languages": append([]string{}, movie.Languages...),
	}, err)
}

func (h Inventory) Import(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	var input struct {
		ExternalID string `json:"external_id"`
	}
	if err := bindInventory(c, &input, 4096); err != nil {
		return err
	}
	external, err := localID(input.ExternalID)
	if err != nil {
		return err
	}
	id, err := h.Service.Import(c.Request().Context(), subject, external)
	return inventoryID(c, id, err)
}

func (h Inventory) ApprovedOwners(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	page, err := pagination(c)
	if err != nil {
		return err
	}
	owners, err := h.Service.ApprovedOwners(c.Request().Context(), subject, page)
	if err != nil {
		return inventoryResponse(c, nil, err)
	}
	hasMore := len(owners) > page.Limit
	if hasMore {
		owners = owners[:page.Limit]
	}
	return inventoryResponse(c, echo.Map{"items": owners, "pagination": echo.Map{
		"offset": page.Offset, "limit": page.Limit, "has_more": hasMore,
	}}, nil)
}

func (h Inventory) CreateCinema(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	var input struct {
		Owner    string `json:"owner_id"`
		Name     string `json:"name"`
		City     string `json:"city"`
		Timezone string `json:"timezone"`
	}
	if err := bindInventory(c, &input, 4096); err != nil {
		return err
	}
	owner, err := localID(input.Owner)
	if err != nil {
		return err
	}
	id, err := h.Service.CreateCinema(c.Request().Context(), subject, owner, input.Name, input.City, input.Timezone)
	return inventoryID(c, id, err)
}

func (h Inventory) OwnerCinemas(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	cinemas, err := h.Service.OwnerCinemas(c.Request().Context(), subject)
	return inventoryResponse(c, echo.Map{"items": cinemas}, err)
}

func (h Inventory) CreateScreen(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	cinema, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	var input struct {
		Name string `json:"name"`
	}
	if err := bindInventory(c, &input, 4096); err != nil {
		return err
	}
	id, err := h.Service.CreateScreen(c.Request().Context(), subject, cinema, input.Name)
	return inventoryID(c, id, err)
}

func (h Inventory) PublishLayout(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	screen, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	var input struct {
		Seats []struct {
			Row            string `json:"row"`
			Label          string `json:"label"`
			Category       string `json:"category"`
			RowPosition    int    `json:"row_position"`
			ColumnPosition int    `json:"column_position"`
		} `json:"seats"`
	}
	if err := bindInventory(c, &input, 1<<20); err != nil {
		return err
	}
	seats := make([]service.LayoutSeat, 0, len(input.Seats))
	for _, seat := range input.Seats {
		seats = append(seats, service.LayoutSeat{Row: seat.Row, Label: seat.Label, Category: seat.Category,
			RowPosition: seat.RowPosition, ColumnPosition: seat.ColumnPosition})
	}
	id, err := h.Service.PublishLayout(c.Request().Context(), subject, screen, seats)
	return inventoryID(c, id, err)
}

func (h Inventory) Schedule(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	screen, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	var input struct {
		Movie    string           `json:"movie_id"`
		Layout   string           `json:"layout_id"`
		Starts   string           `json:"starts_local"`
		Ends     string           `json:"ends_local"`
		Currency string           `json:"currency"`
		Prices   map[string]int64 `json:"prices"`
	}
	if err := bindInventory(c, &input, 1<<16); err != nil {
		return err
	}
	movie, err := localID(input.Movie)
	if err != nil {
		return err
	}
	layout, err := localID(input.Layout)
	if err != nil {
		return err
	}
	id, err := h.Service.ScheduleLocal(c.Request().Context(), subject, service.Schedule{
		Screen: screen, Movie: movie, Layout: layout, Currency: input.Currency, Prices: input.Prices,
	}, input.Starts, input.Ends)
	return inventoryID(c, id, err)
}
