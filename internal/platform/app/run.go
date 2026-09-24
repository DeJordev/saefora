// Package app assembles and runs the API process lifecycle.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DeJordev/saefora/db/migrations"
	"github.com/DeJordev/saefora/internal/health"
	"github.com/DeJordev/saefora/internal/platform/config"
	"github.com/DeJordev/saefora/internal/platform/database"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

const (
	cleanExitStatus         = 0
	startupExitStatus       = 1
	configurationExitStatus = 2
	shutdownTimeout         = 10 * time.Second
)

type readinessChecker interface {
	health.DependencyChecker
	Close()
}

type server interface {
	ListenAndServe() error
	Shutdown(context.Context) error
}

type runtime struct {
	loadConfig      func() (config.Config, error)
	expectedVersion func() (int64, error)
	newChecker      func(context.Context, string, int64) (readinessChecker, error)
	newServer       func(string, readinessChecker) (server, error)
	signalContext   func() (context.Context, context.CancelFunc)
	logger          *slog.Logger
}

// Run starts the API and returns its documented process exit status.
func Run() int {
	logger := slog.Default()
	return run(runtime{
		loadConfig:      config.Load,
		expectedVersion: migrations.ExpectedVersion,
		newChecker: func(ctx context.Context, databaseURL string, expectedVersion int64) (readinessChecker, error) {
			return database.New(ctx, databaseURL, expectedVersion)
		},
		newServer: func(addr string, checker readinessChecker) (server, error) {
			return httpserver.New(addr, health.NewHandler(checker), logger)
		},
		signalContext: func() (context.Context, context.CancelFunc) {
			return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		},
		logger: logger,
	})
}

func run(runtime runtime) int {
	logger := runtime.logger
	if logger == nil {
		logger = slog.Default()
	}

	configuration, err := runtime.loadConfig()
	if err != nil {
		logger.Error("invalid API configuration", "error", err)
		return configurationExitStatus
	}

	expectedVersion, err := runtime.expectedVersion()
	if err != nil {
		logger.Error("read embedded migration version", "error", err)
		return startupExitStatus
	}

	checker, err := runtime.newChecker(context.Background(), configuration.DatabaseURL, expectedVersion)
	if err != nil {
		logger.Error("create API database checker", "error", err)
		return startupExitStatus
	}
	defer checker.Close()

	server, err := runtime.newServer(configuration.HTTPAddr, checker)
	if err != nil {
		logger.Error("assemble API server", "error", err)
		return startupExitStatus
	}

	return serveUntilSignal(runtime, server, logger)
}

// serveUntilSignal serves until a shutdown signal or a server failure and
// returns the process exit status.
func serveUntilSignal(runtime runtime, server server, logger *slog.Logger) int {
	signals, stopSignals := runtime.signalContext()
	defer stopSignals()

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case <-signals.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			logger.Error("shut down API server", "error", err)
			return startupExitStatus
		}
		return cleanExitStatus
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("API server stopped unexpectedly", "error", err)
		}
		return startupExitStatus
	}
}
