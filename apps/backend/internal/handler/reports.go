package handler

import (
	"github.com/harmansingh16/mrs/internal/service"
	"github.com/labstack/echo/v4"
)

type Reports struct{ Service *service.AuthService }

func (h Reports) List(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	var cinema *int64
	if c.Param("id") != "" {
		id, err := localID(c.Param("id"))
		if err != nil {
			return err
		}
		cinema = &id
	}
	out, err := h.Service.Report(c.Request().Context(), subject, cinema, c.QueryParam("from"), c.QueryParam("to"))
	return paymentResponse(c, out, err)
}
