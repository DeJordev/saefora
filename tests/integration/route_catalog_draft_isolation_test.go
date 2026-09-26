//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRouteCatalogPublicRevisionIsolation(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()

	routeA := uuid.New()
	routeB := uuid.New()
	t.Cleanup(func() {
		deleteRouteAndRevisions(t, pool, routeA)
		deleteRouteAndRevisions(t, pool, routeB)
	})

	gpxA := []byte("<gpx><trk><name>A</name></trk></gpx>")
	gpxB := []byte("<gpx><trk><name>B</name></trk></gpx>")
	wktA := "LINESTRING(-8.5 42.8, -8.6 42.9)"
	wktB := "LINESTRING(-8.7 42.1, -8.8 42.2)"

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(ctx)

	revA, err := insertRouteDraftTx(ctx, tx, routeA, "Source A", gpxA, wktA, 1000.0, nil)
	if err != nil {
		t.Fatalf("insert route A: %v", err)
	}
	if _, err := insertRouteDraftTx(ctx, tx, routeB, "Source B", gpxB, wktB, 2000.0, nil); err != nil {
		t.Fatalf("insert route B: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit tx: %v", err)
	}

	// Attempting to point route B's public revision to route A's revision MUST fail foreign key constraint.
	_, err = pool.Exec(ctx, `
		UPDATE routes SET current_public_revision_id = $1 WHERE id = $2
	`, revA, routeB)
	if err == nil {
		t.Fatal("expected foreign key violation when setting public revision from different route, got nil")
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("expected foreign key violation (23503), got %v", err)
	}

	// Pointing route A's public revision to route A's revision succeeds.
	if _, err := pool.Exec(ctx, `
		UPDATE routes SET current_public_revision_id = $1 WHERE id = $2
	`, revA, routeA); err != nil {
		t.Fatalf("failed to set own revision as public revision: %v", err)
	}

	// Clear it back so cleanup succeeds smoothly.
	if _, err := pool.Exec(ctx, `
		UPDATE routes SET current_public_revision_id = NULL WHERE id = $1
	`, routeA); err != nil {
		t.Fatalf("failed to clear public revision: %v", err)
	}
}

func TestRouteCatalogAtomicDraftTransaction(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	routeID := uuid.New()
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(ctx)

	// Step 1: Insert route.
	if _, err := tx.Exec(ctx, `
		INSERT INTO routes (id, created_at, current_public_revision_id)
		VALUES ($1, now(), NULL)
	`, routeID); err != nil {
		t.Fatalf("insert route row: %v", err)
	}

	// Step 2: Attempt insert revision with negative distance (violating CHECK constraint).
	_, err = tx.Exec(ctx, `
		INSERT INTO route_revisions (
			route_id, revision_number, source, raw_gpx, track,
			distance_m, calculated_ascent_m, created_at
		)
		VALUES ($1, 1, 'Source', $2, ST_GeomFromText($3, 4326), $4, NULL, now())
	`, routeID, []byte("<gpx/>"), "LINESTRING(-8.5 42.8, -8.6 42.9)", -500.0)
	if err == nil {
		t.Fatal("expected revision insert to fail with constraint violation")
	}

	// Roll back transaction.
	_ = tx.Rollback(ctx)

	// Verify route was not left orphaned.
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM routes WHERE id = $1`, routeID).Scan(&count); err != nil {
		t.Fatalf("query route count: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 route rows after transaction failure, got %d", count)
	}
}
