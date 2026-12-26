package handler

import (
	"net/http"
	"strconv"

	"github.com/harmansingh16/mrs/internal/service"
	"github.com/labstack/echo/v4"
)

type Admission struct{ Service *service.Admission }

func protectedSubject(c echo.Context) (string, error) {
	subject, _ := c.Get("user_id").(string)
	if subject == "" {
		return "", echo.NewHTTPError(http.StatusUnauthorized)
	}
	return subject, nil
}

func (h Admission) Bookings(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	limit, err := bookingPageLimit(c)
	if err != nil {
		return err
	}
	out, err := h.Service.Bookings(c.Request().Context(), subject, c.QueryParam("cursor"), limit)
	return paymentResponse(c, out, err)
}

func bookingPageLimit(c echo.Context) (int, error) {
	limit := 20
	if c.QueryParam("limit") != "" {
		var err error
		limit, err = strconv.Atoi(c.QueryParam("limit"))
		if err != nil || limit < 1 || limit > 100 {
			return 0, echo.NewHTTPError(http.StatusUnprocessableEntity, "Invalid page limit")
		}
	}
	return limit, nil
}

func (h Admission) Upcoming(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	limit, err := bookingPageLimit(c)
	if err != nil {
		return err
	}
	out, err := h.Service.Upcoming(c.Request().Context(), subject, c.QueryParam("cursor"), limit)
	return paymentResponse(c, out, err)
}

func (h Admission) Ticket(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	id, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	token, err := h.Service.Ticket(c.Request().Context(), subject, id)
	return paymentResponse(c, echo.Map{"token": token}, err)
}

func (h Admission) Redeem(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	var input struct {
		Show   string `json:"show_id"`
		Cinema string `json:"cinema_id"`
		Token  string `json:"token"`
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 4096)
	if c.Bind(&input) != nil {
		return echo.NewHTTPError(http.StatusBadRequest)
	}
	show, err := localID(input.Show)
	if err != nil {
		return err
	}
	cinema, err := localID(input.Cinema)
	if err != nil {
		return err
	}
	id, err := h.Service.Redeem(c.Request().Context(), subject, input.Token, cinema, show)
	return paymentResponse(c, echo.Map{"booking_id": id, "admitted": true}, err)
}

func (h Admission) CancelBooking(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	id, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	return paymentResponse(c, echo.Map{"cancelled": true}, h.Service.CancelBooking(c.Request().Context(), subject, id))
}

func (h Admission) CancelShow(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	id, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	if err = h.Service.CancelShow(c.Request().Context(), subject, id); err != nil {
		return paymentResponse(c, nil, err)
	}
	return c.JSON(http.StatusAccepted, echo.Map{"accepted": true})
}

func (h Admission) CancellationStatus(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	id, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	out, err := h.Service.CancellationStatus(c.Request().Context(), subject, id)
	return paymentResponse(c, out, err)
}
