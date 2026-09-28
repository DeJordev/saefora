//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	routepostgres "github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

func stagingPoolWithLimit(t *testing.T, maxConns int32) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("parse database pool configuration: %v", err)
	}
	config.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatalf("create limited database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestRouteCatalogStaging_SharedSingleConnectionPoolCompletesStageAndCancel(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApproved(t, 34)
	pool := stagingPoolWithLimit(t, 1)
	uc := staging.NewUseCase(routepostgres.NewStore(pool), forecastpostgres.NewTargetRegistry(pool), time.Now)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := uc.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1}); err != nil {
		t.Fatalf("stage using one shared connection: %v", err)
	}
	if _, err := uc.Cancel(ctx, cancelRevision(routeID, 1)); err != nil {
		t.Fatalf("cancel using one shared connection: %v", err)
	}
	assertKeysInactive(t, f.pool, routeID, 1, 3)
	assertNoPublicRevision(t, f.pool, routeID)
}

// registrationBarrier holds each route's first registry call until both
// staging sessions have reached the registry with their revision locks held.
type registrationBarrier struct {
	staging.Registry
	arrived chan struct{}
	release chan struct{}
}

func (b registrationBarrier) Register(ctx context.Context, capability, reference string, point forecast.Point) (forecast.TargetReference, error) {
	b.arrived <- struct{}{}
	<-b.release
	return b.Registry.Register(ctx, capability, reference, point)
}

func awaitRegistrations(ctx context.Context, arrived <-chan struct{}, count int) error {
	for range count {
		select {
		case <-arrived:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func TestRouteCatalogStaging_ConcurrentSessionsDoNotExhaustSharedPool(t *testing.T) {
	f := newStagingFixture(t)
	routes := []uuid.UUID{f.importApproved(t, 35), f.importApproved(t, 36)}
	pool := stagingPoolWithLimit(t, 2)
	barrier := registrationBarrier{
		Registry: forecastpostgres.NewTargetRegistry(pool),
		arrived:  make(chan struct{}, 10),
		release:  make(chan struct{}),
	}
	uc := staging.NewUseCase(routepostgres.NewStore(pool), barrier, time.Now)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	results := make(chan error, len(routes))
	for _, routeID := range routes {
		go func() {
			_, err := uc.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1})
			results <- err
		}()
	}
	if err := awaitRegistrations(ctx, barrier.arrived, len(routes)); err != nil {
		close(barrier.release)
		t.Fatalf("both staging sessions did not reach the registry: %v", err)
	}
	close(barrier.release)
	for range routes {
		if err := <-results; err != nil {
			t.Fatalf("concurrent staging: %v", err)
		}
	}
	for _, routeID := range routes {
		result, err := uc.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1})
		if err != nil || result.Status != staging.StatusReady || len(result.Targets) != 3 {
			t.Fatalf("confirmed staging = %+v, %v", result, err)
		}
		assertRegisteredOnce(t, f.pool, result.Targets)
		assertNoPublicRevision(t, f.pool, routeID)
	}
}
