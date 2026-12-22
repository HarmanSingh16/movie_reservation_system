package server

import (
	"context"
	"errors"
	"fmt"
	"github.com/sriniously/go-boilerplate/internal/lib/job"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	"github.com/sriniously/go-boilerplate/internal/config"
	"github.com/sriniously/go-boilerplate/internal/database"

	loggerPkg "github.com/sriniously/go-boilerplate/internal/logger"
)

type Server struct {
	Ready         atomic.Bool
	lifecycle     sync.Mutex
	stopped       bool
	Workers       job.Workers
	Config        *config.Config
	Logger        *zerolog.Logger
	LoggerService *loggerPkg.LoggerService
	DB            *database.Database

	httpServer *http.Server
}

func New(cfg *config.Config, logger *zerolog.Logger, loggerService *loggerPkg.LoggerService) (*Server, error) {
	db, err := database.New(cfg, logger, loggerService)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", err)
	}

	return &Server{Workers: job.Workers{Pool: db.Pool, Log: logger, Handlers: map[string]job.Handler{}}, Config: cfg, Logger: logger, LoggerService: loggerService, DB: db}, nil
}

func (s *Server) SetupHTTPServer(handler http.Handler) {
	s.httpServer = &http.Server{
		Addr:         ":" + s.Config.Server.Port,
		Handler:      handler,
		ReadTimeout:  time.Duration(s.Config.Server.ReadTimeout) * time.Second,
		WriteTimeout: time.Duration(s.Config.Server.WriteTimeout) * time.Second,
		IdleTimeout:  time.Duration(s.Config.Server.IdleTimeout) * time.Second,
	}
}

func (s *Server) Start() error {
	if s.httpServer == nil {
		return errors.New("HTTP server not initialized")
	}

	s.Logger.Info().
		Str("port", s.Config.Server.Port).
		Str("env", s.Config.Primary.Env).
		Msg("starting server")

	s.lifecycle.Lock()
	if s.stopped {
		s.lifecycle.Unlock()
		return http.ErrServerClosed
	}
	s.Workers.Start()
	s.Ready.Store(true)
	s.lifecycle.Unlock()
	return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.lifecycle.Lock()
	s.stopped = true
	s.Ready.Store(false)
	s.Workers.Stop()
	s.lifecycle.Unlock()
	done := make(chan error, 1)
	go func() {
		err := s.httpServer.Shutdown(ctx)
		if err != nil {
			_ = s.httpServer.Close()
		}
		s.Workers.Wait()
		_ = s.DB.Close()
		if s.LoggerService != nil {
			s.LoggerService.Shutdown()
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
