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
		var latitude, longitude float64
		if err := pool.QueryRow(ctx, `
			SELECT ST_Y(point), ST_X(point)
			FROM (SELECT ST_Transform(ST_SetSRID(ST_MakePoint($1, $2), 25829), 4326) AS point) p
		`, easting, northing).Scan(&latitude, &longitude); err != nil {
			t.Fatalf("make WGS 84 fixture point: %v", err)
		}
		return forecast.Point{Latitude: latitude, Longitude: longitude}
	}

	center := projectedPoint(t, 500250, 4700250)
	nearby := projectedPoint(t, 500300, 4700200)
	first, err := normalizer.Normalize(ctx, center)
	if err != nil {
		t.Fatalf("normalize first point: %v", err)
	}
	second, err := normalizer.Normalize(ctx, nearby)
	if err != nil {
		t.Fatalf("normalize nearby point: %v", err)
	}
	if first != second {
		t.Fatalf("points in one cell normalized differently: first=%+v second=%+v", first, second)
	}

	adjacent, err := normalizer.Normalize(ctx, projectedPoint(t, 500750, 4700250))
	if err != nil {
		t.Fatalf("normalize adjacent point: %v", err)
	}
	if first.EastingIndex == adjacent.EastingIndex && first.NorthingIndex == adjacent.NorthingIndex {
		t.Fatalf("adjacent cells collided: first=%+v adjacent=%+v", first, adjacent)
	}

	boundary, err := normalizer.Normalize(ctx, projectedPoint(t, 500000, 4700000))
	if err != nil {
		t.Fatalf("normalize boundary point: %v", err)
	}
	if boundary.EastingIndex != 1000 || boundary.NorthingIndex != 9400 {
		t.Fatalf("boundary cell = (%d, %d), want floor-assigned (1000, 9400)", boundary.EastingIndex, boundary.NorthingIndex)
	}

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
			cell, err := normalizer.Normalize(ctx, projectedPoint(t, tc.easting, tc.northing))
			if err != nil {
				t.Fatalf("normalize point near cell edge: %v", err)
			}
			if cell.EastingIndex != tc.wantEasting || cell.NorthingIndex != tc.wantNorthing {
				t.Fatalf("cell = (%d, %d), want (%d, %d)", cell.EastingIndex, cell.NorthingIndex, tc.wantEasting, tc.wantNorthing)
			}
		})
	}

	galicia, err := normalizer.Normalize(ctx, forecast.Point{Latitude: 42.5, Longitude: -8.5})
	if err != nil {
		t.Fatalf("normalize Galicia point: %v", err)
	}
	if !(galicia.Center.Latitude >= -90 && galicia.Center.Latitude <= 90) || !(galicia.Center.Longitude >= -180 && galicia.Center.Longitude <= 180) {
		t.Fatalf("cell centre is not WGS 84: %+v", galicia.Center)
	}
	var displacement float64
	if err := pool.QueryRow(ctx, `
		SELECT ST_Distance(
			ST_Transform(ST_SetSRID(ST_MakePoint($1, $2), 4326), 25829),
			ST_Transform(ST_SetSRID(ST_MakePoint($3, $4), 4326), 25829)
		)
	`, -8.5, 42.5, galicia.Center.Longitude, galicia.Center.Latitude).Scan(&displacement); err != nil {
		t.Fatalf("measure normalized displacement: %v", err)
	}
	if displacement > math.Sqrt(250*250+250*250)+0.01 {
		t.Fatalf("normalized point displacement = %f m, want at most approximately 354 m", displacement)
	}

	for _, point := range []forecast.Point{
		{Latitude: 90, Longitude: 0},
		{Latitude: -90, Longitude: 0},
		{Latitude: 0, Longitude: 180},
		{Latitude: 0, Longitude: -180},
	} {
		cell, err := normalizer.Normalize(ctx, point)
		if err != nil {
			t.Fatalf("normalize valid WGS 84 boundary point: %v", err)
		}
		if !(cell.Center.Latitude >= -90 && cell.Center.Latitude <= 90) || !(cell.Center.Longitude >= -180 && cell.Center.Longitude <= 180) {
			t.Fatalf("boundary point produced a non-WGS 84 centre: %+v", cell.Center)
		}
	}
}
