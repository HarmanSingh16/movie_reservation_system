package handler

import (
	"errors"
	"net/http"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/middleware"
	"github.com/harmansingh16/mrs/internal/service"
	"github.com/labstack/echo/v4"
)

type Workspaces struct{ Service *service.AuthService }

func (h Workspaces) List(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	out, err := h.Service.Workspaces(c.Request().Context(), subject)
	if err != nil {
		var accessError *errs.HTTPError
		if errors.As(err, &accessError) {
			return accessError
		}
		middleware.GetLogger(c).Error().Err(err).Msg("workspace access lookup failed")
		return &errs.HTTPError{Status: http.StatusServiceUnavailable, Code: "WORKSPACE_ACCESS_UNAVAILABLE", Message: "Workspace access is temporarily unavailable"}
	}
	return c.JSON(http.StatusOK, out)
}
