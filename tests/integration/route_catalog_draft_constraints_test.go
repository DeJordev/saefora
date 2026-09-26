//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func createRouteParent(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `
		INSERT INTO routes (id, created_at, current_public_revision_id)
		VALUES ($1, now(), NULL)
	`, routeID); err != nil {
		t.Fatalf("insert parent route: %v", err)
	}
}

func floatPtr(v float64) *float64 { return &v }

func TestRouteCatalogDraftSchemaConstraints(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()

	parentID := uuid.New()
	createRouteParent(t, pool, parentID)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, parentID) })

	validGPX := []byte("<gpx version=\"1.1\"><trk/></gpx>")
	validWKT := "LINESTRING(-8.5 42.8, -8.6 42.9)"
	validDistance := 1000.0

	cases := []struct {
		name      string
		routeID   uuid.UUID
		revNum    int
		source    string
		rawGPX    []byte
		geomSQL   string
		distance  float64
		ascent    *float64
		wantError bool
	}{
		{
			name:      "empty gpx rejected",
			routeID:   parentID,
			revNum:    2,
			source:    "Valid Source",
			rawGPX:    []byte{},
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "gpx exceeding 10 MiB rejected",
			routeID:   parentID,
			revNum:    3,
			source:    "Valid Source",
			rawGPX:    make([]byte, 10*1024*1024+1),
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "gpx exactly 10 MiB accepted",
			routeID:   parentID,
			revNum:    4,
			source:    "Valid Source",
			rawGPX:    make([]byte, 10*1024*1024),
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			wantError: false,
		},
		{
			name:      "blank source rejected",
			routeID:   parentID,
			revNum:    5,
			source:    "   ",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "wrong srid rejected",
			routeID:   parentID,
			revNum:    6,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 3857)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "wrong geometry type rejected",
			routeID:   parentID,
			revNum:    7,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('POINT(-8.5 42.8)', 4326)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "empty geometry rejected",
			routeID:   parentID,
			revNum:    8,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('LINESTRING EMPTY', 4326)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "3D geometry rejected",
			routeID:   parentID,
			revNum:    9,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('LINESTRING Z(-8.5 42.8 100, -8.6 42.9 200)', 4326)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "zero distance rejected",
			routeID:   parentID,
			revNum:    10,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  0.0,
			wantError: true,
		},
		{
			name:      "negative distance rejected",
			routeID:   parentID,
			revNum:    11,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  -50.0,
			wantError: true,
		},
		{
			name:      "NaN distance rejected",
			routeID:   parentID,
			revNum:    12,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  math.NaN(),
			wantError: true,
		},
		{
			name:      "infinite distance rejected",
			routeID:   parentID,
			revNum:    15,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  math.Inf(1),
			wantError: true,
		},
		{
			name:      "negative ascent rejected",
			routeID:   parentID,
			revNum:    13,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			ascent:    floatPtr(-10.0),
			wantError: true,
		},
		{
			name:      "NaN ascent rejected",
			routeID:   parentID,
			revNum:    16,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			ascent:    floatPtr(math.NaN()),
			wantError: true,
		},
		{
			name:      "infinite ascent rejected",
			routeID:   parentID,
			revNum:    17,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			ascent:    floatPtr(math.Inf(1)),
			wantError: true,
		},
		{
			name:      "zero ascent accepted",
			routeID:   parentID,
			revNum:    14,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			ascent:    floatPtr(0.0),
			wantError: false,
		},
		{
			name:      "zero revision number rejected",
			routeID:   parentID,
			revNum:    0,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "negative revision number rejected",
			routeID:   parentID,
			revNum:    -1,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			wantError: true,
		},
		{
			name:      "nonexistent route id rejected",
			routeID:   uuid.New(),
			revNum:    1,
			source:    "Valid Source",
			rawGPX:    validGPX,
			geomSQL:   "ST_GeomFromText('" + validWKT + "', 4326)",
			distance:  validDistance,
			wantError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			query := fmt.Sprintf(`
				INSERT INTO route_revisions (
					route_id, revision_number, source, raw_gpx, track,
					distance_m, calculated_ascent_m, created_at
				)
				VALUES ($1, $2, $3, $4, %s, $5, $6, now())
			`, tc.geomSQL)

			_, err := pool.Exec(ctx, query, tc.routeID, tc.revNum, tc.source, tc.rawGPX, tc.distance, tc.ascent)
			if tc.wantError && err == nil {
				t.Fatalf("expected constraint error, got nil")
			}
			if !tc.wantError && err != nil {
				t.Fatalf("expected valid insertion, got error: %v", err)
			}
		})
	}

	t.Run("duplicate revision number rejected", func(t *testing.T) {
		query := fmt.Sprintf(`
			INSERT INTO route_revisions (
				route_id, revision_number, source, raw_gpx, track,
				distance_m, calculated_ascent_m, created_at
			)
			VALUES ($1, 4, 'Duplicate', $2, ST_GeomFromText('%s', 4326), 100.0, NULL, now())
		`, validWKT)
		if _, err := pool.Exec(ctx, query, parentID, validGPX); err == nil {
			t.Fatal("expected duplicate revision_number to fail unique constraint")
		}
	})
}
