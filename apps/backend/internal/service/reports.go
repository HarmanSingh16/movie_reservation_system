package service

import (
	"context"
	"net/http"
	"time"

	"github.com/harmansingh16/mrs/internal/errs"
	"github.com/harmansingh16/mrs/internal/model"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
)

var invalidReportDates = &errs.HTTPError{Status: http.StatusUnprocessableEntity, Code: "INVALID_REPORT_DATES", Message: "Provide ascending from and to dates in YYYY-MM-DD format"}

type OperationsReport struct {
	Timezone    string                        `json:"timezone"`
	Attendance  repository.ReportAttendance   `json:"attendance"`
	Collections []repository.ReportCollection `json:"collections"`
}

func (a *AuthService) Report(ctx context.Context, subject string, cinema *int64, from, to string) (out OperationsReport, err error) {
	out.Timezone = "UTC"
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead}
	err = pgx.BeginTxFunc(ctx, a.server.DB.Pool, options, func(tx pgx.Tx) error {
		p, err := repository.ReadPrincipal(ctx, tx, subject)
		if err != nil {
			return err
		}
		if cinema == nil {
			if !p.Has(model.Admin) {
				return repository.Denied
			}
		} else {
			if err := repository.Scope(ctx, tx, p, *cinema, model.Owner); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "SELECT timezone FROM cinemas WHERE id=$1", *cinema).Scan(&out.Timezone); err != nil {
				return err
			}
		}
		loc, err := time.LoadLocation(out.Timezone)
		if err != nil {
			return err
		}
		start, startErr := time.ParseInLocation(time.DateOnly, from, loc)
		end, endErr := time.ParseInLocation(time.DateOnly, to, loc)
		if startErr != nil || endErr != nil || !start.Before(end) {
			return invalidReportDates
		}
		out.Attendance, err = repository.ReadReportAttendance(ctx, tx, cinema, start, end)
		if err != nil {
			return err
		}
		out.Collections, err = repository.ReadReportCollections(ctx, tx, cinema, start, end)
		return err
	})
	return
}
