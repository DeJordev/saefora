//go:build integration

package integration_test

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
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

func TestRouteCatalogWholeLineEligibilityAndReviewBand(t *testing.T) {
	pool := routeGeographyPool(t)
	inside := gpx.Point{Latitude: 42.7, Longitude: -8.3}
	outside := gpx.Point{Latitude: 42.7, Longitude: -5.0}
	tests := []struct {
		name    string
		track   gpx.Track
		indices []int
		want    geography.Status
	}{
		{
			name:  "interior line",
			track: track(inside, gpx.Point{Latitude: 42.71, Longitude: -8.29}),
			want:  geography.Eligible,
		},
		{
			name:  "interior loop",
			track: track(inside, gpx.Point{Latitude: 42.71, Longitude: -8.29}, gpx.Point{Latitude: 42.72, Longitude: -8.31}, inside),
			want:  geography.Eligible,
		},
		{
			name:  "middle leaves although endpoints are inside",
			track: track(inside, outside, inside),
			want:  geography.Ineligible,
		},
		{
			name:    "selected point on clear excursion",
			track:   track(inside, outside, inside),
			indices: []int{1},
			want:    geography.Ineligible,
		},
		{
			name:  "whole track clearly outside",
			track: track(outside, gpx.Point{Latitude: 42.71, Longitude: -5.01}),
			want:  geography.Ineligible,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRouteStatus(t, pool, tt.track, tt.indices, nil, tt.want)
		})
	}

	for _, tc := range []struct {
		name    string
		anchor  [2]float64
		offsets []float64
		want    geography.Status
	}{
		// Interior cases add a farther second point: the nearest point alone
		// decides the outcome, so each case proves its named distance.
		{name: "inside at 39.99 m", anchor: [2]float64{-8.5, 42.5}, offsets: []float64{39.99, 41}, want: geography.NeedsReview},
		{name: "inside at exactly 40 m", anchor: [2]float64{-8.5, 42.5}, offsets: []float64{40, 41}, want: geography.NeedsReview},
		{name: "inside beyond 40 m", anchor: [2]float64{-8.5, 42.5}, offsets: []float64{40.01, 41}, want: geography.Eligible},
		{name: "outside at 39.99 m", anchor: [2]float64{-10, 42.5}, offsets: []float64{39.99, 39}, want: geography.NeedsReview},
		{name: "outside at exactly 40 m", anchor: [2]float64{-10, 42.5}, offsets: []float64{40, 39}, want: geography.NeedsReview},
		{name: "outside beyond 40 m", anchor: [2]float64{-10, 42.5}, offsets: []float64{40.01, 41}, want: geography.Ineligible},
		{name: "touching boundary", anchor: [2]float64{-8.5, 42.5}, offsets: []float64{0, 1}, want: geography.NeedsReview},
	} {
		t.Run(tc.name, func(t *testing.T) {
			points := routeBoundaryOffsetPoints(t, pool, tc.anchor, tc.offsets)
			candidate := track(points...)
			assertRouteStatus(t, pool, candidate, nil, nil, tc.want)
		})
	}

	t.Run("selected indices must remain in route order", func(t *testing.T) {
		candidate := track(inside, gpx.Point{Latitude: 42.71, Longitude: -8.29})
		if _, err := geography.Evaluate(context.Background(), pool, candidate, []int{1, 0}, nil); err == nil {
			t.Fatal("Evaluate() accepted decreasing selected-point indices")
		}
	})
}

func TestRouteCatalogManualFindingIsBoundAndCannotOverrideOutside(t *testing.T) {
	pool := routeGeographyPool(t)
	trackNearBoundary := track(routeBoundaryOffsetPoints(t, pool, [2]float64{-8.5, 42.5}, []float64{40, 39})...)
	first := assertRouteStatus(t, pool, trackNearBoundary, nil, nil, geography.NeedsReview)
	if first.Affected != "segment:1" {
		t.Fatalf("review result affected portions = %q, want the single band segment", first.Affected)
	}
	positive := positiveManualFinding(first)
	assertRouteStatus(t, pool, trackNearBoundary, nil, &positive, geography.Eligible)
	negative := positiveManualFinding(first)
	negative.WholeRouteInGalicia = false
	assertRouteStatus(t, pool, trackNearBoundary, nil, &negative, geography.Ineligible)

	positive.TrackIdentity = "different-track"
	assertRouteStatus(t, pool, trackNearBoundary, nil, &positive, geography.NeedsReview)

	outside := track(gpx.Point{Latitude: 42.7, Longitude: -5}, gpx.Point{Latitude: 42.71, Longitude: -5.01})
	clear := assertRouteStatus(t, pool, outside, nil, nil, geography.Ineligible)
	clearFinding := positiveManualFinding(clear)
	assertRouteStatus(t, pool, outside, nil, &clearFinding, geography.Ineligible)
}

func assertRouteStatus(t *testing.T, pool *pgxpool.Pool, candidate gpx.Track, indices []int, manual *geography.ManualFinding, want geography.Status) geography.Result {
	t.Helper()
	result, err := geography.Evaluate(context.Background(), pool, candidate, indices, manual)
	if err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}
	if result.Status != want {
		t.Fatalf("Evaluate() status = %q, want %q (reason %q)", result.Status, want, result.Reason)
	}
	if result.Status == geography.NeedsReview && (result.BoundaryEdition != "cnig-2026-07-28" || result.TrackIdentity == "" || result.Affected == "") {
		t.Fatalf("review result lacks boundary, track or affected-portion identity: %#v", result)
	}
	return result
}

func routeGeographyPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure PostgreSQL pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func track(points ...gpx.Point) gpx.Track {
	return gpx.Track{Points: points}
}

func routeBoundaryOffsetPoints(t *testing.T, pool *pgxpool.Pool, anchor [2]float64, offsets []float64) []gpx.Point {
	t.Helper()
	boundary, err := os.ReadFile(filepath.Join(
		"..", "..", "internal", "routecatalog", "geography", "data", "galicia-2026-07-28.wkb",
	))
	if err != nil {
		t.Fatalf("read pinned Galicia boundary: %v", err)
	}
	var points []gpx.Point
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `
		WITH area AS MATERIALIZED (
			SELECT ST_Transform(ST_UnaryUnion(ST_GeomFromWKB($1::bytea, 4258)), 25829) AS geom
		), coast AS (
			SELECT ST_Boundary(geom) AS geom FROM area
		), anchor AS (
			SELECT ST_Transform(ST_SetSRID(ST_MakePoint($2, $3), 4258), 25829) AS geom
		), nearest AS (
			SELECT ST_ClosestPoint(coast.geom, anchor.geom) AS edge, anchor.geom AS anchor
			FROM coast CROSS JOIN anchor
		), vector AS (
			SELECT edge, ST_X(anchor) - ST_X(edge) AS dx, ST_Y(anchor) - ST_Y(edge) AS dy,
			       ST_Distance(anchor, edge) AS length
			FROM nearest
		), placed AS (
			SELECT offsets.distance, ST_Transform(ST_SetSRID(ST_MakePoint(
			           ST_X(edge) + dx / length * offsets.distance,
			           ST_Y(edge) + dy / length * offsets.distance), 25829), 4326) AS geom
			FROM vector CROSS JOIN unnest($4::float8[]) AS offsets(distance)
		)
		-- The actual distance guards against a concave edge placing the point
		-- nearer to another boundary part than its named offset.
		SELECT ST_X(placed.geom), ST_Y(placed.geom), placed.distance,
		       ST_Distance(ST_Transform(placed.geom, 25829), coast.geom)
		FROM placed CROSS JOIN coast
		ORDER BY placed.distance
	`, boundary, anchor[0], anchor[1], offsets)
	if err != nil {
		t.Fatalf("construct boundary-offset fixture: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var point gpx.Point
		var named, actual float64
		if err := rows.Scan(&point.Longitude, &point.Latitude, &named, &actual); err != nil {
			t.Fatalf("read boundary-offset fixture: %v", err)
		}
		if math.Abs(actual-named) > 1e-6 {
			t.Fatalf("boundary-offset fixture named %.6f m lies %.9f m from the boundary", named, actual)
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read boundary-offset fixture: %v", err)
	}
	return points
}

func positiveManualFinding(result geography.Result) geography.ManualFinding {
	return geography.ManualFinding{
		BoundaryEdition:     result.BoundaryEdition,
		TrackIdentity:       result.TrackIdentity,
		Affected:            result.Affected,
		Reviewer:            "integration-reviewer",
		ReviewedAt:          time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC),
		Evidence:            "integration fixture review",
		Rationale:           "The complete line is within Galicia.",
		WholeRouteInGalicia: true,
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

// BenchmarkRouteCatalogEvaluateDenseTrack records classification cost for
// GPX-dense tracks up to the RC-01 point limit. It is evidence for the
// resource bound, not part of the gate: run it on demand with
// go test -tags=integration -run '^$' -bench RouteCatalogEvaluateDenseTrack -benchtime=1x ./tests/integration/
func BenchmarkRouteCatalogEvaluateDenseTrack(b *testing.B) {
	for _, tc := range []struct {
		name   string
		points int
		spanE  float64
		want   geography.Status
	}{
		{name: "interior_2", points: 2, spanE: 0.3, want: geography.Eligible},
		{name: "interior_10000", points: 10_000, spanE: 0.3, want: geography.Eligible},
		{name: "interior_100000", points: 100_000, spanE: 0.3, want: geography.Eligible},
		{name: "leaving_100000", points: 100_000, spanE: 2.6, want: geography.Ineligible},
	} {
		b.Run(tc.name, func(b *testing.B) {
			pool := routeGeographyPool(b)
			points := make([]gpx.Point, tc.points)
			for i := range points {
				points[i] = gpx.Point{
					Longitude: -8.40 + tc.spanE*float64(i)/float64(tc.points),
					Latitude:  42.60 + 0.002*math.Sin(float64(i)),
				}
			}
			candidate := track(points...)
			b.ResetTimer()
			for range b.N {
				result, err := geography.Evaluate(context.Background(), pool, candidate, nil, nil)
				if err != nil || result.Status != tc.want {
					b.Fatalf("Evaluate() = %q, %v; want %q", result.Status, err, tc.want)
				}
			}
		})
	}
}
