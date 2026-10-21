//go:build integration

package integration_test

import (
	"context"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/galiciaboundary"
	"github.com/DeJordev/saefora/internal/locationexperience/eligibility"
	"github.com/DeJordev/saefora/internal/platform/database"
)

type lonLat struct{ longitude, latitude float64 }

func TestLocationExperienceEligibilityClassifiesSelectedPoints(t *testing.T) {
	pool := locationEligibilityPool(t)
	first, second := firstBoundaryEdge(t, pool)
	near := valencaBorderOffsets(t, pool)
	tests := []struct {
		name  string
		point lonLat
		want  eligibility.Outcome
	}{
		{name: "interior Santiago", point: lonLat{-8.5449, 42.8806}, want: eligibility.Inside},
		{name: "exterior Ponferrada", point: lonLat{-6.5980, 42.5466}, want: eligibility.Outside},
		{name: "exact boundary vertex", point: first, want: eligibility.Inside},
		{name: "boundary edge midpoint", point: lonLat{
			(first.longitude + second.longitude) / 2, (first.latitude + second.latitude) / 2,
		}, want: eligibility.Inside},
		{name: "10 m inside, within the route review band", point: near.inside, want: eligibility.Inside},
		{name: "10 m outside, with no exterior tolerance", point: near.outside, want: eligibility.Outside},
	}
	validator := eligibility.New(pool)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			result, err := validator.Validate(ctx, tt.point.longitude, tt.point.latitude)
			if err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if result.Outcome != tt.want || result.BoundaryEdition != galiciaboundary.Edition {
				t.Fatalf("Validate() = %+v, want %q with edition %q", result, tt.want, galiciaboundary.Edition)
			}
		})
	}
}

func TestLocationExperienceEligibilityCancellationIsUnavailable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := eligibility.New(locationEligibilityPool(t)).Validate(ctx, -8.5449, 42.8806)
	if !errors.Is(err, eligibility.ErrUnavailable) || !errors.Is(err, context.Canceled) {
		t.Fatalf("Validate() error = %v, want ErrUnavailable wrapping context.Canceled", err)
	}
}

func locationEligibilityPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool, err := database.NewPool(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure PostgreSQL pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// firstBoundaryEdge returns the first two exterior-ring vertices of the first
// source part, read back as exact doubles from the pinned artifact.
func firstBoundaryEdge(t *testing.T, pool *pgxpool.Pool) (lonLat, lonLat) {
	t.Helper()
	boundary := loadPinnedBoundary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var first, second lonLat
	err := pool.QueryRow(ctx, `
		WITH ring AS (
			SELECT ST_ExteriorRing(ST_GeometryN(ST_GeomFromWKB($1::bytea, 4258), 1)) AS geom
		)
		SELECT ST_X(ST_PointN(geom, 1)), ST_Y(ST_PointN(geom, 1)),
		       ST_X(ST_PointN(geom, 2)), ST_Y(ST_PointN(geom, 2))
		FROM ring
	`, boundary).Scan(&first.longitude, &first.latitude, &second.longitude, &second.latitude)
	if err != nil {
		t.Fatalf("read first boundary edge: %v", err)
	}
	return first, second
}

type borderOffsets struct{ inside, outside lonLat }

// valencaBorderOffsets places points 10 m either side of the Miño boundary point
// nearest to exterior Valença, along the line towards it. The exterior
// anchor keeps the nearest edge on the outer border, and the distance guard
// rejects a concave edge that would bring another boundary part closer.
func valencaBorderOffsets(t *testing.T, pool *pgxpool.Pool) borderOffsets {
	t.Helper()
	boundary := loadPinnedBoundary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `
		WITH edge AS MATERIALIZED (
			SELECT ST_Boundary(ST_Transform(ST_GeomFromWKB($1::bytea, 4258), 25829)) AS geom
		), anchor AS (
			SELECT ST_Transform(ST_SetSRID(ST_MakePoint(-8.6430, 42.0270), 4258), 25829) AS geom
		), vector AS (
			SELECT ST_ClosestPoint(edge.geom, anchor.geom) AS near, anchor.geom AS anchor
			FROM edge CROSS JOIN anchor
		), placed AS (
			SELECT offsets.distance, ST_Transform(ST_SetSRID(ST_MakePoint(
			           ST_X(near) + (ST_X(anchor) - ST_X(near)) / ST_Distance(anchor, near) * offsets.distance,
			           ST_Y(near) + (ST_Y(anchor) - ST_Y(near)) / ST_Distance(anchor, near) * offsets.distance),
			       25829), 4258) AS geom
			FROM vector CROSS JOIN unnest(ARRAY[-10.0, 10.0]::float8[]) AS offsets(distance)
		)
		SELECT ST_X(placed.geom), ST_Y(placed.geom), placed.distance,
		       ST_Distance(ST_Transform(placed.geom, 25829), edge.geom)
		FROM placed CROSS JOIN edge
		ORDER BY placed.distance
	`, boundary)
	if err != nil {
		t.Fatalf("construct border-offset fixture: %v", err)
	}
	defer rows.Close()
	var points []lonLat
	for rows.Next() {
		var point lonLat
		var named, actual float64
		if err := rows.Scan(&point.longitude, &point.latitude, &named, &actual); err != nil {
			t.Fatalf("read border-offset fixture: %v", err)
		}
		if math.Abs(math.Abs(named)-actual) > 1e-3 {
			t.Fatalf("border-offset fixture named %.3f m lies %.6f m from the boundary", named, actual)
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil || len(points) != 2 {
		t.Fatalf("read border-offset fixture: %d points, %v", len(points), err)
	}
	return borderOffsets{inside: points[0], outside: points[1]}
}

func loadPinnedBoundary(t *testing.T) []byte {
	t.Helper()
	boundary, err := galiciaboundary.Load()
	if err != nil {
		t.Fatalf("load pinned Galicia boundary: %v", err)
	}
	return boundary
}
