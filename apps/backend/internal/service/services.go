package service

import (
	"github.com/harmansingh16/mrs/internal/lib/catalogue"
	"github.com/harmansingh16/mrs/internal/lib/email"
	"github.com/harmansingh16/mrs/internal/lib/payment"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/harmansingh16/mrs/internal/server"
	"time"
)

type Services struct {
	Auth         *AuthService
	Inventory    *Inventory
	Reservations *Reservations
	Payments     *Payments
	Admission    *Admission
}

func NewServices(s *server.Server, repos *repository.Repositories) (*Services, error) {
	authService := NewAuthService(s)
	reservations := NewReservations(authService)
	s.Workers.Handlers["reservation_expiry"] = reservations.ExpiryJob

	cfg := s.Config.Integration
	var gateway payment.Gateway
	if cfg.RazorpayKey != "" || cfg.RazorpaySecret != "" {
		razorpay, err := payment.NewRazorpay(cfg.RazorpayKey, cfg.RazorpaySecret)
		if err != nil {
			return nil, err
		}
		gateway = razorpay
	}
	payments := NewPayments(s.DB.Pool, gateway, cfg.RazorpayKey)
	payments.retryRefund = cfg.RazorpayRefundIdempotency
	s.Workers.Handlers["payment_webhook"] = payments.paymentWebhook
	s.Workers.Handlers["reconcile"] = payments.reconcile
	s.Workers.Handlers["refund"] = payments.refund
	s.Workers.Handlers["finance_scan"] = payments.financeScan
	mail := email.NewClient(s.Config, s.Logger)
	s.Workers.Handlers["booking_confirmation"] = commerceNotice(authService, mail, "confirmation")
	s.Workers.Handlers["booking_cancellation"] = commerceNotice(authService, mail, "cancellation")
	s.Workers.Handlers["show_hold_cancelled"] = commerceNotice(authService, mail, "show_hold_cancelled")
	admission := NewAdmission(s.DB.Pool, time.Duration(cfg.AdmissionBeforeMinutes)*time.Minute, time.Duration(cfg.AdmissionAfterMinutes)*time.Minute, time.Duration(cfg.CancellationBeforeMinutes)*time.Minute)
	s.Workers.Handlers["show_cancellation"] = admission.cancellationBatch
	return &Services{
		Admission:    admission,
		Payments:     payments,
		Auth:         authService,
		Inventory:    &Inventory{auth: authService, provider: catalogue.TMDB{Token: s.Config.Integration.TMDBToken}},
		Reservations: reservations,
	}, nil
}
