package derive_test

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	"github.com/DeJordev/saefora/internal/routesourcing/osm"
)

const ascType = "application/asc"

func TestDerivePRG170(t *testing.T) {
	relation, got := derivePRG170(t)
	if got.DurationMinutes != 126 || got.AscentMeters != 254 || got.DescentMeters != 5 || math.Round(got.LengthMeters) != 6620 {
		t.Fatalf("duration, ascent, descent, length = %d, %d, %d, %.2f", got.DurationMinutes, got.AscentMeters, got.DescentMeters, got.LengthMeters)
	}
	if got.DurationFromSource {
		t.Fatal("seed duration should be derived")
	}
	if want := []int{0, 169, 354}; !slices.Equal(pointIndices(got), want) {
		t.Fatalf("point indices = %v, want %v", pointIndices(got), want)
	}
	for i, want := range []float64{11.0, 76.4, 261.7} {
		p := got.Points[i]
		if p.Coordinate != relation.Track[p.VertexIndex] || math.Round(p.ElevationMeters*10)/10 != want {
			t.Fatalf("point %d = %+v, want source vertex and %.1f m", i, p, want)
		}
	}
}

func derivePRG170(t *testing.T) (osm.Relation, derive.Result) {
	t.Helper()
	data, err := os.ReadFile("../osm/testdata/relation-5434597-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	relation, err := osm.Normalize(data, 5434597)
	if err != nil {
		t.Fatal(err)
	}
	raster, err := os.Open("testdata/ign-mdt25-prg170.asc")
	if err != nil {
		t.Fatal(err)
	}
	defer raster.Close()
	grid, err := derive.DecodeGrid(raster, "multipart/mixed; boundary=wcs")
	if err != nil {
		t.Fatal(err)
	}
	got, err := derive.Route(relation.Track, relation.DurationMinutes, grid)
	if err != nil {
		t.Fatal(err)
	}
	return relation, got
}

func TestGridBilinearInterpolation(t *testing.T) {
	grid := mustGrid(t, gridHeader(2, 2, 0.002, 0.001)+"0 10\n20 50\n")
	got, err := grid.Elevation(routecatalog.Coordinate{Longitude: 0.002, Latitude: 0.001})
	if err != nil || math.Abs(got-20) > 1e-10 {
		t.Fatalf("elevation = %.12f, err = %v, want 20 m", got, err)
	}
}

func TestDecodeRejectsMalformedWCS(t *testing.T) {
	header := gridHeader(2, 2, 0.001, 0.001)
	body := header + "1 2\n3 4\n"
	const boundary = "multipart/mixed; boundary=wcs"
	const part = "--wcs\r\nContent-Type: application/asc\r\n\r\n"
	for _, tc := range []struct{ name, media, body string }{
		{"missing dimension", ascType, strings.Replace(header, "ncols 2\n", "", 1) + "1 2\n3 4\n"},
		{"duplicate dimension", ascType, "ncols 2\n" + body},
		{"short row", ascType, header + "1\n2 3 4\n"},
		{"extra row", ascType, body + "5 6\n"},
		{"non-finite cell", ascType, header + "1 NaN\n3 4\n"},
		{"zero spacing", ascType, gridHeader(2, 2, 0, 0.001) + "1 2\n3 4\n"},
		{"missing ASC", boundary, "--wcs\r\nContent-Type: text/xml\r\n\r\n<error/>\r\n--wcs--\r\n"},
		{"truncated envelope", boundary, part + body + "\r\n"},
		{"duplicate ASC", boundary, part + body + "\r\n" + part + body + "\r\n--wcs--\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := derive.DecodeGrid(strings.NewReader(tc.body), tc.media); !errors.Is(err, derive.ErrElevationUnavailable) {
				t.Fatalf("error = %v, want elevation_unavailable", err)
			}
		})
	}
}

func TestDeriveSamplesBetweenVerticesAndPreservesSourceDuration(t *testing.T) {
	// The intermediate ridge is absent from the source vertices.
	grid := mustGrid(t, gridHeader(9, 2, 0.00025, 0.001)+
		"0 0 5 20 18 0 0 7 4\n0 0 5 20 18 0 0 7 4\n")
	got, err := derive.Route(track(0.000125, 0.001375, 0.001875, 0.002), 720, grid)
	if err != nil {
		t.Fatal(err)
	}
	if got.AscentMeters != 26 || got.DescentMeters != 19 {
		t.Fatalf("ascent/descent = %d/%d, want 26/19", got.AscentMeters, got.DescentMeters)
	}
	if got.DurationMinutes != 720 || !got.DurationFromSource {
		t.Fatalf("source duration = %d, source = %v", got.DurationMinutes, got.DurationFromSource)
	}
}

func TestDeriveCountsFiveMetersFromLastAcceptedElevation(t *testing.T) {
	const cell = 1.0 / 8192
	grid := mustGrid(t, gridHeader(7, 2, cell, 0.001)+
		"10 14 15 11 10 13 13\n10 14 15 11 10 13 13\n")
	got, err := derive.Route(track(0.5*cell, 1.5*cell, 2.5*cell, 3.5*cell, 4.5*cell, 5.5*cell), 0, grid)
	if err != nil {
		t.Fatal(err)
	}
	if got.AscentMeters != 5 || got.DescentMeters != 5 || got.Points[1].VertexIndex != 2 {
		t.Fatalf("expected one 5 m ascent and descent, and summit at vertex 2: %+v", got)
	}
}

func TestDeriveOmission(t *testing.T) {
	flat := mustGrid(t, gridHeader(4, 2, 0.001, 0.001)+"0 0 0 0\n0 0 0 0\n")
	noData := mustGrid(t, gridHeader(5, 2, 0.001, 0.001)+"NODATA_value -9999\n0 0 -9999 0 0\n0 0 0 0 0\n")
	long := mustGrid(t, gridHeader(4, 2, 0.5, 0.001)+"0 0 0 0\n0 0 0 0\n")
	for _, tc := range []struct {
		name     string
		grid     *derive.Grid
		track    []routecatalog.Coordinate
		duration int
		want     error
	}{
		{"interior no-data", noData, track(0.00075, 0.004, 0.00425), 0, derive.ErrElevationUnavailable},
		{"outside", flat, track(0.00025, 0.001, 0.002), 0, derive.ErrElevationUnavailable},
		{"zero-value raster", &derive.Grid{}, track(0, 0.001, 0.002), 0, derive.ErrElevationUnavailable},
		{"two distinct positions", flat, track(0.00075, 0.00075, 0.002), 0, derive.ErrInsufficientEvaluationPoints},
		{"declared duration over limit", flat, track(0.00075, 0.001, 0.002), 721, derive.ErrDurationOutOfRange},
		{"derived duration over limit", long, track(0.3, 0.6, 1.1), 0, derive.ErrDurationOutOfRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := derive.Route(tc.track, tc.duration, tc.grid); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestDeriveLoopPreservesStartAndFinishAndFillsLongGaps(t *testing.T) {
	grid := mustGrid(t, gridHeader(5, 2, 0.05, 0.001)+
		"0 0 0 0 0\n0 0 0 0 0\n")
	got, err := derive.Route(track(0.03125, 0.0625, 0.1, 0.125, 0.15625, 0.1875, 0.15625, 0.114, 0.09375, 0.0625, 0.03125), 0, grid)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{0, 2, 5, 7, 10}; !slices.Equal(pointIndices(got), want) {
		t.Fatalf("loop point indices = %v, want %v", pointIndices(got), want)
	}
	first, last := got.Points[0], got.Points[4]
	if first.Coordinate != last.Coordinate || first.AlongMeters != 0 || last.AlongMeters != got.LengthMeters {
		t.Fatalf("loop endpoints = %+v / %+v", first, last)
	}
}

func pointIndices(result derive.Result) []int {
	var indices []int
	for _, p := range result.Points {
		indices = append(indices, p.VertexIndex)
	}
	return indices
}

func gridHeader(cols, rows int, dx, dy float64) string {
	return fmt.Sprintf("ncols %d\nnrows %d\nxllcorner 0\nyllcorner 0\ndx %g\ndy %g\n", cols, rows, dx, dy)
}

func mustGrid(t *testing.T, body string) *derive.Grid {
	t.Helper()
	grid, err := derive.DecodeGrid(strings.NewReader(body), ascType)
	if err != nil {
		t.Fatal(err)
	}
	return grid
}

func track(longitudes ...float64) []routecatalog.Coordinate {
	line := make([]routecatalog.Coordinate, len(longitudes))
	for i, longitude := range longitudes {
		line[i] = routecatalog.Coordinate{Latitude: 0.001, Longitude: longitude}
	}
	return line
}

func TestDeriveEstimatesDurationWithDIN33466Rates(t *testing.T) {
	const cell = 1.0 / 8192
	grid := mustGrid(t, gridHeader(6, 2, cell, 0.001)+
		"0 600 100 0 0 0\n0 600 100 0 0 0\n")
	got, err := derive.Route(track(0.5*cell, 1.5*cell, 2.5*cell, 3.5*cell, 4.5*cell), 0, grid)
	if err != nil {
		t.Fatal(err)
	}
	// 600 m up at 300 m/h and 600 m down at 500 m/h dominate the 54 m walk:
	// ceil(60 × (3.2 h + 0.0068 h / 2)) = 193 minutes.
	if got.AscentMeters != 600 || got.DescentMeters != 600 || got.DurationMinutes != 193 || got.DurationFromSource {
		t.Fatalf("ascent, descent, duration, source = %d, %d, %d, %v", got.AscentMeters, got.DescentMeters, got.DurationMinutes, got.DurationFromSource)
	}
}

func TestDeriveBreaksPointTiesTowardTheStart(t *testing.T) {
	const cell = 1.0 / 8192
	equalSummits := mustGrid(t, gridHeader(6, 2, cell, 0.001)+"0 9 0 9 0 0\n0 9 0 9 0 0\n")
	flat := mustGrid(t, gridHeader(4, 2, cell, 0.001)+"0 0 0 0\n0 0 0 0\n")
	for _, tc := range []struct {
		name  string
		grid  *derive.Grid
		track []routecatalog.Coordinate
		want  []int
	}{
		// The first of two equally high vertices is the summit.
		{"summit", equalSummits, track(0.5*cell, 1.5*cell, 2.5*cell, 3.5*cell, 4.5*cell), []int{0, 1, 4}},
		// A repeated vertex at the exact midpoint gives two equally close candidates.
		{"midpoint", flat, track(0.5*cell, 1.5*cell, 1.5*cell, 2.5*cell), []int{0, 1, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := derive.Route(tc.track, 0, tc.grid)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(pointIndices(got), tc.want) {
				t.Fatalf("point indices = %v, want %v", pointIndices(got), tc.want)
			}
		})
	}
}
