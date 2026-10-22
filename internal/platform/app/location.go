package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	forecastconfig "github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/pointeval"
	"github.com/DeJordev/saefora/internal/locationexperience/eligibility"
	"github.com/DeJordev/saefora/internal/locationexperience/evaluate"
	"github.com/DeJordev/saefora/internal/locationexperience/providerlimit"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
)

// forecastClientTimeout bounds each MeteoSIX request; the consultation's
// eight-second deadline shortens it further.
const forecastClientTimeout = 6 * time.Second

// forecastProvider locates the MeteoSIX operations that location
// consultations fetch through client. The dependencies built with it release
// client's idle connections when they close.
type forecastProvider struct {
	numericURL string
	solarURL   string
	client     *http.Client
}

// officialForecastProvider targets the official MeteoSIX operations with a
// client that owns its transport, so closing it never touches the process
// default transport.
func officialForecastProvider() forecastProvider {
	return forecastProvider{
		numericURL: meteosix.OfficialNumericEndpoint,
		solarURL:   meteosix.OfficialSolarEndpoint,
		client:     &http.Client{Timeout: forecastClientTimeout, Transport: http.DefaultTransport.(*http.Transport).Clone()},
	}
}

// RunWithProvider runs the API like Run, but fetches forecasts from the
// injected MeteoSIX endpoints and stops when ctx ends instead of on a signal.
// It exists for fixture-backed process tests: production has no provider URL
// flag or environment variable. The endpoints must be HTTPS or loopback
// HTTP. The caller keeps ownership of client, whose idle connections are
// released when the API stops or fails to start.
func RunWithProvider(ctx context.Context, numericURL, solarURL string, client *http.Client) int {
	runtime := productionRuntime(func() (context.Context, context.CancelFunc) { return context.WithCancel(ctx) })
	provider := forecastProvider{numericURL: numericURL, solarURL: solarURL, client: client}
	runtime.newDependencies = func(ctx context.Context, databaseURL string, expectedVersion int64) (dependencies, error) {
		return openPostgresWithForecast(ctx, databaseURL, expectedVersion, provider)
	}
	return run(runtime)
}

// LocationEvaluations composes the transient point consultation with the
// shared pool and the configured provider. Every call builds a new numeric
// fetch limit, eligibility validator and MeteoSIX client, so a process calls
// it once. Construction performs no network or database work, and its error
// never names the endpoint, client or key that caused it.
func (d postgresDependencies) LocationEvaluations(key forecastconfig.APIKey) (locationapi.Evaluator, error) {
	client, err := meteosix.NewClient(d.forecast.numericURL, d.forecast.solarURL, d.forecast.client, key)
	if err != nil {
		return nil, errors.New("forecast provider configuration failed")
	}
	return newLocationEvaluations(d.pool, client), nil
}

// newLocationEvaluations checks eligibility against the approved boundary
// and evaluates the selected point through the forecast point query: its
// technical cache and observed runs live in pool, and only numeric fetches
// are limited. Nothing registers the point as a forecast target.
func newLocationEvaluations(pool *pgxpool.Pool, client *meteosix.Client) *evaluate.UseCase {
	query := pointquery.NewService(
		forecastpostgres.NewPointGridNormalizer(pool),
		providerlimit.New(meteosix.NewNumericProvider(client)),
		meteosix.NewSolarProvider(client),
		forecastpostgres.NewOperationalStore(pool),
		forecastpostgres.NewPointCacheStore(pool),
		time.Now,
	)
	evaluator := func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error) {
		return pointeval.Evaluate(ctx, request, query, clock)
	}
	return evaluate.NewUseCase(eligibility.New(pool), evaluator, time.Now)
}
