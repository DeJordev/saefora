package adminapp

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/targets"
)

// connectPostgresRegistry is the production connectFunc: it loads
// database-only configuration and opens a PostgreSQL pool, never a
// MeteoSIX credential. On failure it returns a safe error that never
// contains DATABASE_URL's content.
func connectPostgresRegistry() (targets.TargetRegistry, func(), error) {
	pool, err := openForecastPool()
	if err != nil {
		return nil, nil, err
	}
	return forecastpostgres.NewTargetRegistry(pool), pool.Close, nil
}

// openForecastPool loads database-only configuration and opens a lazily
// connecting pool. Its errors never contain DATABASE_URL's content.
func openForecastPool() (*pgxpool.Pool, error) {
	cfg, err := config.LoadDatabase()
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.New(context.Background(), cfg.URL)
	if err != nil {
		return nil, errors.New("connect to the forecast database: invalid configuration")
	}
	return pool, nil
}

// connectPostgresStatus is the production connectStatusFunc. Like
// connectPostgresRegistry it needs only DATABASE_URL.
func connectPostgresStatus() (operations.StatusReader, func(), error) {
	pool, err := openForecastPool()
	if err != nil {
		return nil, nil, err
	}
	return forecastpostgres.NewStatusReader(pool), pool.Close, nil
}
