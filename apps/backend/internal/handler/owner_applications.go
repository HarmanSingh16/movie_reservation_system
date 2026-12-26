package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v4"
)

type OwnerApplications struct{ Service *service.AuthService }

func ownerApplicationError(c echo.Context, err error) error {
	var database *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return errs.NewNotFoundError("Application not found", true, nil)
	case errors.As(err, &database) && database.ConstraintName == "open_application" && database.Code == "23505":
		return &errs.HTTPError{Status: 409, Code: "APPLICATION_EXISTS", Message: "You already have an owner application."}
	case errors.As(err, &database) && (database.Code == "55P03" || database.Code == "40P01" || database.Code == "40001"):
		c.Response().Header().Set("Retry-After", "1")
		return &errs.HTTPError{Status: 503, Code: "APPLICATION_BUSY", Message: "Applications are busy. Refresh and try again."}
	default:
		return err
	}
}

func (h OwnerApplications) Status(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	status, err := h.Service.OwnerApplicationStatus(c.Request().Context(), subject)
	if err != nil {
		return ownerApplicationError(c, err)
	}
	return c.JSON(http.StatusOK, status)
}

func (h OwnerApplications) Apply(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	id, err := h.Service.Apply(c.Request().Context(), subject)
	if err != nil {
		return ownerApplicationError(c, err)
	}
	return c.JSON(http.StatusCreated, echo.Map{"id": strconv.FormatInt(id, 10)})
}

func (h OwnerApplications) Pending(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	page, err := pagination(c)
	if err != nil {
		return err
	}
	applications, err := h.Service.PendingOwnerApplications(c.Request().Context(), subject, page)
	if err != nil {
		return ownerApplicationError(c, err)
	}
	return c.JSON(http.StatusOK, applications)
}

func (h OwnerApplications) Review(c echo.Context) error {
	subject, err := protectedSubject(c)
	if err != nil {
		return err
	}
	id, err := localID(c.Param("id"))
	if err != nil {
		return err
	}
	var input struct {
		Decision service.Decision `json:"decision"`
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 4096)
	if err := c.Bind(&input); err != nil || (input.Decision != service.Approve && input.Decision != service.Reject) {
		return &errs.HTTPError{Status: 422, Code: "INVALID_APPLICATION_DECISION", Message: "Choose approve or reject."}
	}
	if err := h.Service.ReviewPending(c.Request().Context(), subject, id, input.Decision); err != nil {
		return ownerApplicationError(c, err)
	}
	return c.JSON(http.StatusOK, echo.Map{"id": strconv.FormatInt(id, 10)})
}
