package handler

import (
	"errors"
	"github.com/labstack/echo/v4"
	"github.com/sriniously/go-boilerplate/internal/service"
	svix "github.com/svix/svix-webhooks/go"
	"io"
	"net/http"
)

func Clerk(secret string, auth *service.AuthService) echo.HandlerFunc {
	verifier, err := svix.NewWebhook(secret)
	return func(c echo.Context) error {
		if secret == "" || err != nil {
			return echo.NewHTTPError(503)
		}
		r := c.Request()
		body, e := io.ReadAll(http.MaxBytesReader(c.Response(), r.Body, 1<<20))
		if e != nil {
			return echo.NewHTTPError(400)
		}
		id := r.Header.Get("svix-id")
		if id == "" || verifier.Verify(body, r.Header) != nil {
			return echo.NewHTTPError(401)
		}
		e = auth.Receive(r.Context(), id, body)
		if errors.Is(e, service.ErrEvent) {
			return echo.NewHTTPError(400)
		}
		if e != nil {
			return echo.NewHTTPError(503)
		}
		return c.JSON(200, echo.Map{"accepted": true})
	}
}
