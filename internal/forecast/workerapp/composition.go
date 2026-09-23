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
	"github.com/DeJordev/saefora/internal/forecast/prune"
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
	return runCommands(ctx, args, stdout, stderr, func(ctx context.Context, command []string, stdout, stderr io.Writer) int {
		switch command[0] {
		case "sync":
			return run(ctx, command, stdout, stderr, config.LoadProvider,
				func(ctx context.Context, cfg config.Provider) (forecastsync.SyncPassResult, error) {
					return executeSyncAt(ctx, cfg, endpoints, client)
				})
		case "prune":
			return runPrune(ctx, command[1:], stdout, stderr, config.LoadDatabase, executePruneAt)
		default:
			return 2
		}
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

	pool, err := openDatabasePool(ctx, cfg.URL)
	if err != nil {
		return forecastsync.SyncPassResult{}, err
	}
	defer pool.Close()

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

func executePruneAt(ctx context.Context, cfg config.Database) (prune.Summary, error) {
	started := time.Now().UTC()
	pool, err := openDatabasePool(ctx, cfg.URL)
	if err != nil {
		finished := time.Now().UTC()
		return prune.Summary{StartedAt: started, FinishedAt: finished, Outcome: prune.OutcomeFailed, FailureCategory: prune.FailurePersistence}, err
	}
	defer pool.Close()
	return (&prune.Pruner{Store: forecastpostgres.NewPruneStore(pool), Clock: time.Now}).Run(ctx)
}

func openDatabasePool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(connectCtx, url)
	if err != nil {
		return nil, fmt.Errorf("forecast database configuration failed: %w", operations.ErrPersistence)
	}
	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("forecast database connection failed: %w", operations.ErrPersistence)
	}
	return pool, nil
}
