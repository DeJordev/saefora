//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func routeCatalogPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func deleteRouteAndRevisions(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	exec := func(sql string, args ...any) {
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Logf("deleteRouteAndRevisions error executing %s: %v", sql, err)
		}
	}

	exec(`UPDATE routes SET current_public_revision_id = NULL, withdrawn_at = NULL WHERE id = $1`, routeID)
	exec(`
		UPDATE route_revisions SET
			duplicate_resolution_id = NULL,
			derived_from_revision_id = NULL,
			resolved_into_revision_id = NULL
		WHERE route_id = $1
	`, routeID)
	exec(`
		UPDATE route_revisions SET
			derived_from_revision_id = NULL,
			resolved_into_revision_id = NULL
		WHERE derived_from_revision_id IN (SELECT id FROM route_revisions WHERE route_id = $1)
		   OR resolved_into_revision_id IN (SELECT id FROM route_revisions WHERE route_id = $1)
	`, routeID)
	exec(`
		UPDATE route_revisions SET duplicate_resolution_id = NULL
		WHERE duplicate_resolution_id IN (
			SELECT id FROM route_duplicate_resolutions
			WHERE source_route_id = $1 OR target_route_id = $1
			   OR source_revision_id IN (SELECT id FROM route_revisions WHERE route_id = $1)
			   OR created_revision_id IN (SELECT id FROM route_revisions WHERE route_id = $1)
		)
	`, routeID)
	exec(`DELETE FROM route_sync_blocks WHERE route_id = $1`, routeID)
	exec(`DELETE FROM route_withdrawal_decisions WHERE route_id = $1`, routeID)
	exec(`DELETE FROM route_permission_expiries WHERE route_id = $1`, routeID)
	exec(`DELETE FROM route_publication_decisions WHERE route_id = $1`, routeID)
	exec(`
		DELETE FROM route_target_references
		WHERE route_revision_id IN (SELECT id FROM route_revisions WHERE route_id = $1)
	`, routeID)
	exec(`DELETE FROM route_target_stagings WHERE route_id = $1`, routeID)
	exec(`
		DELETE FROM route_revision_points
		WHERE route_revision_id IN (SELECT id FROM route_revisions WHERE route_id = $1)
	`, routeID)
	exec(`
		DELETE FROM route_boundary_findings
		WHERE decision_id IN (SELECT id FROM route_revision_decisions WHERE route_id = $1)
	`, routeID)
	exec(`DELETE FROM route_revision_decisions WHERE route_id = $1`, routeID)
	exec(`
		DELETE FROM route_duplicate_resolutions
		WHERE source_route_id = $1 OR target_route_id = $1
		   OR source_revision_id IN (SELECT id FROM route_revisions WHERE route_id = $1)
		   OR created_revision_id IN (SELECT id FROM route_revisions WHERE route_id = $1)
	`, routeID)
	exec(`DELETE FROM route_revision_sources WHERE route_id = $1`, routeID)
	exec(`DELETE FROM route_revisions WHERE route_id = $1`, routeID)
	exec(`DELETE FROM route_source_identities WHERE route_id = $1`, routeID)
	exec(`DELETE FROM routes WHERE id = $1`, routeID)
}

func insertRouteDraftTx(
	ctx context.Context,
	tx pgx.Tx,
	routeID uuid.UUID,
	source string,
	gpxBytes []byte,
	trackWKT string,
	distanceM float64,
	ascentM *float64,
) (int64, error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO routes (id, created_at, current_public_revision_id)
		VALUES ($1, now(), NULL)
	`, routeID); err != nil {
		return 0, err
	}

	var revID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO route_revisions (
			route_id, revision_number, source, raw_gpx, track,
			distance_m, calculated_ascent_m, created_at
		)
		VALUES ($1, 1, $2, $3, ST_GeomFromText($4, 4326), $5, $6, now())
		RETURNING id
	`, routeID, source, gpxBytes, trackWKT, distanceM, ascentM).Scan(&revID)
	return revID, err
}

func TestRouteCatalogPersistPrivateDraft(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()

	t.Run("persists draft with calculated ascent", func(t *testing.T) {
		routeID := uuid.New()
		t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })

		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin transaction: %v", err)
		}
		defer tx.Rollback(ctx)

		ascent := 350.5
		gpxContent := []byte("<gpx version=\"1.1\"><trk><name>Test</name></trk></gpx>")
		wkt := "LINESTRING(-8.54 42.88, -8.55 42.89)"
		revID, err := insertRouteDraftTx(ctx, tx, routeID, "Muntis de Galicia", gpxContent, wkt, 15420.0, &ascent)
		if err != nil {
			t.Fatalf("insert draft route: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit transaction: %v", err)
		}

		assertPersistedDraft(t, pool, routeID, revID, "Muntis de Galicia", gpxContent, "LINESTRING(-8.54 42.88,-8.55 42.89)", 15420.0, &ascent, false)
	})

	t.Run("persists draft with absent ascent", func(t *testing.T) {
		routeID := uuid.New()
		t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })

		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin transaction: %v", err)
		}
		defer tx.Rollback(ctx)

		gpxContent := []byte("<gpx version=\"1.1\"><trk><name>No Elevation</name></trk></gpx>")
		wkt := "LINESTRING(-8.60 42.20, -8.61 42.21)"
		revID, err := insertRouteDraftTx(ctx, tx, routeID, "Senderos", gpxContent, wkt, 8200.0, nil)
		if err != nil {
			t.Fatalf("insert draft route: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit transaction: %v", err)
		}

		assertPersistedDraft(t, pool, routeID, revID, "Senderos", gpxContent, "LINESTRING(-8.6 42.2,-8.61 42.21)", 8200.0, nil, false)
	})

	t.Run("persists loop track", func(t *testing.T) {
		routeID := uuid.New()
		t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })

		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin transaction: %v", err)
		}
		defer tx.Rollback(ctx)

		ascent := 120.0
		gpxContent := []byte("<gpx version=\"1.1\"><trk><name>Loop</name></trk></gpx>")
		wkt := "LINESTRING(-8.50 42.80, -8.51 42.81, -8.52 42.805, -8.50 42.80)"
		revID, err := insertRouteDraftTx(ctx, tx, routeID, "Circular", gpxContent, wkt, 5100.0, &ascent)
		if err != nil {
			t.Fatalf("insert loop draft route: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit transaction: %v", err)
		}

		assertPersistedDraft(t, pool, routeID, revID, "Circular", gpxContent, "LINESTRING(-8.5 42.8,-8.51 42.81,-8.52 42.805,-8.5 42.8)", 5100.0, &ascent, true)
	})
}

func assertRouteMetadata(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) {
	t.Helper()
	var pubRev *int64
	var createdAt time.Time
	err := pool.QueryRow(context.Background(), `
		SELECT current_public_revision_id, created_at FROM routes WHERE id = $1
	`, routeID).Scan(&pubRev, &createdAt)
	if err != nil {
		t.Fatalf("query route %s: %v", routeID, err)
	}
	if pubRev != nil {
		t.Fatalf("expected current_public_revision_id to be NULL for new draft, got %d", *pubRev)
	}
	if createdAt.IsZero() {
		t.Fatal("expected non-zero created_at on route")
	}
}

type persistedRevisionData struct {
	revNum    int
	source    string
	rawGPX    []byte
	actualWKT string
	srid      int
	distance  float64
	ascent    *float64
	isClosed  bool
}

func queryPersistedRevision(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, revID int64) persistedRevisionData {
	t.Helper()
	var d persistedRevisionData
	err := pool.QueryRow(context.Background(), `
		SELECT revision_number, source, raw_gpx, ST_AsText(track), ST_SRID(track),
		       distance_m, calculated_ascent_m, ST_IsClosed(track)
		FROM route_revisions WHERE id = $1 AND route_id = $2
	`, revID, routeID).Scan(
		&d.revNum, &d.source, &d.rawGPX, &d.actualWKT, &d.srid, &d.distance, &d.ascent, &d.isClosed,
	)
	if err != nil {
		t.Fatalf("query route revision %d: %v", revID, err)
	}
	return d
}

func assertRevisionBasics(t *testing.T, d persistedRevisionData, wantSource string, wantGPX []byte) {
	t.Helper()
	if d.revNum != 1 {
		t.Fatalf("expected revision_number 1, got %d", d.revNum)
	}
	if d.source != wantSource {
		t.Fatalf("expected source %q, got %q", wantSource, d.source)
	}
	if !bytes.Equal(d.rawGPX, wantGPX) {
		t.Fatal("raw_gpx bytes do not match original input")
	}
}

func assertRevisionSpatial(
	t *testing.T,
	d persistedRevisionData,
	wantWKT string,
	wantDistance float64,
	wantAscent *float64,
	wantClosed bool,
) {
	t.Helper()
	if d.actualWKT != wantWKT {
		t.Fatalf("expected track WKT %q, got %q", wantWKT, d.actualWKT)
	}
	if d.srid != 4326 {
		t.Fatalf("expected SRID 4326, got %d", d.srid)
	}
	if d.distance != wantDistance {
		t.Fatalf("expected distance %f, got %f", wantDistance, d.distance)
	}
	assertAscentEqual(t, wantAscent, d.ascent)
	if d.isClosed != wantClosed {
		t.Fatalf("expected track isClosed %v, got %v", wantClosed, d.isClosed)
	}
}

func assertAscentEqual(t *testing.T, want, got *float64) {
	t.Helper()
	if want == nil && got == nil {
		return
	}
	if want == nil || got == nil || *want != *got {
		t.Fatalf("ascent mismatch: want %v, got %v", want, got)
	}
}

func assertPersistedDraft(
	t *testing.T,
	pool *pgxpool.Pool,
	routeID uuid.UUID,
	revID int64,
	wantSource string,
	wantGPX []byte,
	wantWKT string,
	wantDistance float64,
	wantAscent *float64,
	wantClosed bool,
) {
	t.Helper()
	assertRouteMetadata(t, pool, routeID)
	data := queryPersistedRevision(t, pool, routeID, revID)
	assertRevisionBasics(t, data, wantSource, wantGPX)
	assertRevisionSpatial(t, data, wantWKT, wantDistance, wantAscent, wantClosed)
}
