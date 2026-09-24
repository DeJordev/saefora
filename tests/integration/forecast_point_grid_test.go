//go:build integration

package integration_test

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

func TestForecastPointGrid(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	normalizer := forecastpostgres.NewPointGridNormalizer(pool)
	projectedPoint := func(t *testing.T, easting, northing float64) forecast.Point {
		t.Helper()
		return projectedGridPoint(ctx, t, pool, easting, northing)
	}

	first := normalizeGridPoint(ctx, t, normalizer, "first point", projectedPoint(t, 500250, 4700250))
	second := normalizeGridPoint(ctx, t, normalizer, "nearby point", projectedPoint(t, 500300, 4700200))
	if first != second {
		t.Fatalf("points in one cell normalized differently: first=%+v second=%+v", first, second)
	}

	adjacent := normalizeGridPoint(ctx, t, normalizer, "adjacent point", projectedPoint(t, 500750, 4700250))
	if first.EastingIndex == adjacent.EastingIndex && first.NorthingIndex == adjacent.NorthingIndex {
		t.Fatalf("adjacent cells collided: first=%+v adjacent=%+v", first, adjacent)
	}

	boundary := normalizeGridPoint(ctx, t, normalizer, "boundary point", projectedPoint(t, 500000, 4700000))
	if boundary.EastingIndex != 1000 || boundary.NorthingIndex != 9400 {
		t.Fatalf("boundary cell = (%d, %d), want floor-assigned (1000, 9400)", boundary.EastingIndex, boundary.NorthingIndex)
	}

	assertGridEdgeCells(ctx, t, normalizer, projectedPoint)

	input := forecast.Point{Latitude: 42.5, Longitude: -8.5}
	galicia := normalizeGridPoint(ctx, t, normalizer, "Galicia point", input)
	assertWGS84Center(t, "cell centre is not WGS 84", galicia.Center)
	if displacement := projectedDistanceMetres(ctx, t, pool, input, galicia.Center); displacement > math.Sqrt(250*250+250*250)+0.01 {
		t.Fatalf("normalized point displacement = %f m, want at most approximately 354 m", displacement)
	}

	assertWGS84BoundaryCells(ctx, t, normalizer)
}

// assertGridEdgeCells normalizes points a centimetre either side of cell
// edges and of the projection origin, requiring floor assignment.
func assertGridEdgeCells(ctx context.Context, t *testing.T, normalizer *forecastpostgres.PointGridNormalizer, projectedPoint func(*testing.T, float64, float64) forecast.Point) {
	t.Helper()
	for _, tc := range []struct {
		name                      string
		easting, northing         float64
		wantEasting, wantNorthing int64
	}{
		{name: "west of easting edge", easting: 499999.99, northing: 4700250, wantEasting: 999, wantNorthing: 9400},
		{name: "east of easting edge", easting: 500000.01, northing: 4700250, wantEasting: 1000, wantNorthing: 9400},
		{name: "south of northing edge", easting: 500250, northing: 4699999.99, wantEasting: 1000, wantNorthing: 9399},
		{name: "north of northing edge", easting: 500250, northing: 4700000.01, wantEasting: 1000, wantNorthing: 9400},
		{name: "negative side of origin", easting: -0.01, northing: 4700250, wantEasting: -1, wantNorthing: 9400},
		{name: "positive side of origin", easting: 0.01, northing: 4700250, wantEasting: 0, wantNorthing: 9400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cell := normalizeGridPoint(ctx, t, normalizer, "point near cell edge", projectedPoint(t, tc.easting, tc.northing))
			if cell.EastingIndex != tc.wantEasting || cell.NorthingIndex != tc.wantNorthing {
				t.Fatalf("cell = (%d, %d), want (%d, %d)", cell.EastingIndex, cell.NorthingIndex, tc.wantEasting, tc.wantNorthing)
			}
		})
	}
}

// assertWGS84BoundaryCells normalizes valid extreme WGS 84 points, each of
// which must yield a WGS 84 cell centre.
func assertWGS84BoundaryCells(ctx context.Context, t *testing.T, normalizer *forecastpostgres.PointGridNormalizer) {
	t.Helper()
	for _, point := range []forecast.Point{
		{Latitude: 90, Longitude: 0},
		{Latitude: -90, Longitude: 0},
		{Latitude: 0, Longitude: 180},
		{Latitude: 0, Longitude: -180},
	} {
		cell := normalizeGridPoint(ctx, t, normalizer, "valid WGS 84 boundary point", point)
		assertWGS84Center(t, "boundary point produced a non-WGS 84 centre", cell.Center)
	}
}

// projectedGridPoint converts an ETRS89 / UTM 29N coordinate to WGS 84.
func projectedGridPoint(ctx context.Context, t *testing.T, pool *pgxpool.Pool, easting, northing float64) forecast.Point {
	t.Helper()
	var latitude, longitude float64
	if err := pool.QueryRow(ctx, `
		SELECT ST_Y(point), ST_X(point)
		FROM (SELECT ST_Transform(ST_SetSRID(ST_MakePoint($1, $2), 25829), 4326) AS point) p
	`, easting, northing).Scan(&latitude, &longitude); err != nil {
		t.Fatalf("make WGS 84 fixture point: %v", err)
	}
	return forecast.Point{Latitude: latitude, Longitude: longitude}
}

func normalizeGridPoint(ctx context.Context, t *testing.T, normalizer *forecastpostgres.PointGridNormalizer, name string, point forecast.Point) forecast.PointGridCell {
	t.Helper()
	cell, err := normalizer.Normalize(ctx, point)
	if err != nil {
		t.Fatalf("normalize %s: %v", name, err)
	}
	return cell
}

func assertWGS84Center(t *testing.T, failure string, center forecast.Point) {
	t.Helper()
	if !(center.Latitude >= -90 && center.Latitude <= 90) || !(center.Longitude >= -180 && center.Longitude <= 180) {
		t.Fatalf("%s: %+v", failure, center)
	}
}

// projectedDistanceMetres measures from and to in ETRS89 / UTM 29N.
func projectedDistanceMetres(ctx context.Context, t *testing.T, pool *pgxpool.Pool, from, to forecast.Point) float64 {
	t.Helper()
	var distance float64
	if err := pool.QueryRow(ctx, `
		SELECT ST_Distance(
			ST_Transform(ST_SetSRID(ST_MakePoint($1, $2), 4326), 25829),
			ST_Transform(ST_SetSRID(ST_MakePoint($3, $4), 4326), 25829)
		)
	`, from.Longitude, from.Latitude, to.Longitude, to.Latitude).Scan(&distance); err != nil {
		t.Fatalf("measure normalized displacement: %v", err)
	}
	return distance
}
