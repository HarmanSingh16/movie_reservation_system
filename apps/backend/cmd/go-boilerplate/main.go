package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/sriniously/go-boilerplate/internal/config"
	"github.com/sriniously/go-boilerplate/internal/database"
	"github.com/sriniously/go-boilerplate/internal/handler"
	"github.com/sriniously/go-boilerplate/internal/logger"
	"github.com/sriniously/go-boilerplate/internal/repository"
	"github.com/sriniously/go-boilerplate/internal/router"
	"github.com/sriniously/go-boilerplate/internal/server"
	"github.com/sriniously/go-boilerplate/internal/service"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		panic("failed to load config: " + err.Error())
	}

	// Initialize New Relic logger service
	loggerService := logger.NewLoggerService(cfg.Observability)

	log := logger.NewLoggerWithService(cfg.Observability, loggerService)

	switch strings.Join(os.Args[1:], " ") {
	case "migrate up":
		if err := database.Migrate(context.Background(), &log, cfg); err != nil {
			log.Fatal().Err(err).Msg("failed to migrate database")
		}
		return
	case "serve", "bootstrap-super-admin":
	default:
		log.Fatal().Msg("expected serve, migrate up or bootstrap-super-admin")
	}

	// Initialize server
	srv, err := server.New(cfg, &log, loggerService)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to initialize server")
	}

	// Initialize repositories, services, and handlers
	repos := repository.NewRepositories(srv)
	services, serviceErr := service.NewServices(srv, repos)
	if serviceErr != nil {
		log.Fatal().Err(serviceErr).Msg("could not create services")
	}
	if os.Args[1] == "bootstrap-super-admin" {
		defer srv.DB.Close()
		subject := os.Getenv("BOOTSTRAP_CLERK_ID")
		if subject == "" {
			log.Fatal().Msg("BOOTSTRAP_CLERK_ID required")
		}
		if err := services.Auth.Bootstrap(context.Background(), subject); err != nil {
			log.Fatal().Err(err).Msg("bootstrap failed")
		}
		return
	}
	handlers := handler.NewHandlers(srv, services)

	// Initialize router
	r := router.NewRouter(srv, handlers, services)

	// Setup HTTP server
	srv.SetupHTTPServer(r)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Start server
	go func() {
		if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("failed to start server")
		}
	}()

	// Wait for interrupt signal to gracefully shutdown the server
	<-ctx.Done()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Server.ShutdownSeconds)*time.Second)

	if err = srv.Shutdown(ctx); err != nil {
		log.Fatal().Err(err).Msg("server forced to shutdown")
	}
	stop()
	cancel()

	log.Info().Msg("server exited properly")
}
