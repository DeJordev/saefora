package workerapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	forecastsync "github.com/DeJordev/saefora/internal/forecast/sync"
)

const (
	numericEndpoint = "https://servizos.meteogalicia.gal/apiv5/getNumericForecastInfo"
	solarEndpoint   = "https://servizos.meteogalicia.gal/apiv5/getSolarInfo"
)

// ProviderEndpoints supplies the two validated MeteoSIX operations to command
// composition. Production uses the official endpoints; fixture-backed process
// tests inject loopback endpoints without changing CLI or environment config.
type ProviderEndpoints struct {
	Numeric string
	Solar   string
}

// RunWithProvider runs the normal command path with explicitly supplied
// provider endpoints and HTTP client. It is the integration-test seam.
func RunWithProvider(ctx context.Context, args []string, stdout, stderr io.Writer, endpoints ProviderEndpoints, client *http.Client) int {
	return run(ctx, args, stdout, stderr, config.LoadProvider,
		func(ctx context.Context, cfg config.Provider) (forecastsync.SyncPassResult, error) {
			return executeSyncAt(ctx, cfg, endpoints, client)
		})
}

// executeSyncAt keeps the provider endpoints injectable for fixture-backed
// tests without adding a production flag or environment variable.
func executeSyncAt(ctx context.Context, cfg config.Provider, endpoints ProviderEndpoints, httpClient *http.Client) (forecastsync.SyncPassResult, error) {
	providerClient, err := meteosix.NewClient(endpoints.Numeric, endpoints.Solar, httpClient, cfg.APIKey)
	if err != nil {
		return forecastsync.SyncPassResult{}, errors.New("forecast provider configuration failed")
	}
	defer httpClient.CloseIdleConnections()

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(connectCtx, cfg.URL)
	if err != nil {
		return forecastsync.SyncPassResult{}, fmt.Errorf("forecast database configuration failed: %w", operations.ErrPersistence)
	}
	defer pool.Close()
	if err := pool.Ping(connectCtx); err != nil {
		return forecastsync.SyncPassResult{}, fmt.Errorf("forecast database connection failed: %w", operations.ErrPersistence)
	}

	coordinator := forecastsync.SyncCoordinator{
		Targets:    forecastpostgres.NewTargetRegistry(pool),
		Provider:   meteosix.NewNumericProvider(providerClient),
		Solar:      meteosix.NewSolarProvider(providerClient),
		RawStore:   forecastpostgres.NewRawResponseStore(pool),
		Values:     forecastpostgres.NewValueStore(pool),
		Runs:       forecastpostgres.NewRunStore(pool),
		Operations: forecastpostgres.NewOperationalStore(pool),
		Clock:      time.Now,
		Retries:    providerClient,
	}
	return coordinator.Run(ctx)
}
