package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/lib/payment"
	"github.com/harmansingh16/mrs/internal/middleware"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/harmansingh16/mrs/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v4"
)

type Payments struct {
	Payments     *service.Payments
	Reservations *service.Reservations
}

func Razorpay(secret string, payments *service.Payments) echo.HandlerFunc {
	return func(c echo.Context) error {
		if secret == "" {
			return echo.NewHTTPError(http.StatusServiceUnavailable)
		}
		r := c.Request()
		body, err := io.ReadAll(http.MaxBytesReader(c.Response(), r.Body, 1<<20))
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest)
		}
		signature, err := hex.DecodeString(r.Header.Get("X-Razorpay-Signature"))
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		if err != nil || !hmac.Equal(signature, mac.Sum(nil)) {
			return echo.NewHTTPError(http.StatusUnauthorized)
		}
		err = payments.Receive(r.Context(), r.Header.Get("X-Razorpay-Event-Id"), body)
		if errors.Is(err, service.ErrPaymentEvent) {
			return echo.NewHTTPError(http.StatusBadRequest)
		}
		if err != nil {
			return echo.NewHTTPError(http.StatusServiceUnavailable)
		}
		return c.JSON(http.StatusOK, echo.Map{"accepted": true})
	}
}

// The protected handler methods are only callable through authenticated routing
// once the shared Clerk authorization gate is resolved.
func (h Payments) Start(c echo.Context) error {
	id, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	subject, _ := c.Get("user_id").(string)
	if subject == "" {
		return echo.NewHTTPError(http.StatusUnauthorized)
	}
	result, err := h.Payments.Start(c.Request().Context(), subject, id)
	if errors.Is(err, payment.ErrUnavailable) {
		return echo.NewHTTPError(http.StatusServiceUnavailable)
	}
	return paymentResponse(c, result, err)
}

func (h Payments) Status(c echo.Context) error {
	id, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	subject, _ := c.Get("user_id").(string)
	if subject == "" {
		return echo.NewHTTPError(http.StatusUnauthorized)
	}
	result, err := h.Payments.Status(c.Request().Context(), subject, id)
	return paymentResponse(c, result, err)
}

func localID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, errs.NewBadRequestError("Invalid resource id", true, nil, nil, nil)
	}
	return id, nil
}

func paymentResponse(c echo.Context, result any, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errs.NewNotFoundError("Resource not found", true, nil)
	}
	var busy *service.RetryBooking
	var database *pgconn.PgError
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &database) && (database.Code == "55P03" || database.Code == "40P01" || database.Code == "40001") {
		err = &service.RetryBooking{Status: http.StatusServiceUnavailable, Code: "COMMERCE_BUSY", After: time.Second}
	}
	if errors.As(err, &busy) {
		c.Response().Header().Set("Retry-After", strconv.FormatFloat(busy.After.Seconds(), 'f', 0, 64))
		return &errs.HTTPError{Status: busy.Status, Code: busy.Code, Message: "Try again shortly"}
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, result)
}

type holdResponse struct {
	ID              string                `json:"id"`
	ShowID          string                `json:"show_id"`
	State           string                `json:"state"`
	HoldUntil       time.Time             `json:"hold_until"`
	ProtectionUntil time.Time             `json:"protection_until"`
	Total           int64                 `json:"total"`
	Currency        string                `json:"currency"`
	PriceChanged    bool                  `json:"price_changed"`
	Seats           []service.BookingSeat `json:"seats"`
}

func checkoutHold(h repository.Hold) holdResponse {
	out := holdResponse{ID: strconv.FormatInt(h.ID, 10), ShowID: strconv.FormatInt(h.ShowID, 10), State: h.State,
		HoldUntil: h.HoldUntil, ProtectionUntil: h.ProtectionUntil, Total: h.Total, Currency: h.Currency, PriceChanged: h.PriceChanged,
		Seats: make([]service.BookingSeat, 0, len(h.Seats))}
	for _, seat := range h.Seats {
		out.Seats = append(out.Seats, service.BookingSeat{SeatID: strconv.FormatInt(seat.SeatID, 10), Amount: seat.Amount})
	}
	return out
}

func (h Payments) Reserve(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	var input struct {
		ShowID string                `json:"show_id"`
		Seats  []service.BookingSeat `json:"seats"`
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 4096)
	if c.Bind(&input) != nil || len(input.Seats) < 1 || len(input.Seats) > 6 {
		return echo.NewHTTPError(http.StatusUnprocessableEntity, "Select between one and six seats")
	}
	show, err := localID(input.ShowID)
	if err != nil {
		return err
	}
	expected := make(map[int64]int64, len(input.Seats))
	for _, seat := range input.Seats {
		id, err := localID(seat.SeatID)
		if _, duplicate := expected[id]; err != nil || duplicate || seat.Amount < 0 || seat.Amount > 1<<53-1 {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, "Invalid seat selection")
		}
		expected[id] = seat.Amount
	}
	hold, err := h.Reservations.Reserve(c.Request().Context(), subject, show, expected)
	var conflict *service.InventoryConflict
	if errors.As(err, &conflict) {
		seats := make([]string, 0, len(conflict.Seats))
		for _, id := range conflict.Seats {
			seats = append(seats, strconv.FormatInt(id, 10))
		}
		availability := make([]echo.Map, 0, len(conflict.Availability))
		for _, seat := range conflict.Availability {
			availability = append(availability, echo.Map{"seat_id": strconv.FormatInt(seat.ID, 10), "available": seat.Available, "amount": seat.Amount})
		}
		return c.JSON(http.StatusConflict, echo.Map{"status": 409, "code": "INVENTORY_CONFLICT", "message": conflict.Error(),
			"request_id": middleware.GetRequestID(c), "conflicting_seats": seats, "availability": availability})
	}
	return paymentResponse(c, checkoutHold(hold), err)
}

func (h Payments) ActiveHold(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	show, err := localID(c.QueryParam("show_id"))
	if err != nil {
		return err
	}
	hold, err := h.Reservations.Status(c.Request().Context(), subject, 0, show)
	return paymentResponse(c, checkoutHold(hold), err)
}
