//go:build integration

package integration_test

import (
	"context"
	"math"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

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
