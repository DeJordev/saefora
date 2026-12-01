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

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/db/migrations"
	forecastconfig "github.com/DeJordev/saefora/internal/forecast/config"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/health"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	observationapi "github.com/DeJordev/saefora/internal/observationhistory/publicapi"
	"github.com/DeJordev/saefora/internal/platform/config"
	"github.com/DeJordev/saefora/internal/platform/database"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	routepostgres "github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience/availability"
	"github.com/DeJordev/saefora/internal/routeexperience/evaluate"
	evaluationapi "github.com/DeJordev/saefora/internal/routeexperience/publicapi"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
	statusapi "github.com/DeJordev/saefora/internal/trustandmethodology/publicapi"
)

const (
	cleanExitStatus         = 0
	startupExitStatus       = 1
	configurationExitStatus = 2
	shutdownTimeout         = 10 * time.Second
)

// dependencies are the API's long-lived collaborators. Close releases the one
// PostgreSQL pool and the providers' idle connections after the server stops.
type dependencies interface {
	health.DependencyChecker
	Routes() *publicroute.UseCase
	RouteList() *publicroute.ListUseCase
	RouteEvaluations() evaluationapi.Evaluator
	RouteAvailability() availability.Reader
	LocationEvaluations(forecastconfig.APIKey) (locationapi.Evaluator, error)
	GeographicNames() geographicNames
	ObservationArchive() observationapi.Reader
	ForecastStatusArchive() statusapi.PromotedRunReader
	ObservationHours() observationapi.HourlyReader
	Close()
}

// postgresDependencies shares one pool between readiness, public routes,
// route evaluation, route availability, location consultation and observations.
// The embedded Checker owns the pool and closes it.
type postgresDependencies struct {
	*database.Checker
	pool              *pgxpool.Pool
	forecast          forecastProvider
	store             *routepostgres.Store
	routes            *publicroute.UseCase
	list              *publicroute.ListUseCase
	evaluations       *evaluate.UseCase
	names             geographicNames
	observationClient *http.Client
}

// Close releases the pool and the providers' idle connections.
func (d postgresDependencies) Close() {
	d.Checker.Close()
	d.forecast.client.CloseIdleConnections()
	d.names.Close()
	d.observationClient.CloseIdleConnections()
}

// GeographicNames returns the search and resolution collaborators, which need
// neither the pool nor the forecast provider.
func (d postgresDependencies) GeographicNames() geographicNames {
	return d.names
}

func (d postgresDependencies) Routes() *publicroute.UseCase {
	return d.routes
}

func (d postgresDependencies) RouteList() *publicroute.ListUseCase {
	return d.list
}

func (d postgresDependencies) RouteEvaluations() evaluationapi.Evaluator {
	return d.evaluations
}

// RouteAvailability reads eligibility with the store's fresh committed
// statement, outside any snapshot.
func (d postgresDependencies) RouteAvailability() availability.Reader {
	return d.store
}

// openPostgres creates the shared pool without connecting, so the API starts
// and reports unreadiness while PostgreSQL is unavailable. Locations are
// consulted through the official MeteoSIX operations.
func openPostgres(ctx context.Context, databaseURL string, expectedVersion int64) (dependencies, error) {
	return openPostgresWithForecast(ctx, databaseURL, expectedVersion, officialForecastProvider())
}

// openPostgresWithForecast is openPostgres with an injected forecast provider.
func openPostgresWithForecast(ctx context.Context, databaseURL string, expectedVersion int64, provider forecastProvider) (dependencies, error) {
	return openPostgresWithProviders(ctx, databaseURL, expectedVersion, provider, officialGeographicNameProvider())
}

// openPostgresWithProviders builds the dependencies from both injected
// providers, without any network work, and owns them until Close. When it
// fails it releases the idle connections of whichever provider it holds.
func openPostgresWithProviders(ctx context.Context, databaseURL string, expectedVersion int64, provider forecastProvider,
	nameProvider geographicNameProvider) (dependencies, error) {
	names, err := newGeographicNames(nameProvider)
	if err != nil {
		if provider.client != nil {
			provider.client.CloseIdleConnections()
		}
		return nil, err
	}
	if provider.client == nil {
		names.Close()
		return nil, errors.New("forecast provider configuration failed")
	}
	pool, err := database.NewPool(ctx, databaseURL)
	if err != nil {
		provider.client.CloseIdleConnections()
		names.Close()
		return nil, err
	}
	store := routepostgres.NewStore(pool)
	return postgresDependencies{
		Checker:           database.NewForPool(pool, expectedVersion),
		pool:              pool,
		forecast:          provider,
		store:             store,
		routes:            publicroute.NewUseCase(store, time.Now),
		list:              publicroute.NewListUseCase(store, time.Now),
		evaluations:       newRouteEvaluations(store, forecastpostgres.NewSeriesReader(pool)),
		names:             names,
		observationClient: newObservationClient(),
	}, nil
}

// newRouteEvaluations evaluates published routes from the shared pool: the
// route catalogue samples its own fresh eligibility instants, and the
// monitored WRF 1 km archive is read for every route point. Each consults
// the wall clock through its own injected source.
func newRouteEvaluations(store *routepostgres.Store, series *forecastpostgres.SeriesReader) *evaluate.UseCase {
	evaluator := func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error) {
		return targeteval.Evaluate(ctx, request, series, clock)
	}
	return evaluate.NewUseCase(publicroute.NewEvaluationUseCase(store, time.Now), evaluator, time.Now)
}

type server interface {
	ListenAndServe() error
	Shutdown(context.Context) error
}

type runtime struct {
	loadConfig      func() (config.Config, error)
	expectedVersion func() (int64, error)
	newDependencies func(context.Context, string, int64) (dependencies, error)
	newServer       func(config.Config, dependencies) (server, error)
	signalContext   func() (context.Context, context.CancelFunc)
	logger          *slog.Logger
}

// Run starts the API and returns its documented process exit status.
func Run() int {
	return run(productionRuntime(func() (context.Context, context.CancelFunc) {
		return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	}))
}

// productionRuntime assembles the production lifecycle, stopping when the
// context signalContext returns ends.
func productionRuntime(signalContext func() (context.Context, context.CancelFunc)) runtime {
	logger := slog.Default()
	return runtime{
		loadConfig:      config.Load,
		expectedVersion: migrations.ExpectedVersion,
		newDependencies: openPostgres,
		newServer: func(configuration config.Config, deps dependencies) (server, error) {
			return newAPIServer(configuration, deps, logger)
		},
		signalContext: signalContext,
		logger:        logger,
	}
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

	server, err := runtime.newServer(configuration, deps)
	if err != nil {
		logger.Error("assemble API server", "error", err)
		return startupExitStatus
	}

	return serveUntilSignal(runtime, server, logger)
}

// newAPIServer assembles the production server: every public operation and
// the internal route availability check, both signing with one signer of the
// configured key, which configuration loading has already validated, and
// location consultation with the configured forecast key. It is called once
// per process, so the location and name limits are built once. It fails unless
// HTTPAddr is a literal loopback binding or the forecast provider is unusable.
func newAPIServer(configuration config.Config, deps dependencies, logger *slog.Logger) (*http.Server, error) {
	locations, err := deps.LocationEvaluations(configuration.ForecastAPIKey)
	if err != nil {
		return nil, err
	}
	signer := publicationtoken.NewSigner(configuration.RoutePublicationTokenKey)
	check := availability.NewHandler(deps.RouteAvailability(), signer, time.Now, logger)
	return httpserver.NewWithRouteAvailability(configuration.HTTPAddr, assembleHandler(deps, signer, locations, logger), check, logger)
}

// assembleHandler composes every public operation for production. Route
// evaluation is always wired and signs with signer; location evaluation
// consults locations behind one shared admission limit, and geographic-name
// search and resolution share another, independent of it.
func assembleHandler(deps dependencies, signer publicationtoken.Signer, locations locationapi.Evaluator, logger *slog.Logger) api.StrictServerInterface {
	evaluations := evaluationapi.NewHandler(deps.RouteEvaluations(), signer, logger)
	options := append(deps.GeographicNames().options(logger), WithLocationEvaluation(locationapi.NewHandler(locations, logger)))
	options = append(options, WithObservationArchive(deps.ObservationArchive()), WithObservationHours(deps.ObservationHours()))
	options = append(options, WithForecastStatus(deps.ForecastStatusArchive(), time.Now))
	return NewHandlerWithEvaluation(deps, deps.Routes(), deps.RouteList(), evaluations, options...)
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
