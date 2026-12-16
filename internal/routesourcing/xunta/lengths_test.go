package xunta_test

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

// palasMelideMeters is the pinned official length of 0004/e05.
const palasMelideMeters = 14600

// equatorTrack is a two-vertex track along the equator whose haversine
// length is the given number of metres.
func equatorTrack(meters float64) string {
	return fmt.Sprintf("0,0 %.17g,0", meters/6371008.8*180/math.Pi)
}

// fetchFrances reads synthetic 0004 stage folders through the client, under
// a portal description without a recognized inventory.
func fetchFrances(t *testing.T, folders string) map[string]xunta.Stage {
	t.Helper()
	page := withDescription(t, head+"etapas nas que se divide a ruta (non oficial) do camiño Francés.")
	got, err := xunta.NewClient(fixtureTransport(t, caminoFrances.handler(page, kmz(t, kml(folders))))).Fetch(t.Context(), caminoFrances.code)
	if err != nil {
		t.Fatal(err)
	}
	byKey := make(map[string]xunta.Stage, len(got.Stages))
	for _, stage := range got.Stages {
		byKey[stage.Identity.Key] = stage
	}
	return byKey
}

func TestFetchAcceptsStagesWithinTheInclusiveOfficialLengthBand(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ratio float64
		want  error
	}{
		{"lower bound", 0.85, nil},
		{"official length", 1, nil},
		{"upper bound", 1.15, nil},
		{"below the band", 0.8499, xunta.ErrLengthOutOfRange},
		{"above the band", 1.1501, xunta.ErrLengthOutOfRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage := fetchFrances(t, folder("e05- PALAS DE REI-MELIDE", placemark("e05t01", equatorTrack(tc.ratio*palasMelideMeters))))["0004/e05"]
			if !errors.Is(stage.Err, tc.want) || (tc.want == nil) != (len(stage.Track) == 2) {
				t.Fatalf("stage at %.4f of its official length = %d vertices, error = %v", tc.ratio, len(stage.Track), stage.Err)
			}
			if tc.want != nil && stage.JoinsMeters != nil {
				t.Fatalf("rejected stage keeps joins %v", stage.JoinsMeters)
			}
		})
	}
}

func TestFetchWithdrawsTheTrackOfAStageWithoutAnOfficialLength(t *testing.T) {
	// 0004/e03 has no single official figure pinned in the length table.
	stage := fetchFrances(t, folder("e03- SARRIA-PORTOMARÍN", placemark("e03t01", equatorTrack(22000))))["0004/e03"]
	if !errors.Is(stage.Err, xunta.ErrUnverifiedLength) || len(stage.Track) != 0 {
		t.Fatalf("stage without an official length = %d vertices, error = %v", len(stage.Track), stage.Err)
	}
}

func TestFetchKeepsTheGeometryErrorOfStagesWhateverTheirLengthEntry(t *testing.T) {
	discontinuous := placemark("e05t01", "0,0 0.01,0") + placemark("e05t02", "0.011,0 0.13,0")
	got := fetchFrances(t, folder("e05- PALAS DE REI-MELIDE", discontinuous)+folder("e03- SARRIA-PORTOMARÍN", ""))
	for key, want := range map[string]error{"0004/e05": xunta.ErrDiscontinuousTrack, "0004/e03": xunta.ErrInvalidTrack} {
		stage := got[key]
		if !errors.Is(stage.Err, want) || errors.Is(stage.Err, xunta.ErrLengthOutOfRange) || errors.Is(stage.Err, xunta.ErrUnverifiedLength) {
			t.Fatalf("%s error = %v, want only %v", key, stage.Err, want)
		}
	}
}
