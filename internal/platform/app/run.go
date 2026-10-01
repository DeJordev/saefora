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
	routepostgres "github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

const (
	cleanExitStatus         = 0
	startupExitStatus       = 1
	configurationExitStatus = 2
	shutdownTimeout         = 10 * time.Second
)

// dependencies are the API's database-backed collaborators. Close releases
// the one PostgreSQL pool they share, after the server has stopped.
type dependencies interface {
	health.DependencyChecker
	Routes() *publicroute.UseCase
	RouteList() *publicroute.ListUseCase
	Close()
}

// postgresDependencies shares one pool between readiness and public routes;
// the embedded Checker owns the pool and closes it.
type postgresDependencies struct {
	*database.Checker
	routes *publicroute.UseCase
	list   *publicroute.ListUseCase
}

func (d postgresDependencies) Routes() *publicroute.UseCase {
	return d.routes
}

func (d postgresDependencies) RouteList() *publicroute.ListUseCase {
	return d.list
}

// openPostgres creates the shared pool without connecting, so the API starts
// and reports unreadiness while PostgreSQL is unavailable.
func openPostgres(ctx context.Context, databaseURL string, expectedVersion int64) (dependencies, error) {
	pool, err := database.NewPool(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	store := routepostgres.NewStore(pool)
	return postgresDependencies{
		Checker: database.NewForPool(pool, expectedVersion),
		routes:  publicroute.NewUseCase(store, time.Now),
		list:    publicroute.NewListUseCase(store, time.Now),
	}, nil
}

type server interface {
	ListenAndServe() error
	Shutdown(context.Context) error
}

type runtime struct {
	loadConfig      func() (config.Config, error)
	expectedVersion func() (int64, error)
	newDependencies func(context.Context, string, int64) (dependencies, error)
	newServer       func(string, dependencies) (server, error)
	signalContext   func() (context.Context, context.CancelFunc)
	logger          *slog.Logger
}

// Run starts the API and returns its documented process exit status.
func Run() int {
	logger := slog.Default()
	return run(runtime{
		loadConfig:      config.Load,
		expectedVersion: migrations.ExpectedVersion,
		newDependencies: openPostgres,
		newServer: func(addr string, deps dependencies) (server, error) {
			return httpserver.New(addr, NewHandler(deps, deps.Routes(), deps.RouteList()), logger)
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

	deps, err := runtime.newDependencies(context.Background(), configuration.DatabaseURL, expectedVersion)
	if err != nil {
		logger.Error("create API database dependencies", "error", err)
		return startupExitStatus
	}
	defer deps.Close()

	server, err := runtime.newServer(configuration.HTTPAddr, deps)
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
