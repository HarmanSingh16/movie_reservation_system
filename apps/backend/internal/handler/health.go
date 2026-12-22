package handler

import (
	"context"
	"github.com/sriniously/go-boilerplate/internal/server"
	"time"

	"github.com/labstack/echo/v4"
)

type HealthHandler struct {
	Handler
}

func NewHealthHandler(s *server.Server) *HealthHandler {
	return &HealthHandler{
		Handler: NewHandler(s),
	}
}

func (h *HealthHandler) CheckHealth(c echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), time.Second)
	defer cancel()
	start := time.Now()
	ok := h.server.Ready.Load() && h.server.DB.Pool.Ping(ctx) == nil && h.server.Ready.Load()
	status, code := "healthy", 200
	if !ok {
		status, code = "unhealthy", 503
	}
	return c.JSON(code, echo.Map{"status": status, "timestamp": time.Now().UTC(), "environment": h.server.Config.Primary.Env, "checks": echo.Map{"database": echo.Map{"status": status, "response_time": time.Since(start).String()}}})
}
