//go:build integration

package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRouteCatalogOfficialBoundaryContainsCoastalIslands(t *testing.T) {
	inspection := inspectOfficialBoundary(t)
	if !inspection.valid {
		t.Fatal("dissolved official boundary is invalid")
	}
	if inspection.components < 2 {
		t.Fatalf("expected mainland and separate coastal polygon components, got %d", inspection.components)
	}
	if inspection.areaDifference > 1e-3 {
		t.Fatalf("dissolving adjacent source parts changed area by %.9f square metres", inspection.areaDifference)
	}
	if !inspection.ciesCovered {
		t.Fatal("official boundary extract omits the Cíes island fixture")
	}
}

type boundaryInspection struct {
	valid          bool
	components     int
	areaDifference float64
	ciesCovered    bool
}

func inspectOfficialBoundary(t *testing.T) boundaryInspection {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure PostgreSQL pool: %v", err)
	}
	defer pool.Close()

	boundary, err := os.ReadFile(filepath.Join(
		"..", "..", "internal", "routecatalog", "geography", "data", "galicia-2026-07-28.wkb",
	))
	if err != nil {
		t.Fatalf("read pinned Galicia boundary: %v", err)
	}

	var result boundaryInspection
	err = pool.QueryRow(ctx, `
		WITH source AS (
			SELECT ST_GeomFromWKB($1::bytea, 4258) AS geom
		), dissolved AS (
			SELECT ST_UnaryUnion(geom) AS geom FROM source
		)
		SELECT ST_IsValid(dissolved.geom),
		       ST_NumGeometries(dissolved.geom),
		       ABS(ST_Area(ST_Transform(source.geom, 25829)) -
		           ST_Area(ST_Transform(dissolved.geom, 25829))),
		       ST_Covers(dissolved.geom, ST_SetSRID(ST_MakePoint(-8.901, 42.23), 4258))
		FROM source CROSS JOIN dissolved
	`, boundary).Scan(&result.valid, &result.components, &result.areaDifference, &result.ciesCovered)
	if err != nil {
		t.Fatalf("inspect pinned Galicia boundary in PostGIS: %v", err)
	}
	return result
}
