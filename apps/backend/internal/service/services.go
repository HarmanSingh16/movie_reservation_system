package service

import (
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/harmansingh16/mrs/internal/server"
)

type Services struct {
	Auth *AuthService
}

func NewServices(s *server.Server, repos *repository.Repositories) (*Services, error) {
	authService := NewAuthService(s)

	return &Services{
		Auth: authService,
	}, nil
}
