package adminapp

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
)

var (
	errMissingDatabaseURL = errors.New("DATABASE_URL is required and must not be blank")
	errInvalidDatabaseURL = errors.New("invalid DATABASE_URL")
	errDatabaseConnection = errors.New("database connection failed")
	errSyncInProgress     = errors.New("source synchronization already running")
)

// lockSourceQuery takes the session lock that serializes runs over one
// source scope, in the two-key space under its own namespace.
const lockSourceQuery = `SELECT pg_try_advisory_lock(hashtext('routesourcing'), hashtext($1))`

// connectOSM opens the catalog database, takes the OSM run lock on a
// dedicated connection and composes the official OSM and MDT25 clients.
// Releasing closes that connection, which frees the lock, then the pool.
func connectOSM(ctx context.Context) (session, func(), error) {
	relations, relationsErr := osmapi.NewClient(osmapi.OfficialAPIEndpoint, nil)
	elevation, elevationErr := mdt25.NewClient(mdt25.OfficialEndpoint, nil)
	if err := errors.Join(relationsErr, elevationErr); err != nil {
		return session{}, nil, err
	}
	rawURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if rawURL == "" {
		return session{}, nil, errMissingDatabaseURL
	}
	config, err := pgxpool.ParseConfig(rawURL)
	if err != nil {
		return session{}, nil, errInvalidDatabaseURL
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return session{}, nil, errDatabaseConnection
	}
	unlock, err := lockSource(ctx, pool, "sync:"+string(syncedroute.ProviderOSM))
	if err != nil {
		pool.Close()
		return session{}, nil, err
	}
	store := postgres.NewStore(pool)
	targets := staging.NewUseCase(store, forecastpostgres.NewTargetRegistry(pool), time.Now)
	published := publication.NewUseCase(store, targets, time.Now)
	return session{
		osm: routesourcing.OSMCapture{Relations: relations, Elevation: elevation, Inventory: store, Now: time.Now},
		sync: routesourcing.Synchronizer{Inventory: store, Withdrawals: published,
			Admissions: syncedroute.NewUseCase(store, targets, published, time.Now)},
	}, func() { unlock(); pool.Close() }, nil
}

func lockSource(ctx context.Context, pool *pgxpool.Pool, scope string) (func(), error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, errDatabaseConnection
	}
	var locked bool
	if err := conn.QueryRow(ctx, lockSourceQuery, scope).Scan(&locked); err != nil {
		conn.Release()
		return nil, errDatabaseConnection
	}
	if !locked {
		conn.Release()
		return nil, errSyncInProgress
	}
	// Closing the dedicated session frees the lock even if the run was cancelled.
	return func() { _ = conn.Hijack().Close(context.Background()) }, nil
}
