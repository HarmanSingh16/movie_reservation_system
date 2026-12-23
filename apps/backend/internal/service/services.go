package service

import (
	"github.com/harmansingh16/mrs/internal/lib/catalogue"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/harmansingh16/mrs/internal/server"
)

type Services struct {
	Auth         *AuthService
	Inventory    *Inventory
	Reservations *Reservations
}

func NewServices(s *server.Server, repos *repository.Repositories) (*Services, error) {
	authService := NewAuthService(s)
	reservations := NewReservations(authService)
	s.Workers.Handlers["reservation_expiry"] = reservations.ExpiryJob

	return &Services{
		Auth:         authService,
		Inventory:    &Inventory{auth: authService, provider: catalogue.TMDB{Token: s.Config.Integration.TMDBToken}},
		Reservations: reservations,
	}, nil
}
