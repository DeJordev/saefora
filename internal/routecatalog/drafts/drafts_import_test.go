package drafts_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

const (
	validGPXWithElevation = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Test Route</name>
    <trkseg>
      <trkpt lat="42.8805" lon="-8.5456"><ele>260.0</ele></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>275.0</ele></trkpt>
      <trkpt lat="42.8815" lon="-8.5465"><ele>270.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`

	validGPXWithoutElevation = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Flat Route</name>
    <trkseg>
      <trkpt lat="42.8805" lon="-8.5456"></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"></trkpt>
    </trkseg>
  </trk>
</gpx>`

	validLoopGPX = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Loop Route</name>
    <trkseg>
      <trkpt lat="42.8805" lon="-8.5456"><ele>100.0</ele></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>110.0</ele></trkpt>
      <trkpt lat="42.8815" lon="-8.5465"><ele>105.0</ele></trkpt>
      <trkpt lat="42.8805" lon="-8.5456"><ele>100.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`
)

func TestImport_PreservesMetrics(t *testing.T) {
	ctx := context.Background()
	expectedRouteID := uuid.MustParse("a0000000-0000-0000-0000-000000000001")
	expectedRevID := int64(42)

	store := &fakeStore{
		createResult: drafts.ImportResult{
			RouteID:        expectedRouteID,
			RevisionID:     expectedRevID,
			RevisionNumber: 1,
		},
	}
	uc := drafts.NewUseCase(store)

	res, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(validGPXWithElevation),
		Source: "Muntis de Galicia",
	})
	if err != nil {
		t.Fatalf("unexpected import error: %v", err)
	}
	assertImportResult(t, res, drafts.ImportResult{
		RouteID:        expectedRouteID,
		RevisionID:     expectedRevID,
		RevisionNumber: 1,
	})
	assertStoredDraft(t, store.createdParams, "Muntis de Galicia", validGPXWithElevation, 3, 15.0)
}

func assertImportResult(t *testing.T, got, want drafts.ImportResult) {
	t.Helper()
	if got != want {
		t.Errorf("result mismatch: got %+v, want %+v", got, want)
	}
}

func assertStoredDraft(t *testing.T, params drafts.CreateParams, wantSource, wantGPX string, wantCoords int, wantAscent float64) {
	t.Helper()
	if params.Source != wantSource {
		t.Errorf("got source %q, want %q", params.Source, wantSource)
	}
	if string(params.RawGPX) != wantGPX {
		t.Errorf("raw gpx bytes mismatch")
	}
	if len(params.Coordinates) != wantCoords {
		t.Errorf("got %d coordinates, want %d", len(params.Coordinates), wantCoords)
	}
	if params.DistanceMeters <= 0 {
		t.Errorf("got distance %f, want > 0", params.DistanceMeters)
	}
	if params.CalculatedAscentMeters == nil || *params.CalculatedAscentMeters != wantAscent {
		t.Errorf("got ascent %v, want %f", params.CalculatedAscentMeters, wantAscent)
	}
}

func TestImport_WithoutElevation(t *testing.T) {
	ctx := context.Background()
	expectedRouteID := uuid.MustParse("a0000000-0000-0000-0000-000000000001")

	store := &fakeStore{
		createResult: drafts.ImportResult{
			RouteID:        expectedRouteID,
			RevisionID:     43,
			RevisionNumber: 1,
		},
	}
	uc := drafts.NewUseCase(store)

	res, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(validGPXWithoutElevation),
		Source: "Federación Galega",
	})
	if err != nil {
		t.Fatalf("unexpected import error: %v", err)
	}
	if res.RevisionNumber != 1 {
		t.Errorf("got revision number %d, want 1", res.RevisionNumber)
	}
	if store.createdParams.CalculatedAscentMeters != nil {
		t.Errorf("expected nil ascent, got %v", *store.createdParams.CalculatedAscentMeters)
	}
}

func TestImport_PreservesLoopClosingPoint(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{
		createResult: drafts.ImportResult{
			RouteID:        uuid.New(),
			RevisionID:     44,
			RevisionNumber: 1,
		},
	}
	uc := drafts.NewUseCase(store)

	if _, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(validLoopGPX),
		Source: "Ruta Circular",
	}); err != nil {
		t.Fatalf("unexpected import error: %v", err)
	}
	coords := store.createdParams.Coordinates
	if len(coords) != 4 || coords[0] != coords[3] {
		t.Errorf("loop points mismatch: got %d points, start=%+v, end=%+v", len(coords), coords[0], coords[3])
	}
}

func TestImport_RejectsBlankSource(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{}
	uc := drafts.NewUseCase(store)

	for _, blank := range []string{"", "   ", "\t\n"} {
		_, err := uc.Import(ctx, drafts.ImportInput{
			RawGPX: []byte(validGPXWithElevation),
			Source: blank,
		})
		if !errors.Is(err, drafts.ErrBlankSource) {
			t.Errorf("for source %q expected ErrBlankSource, got %v", blank, err)
		}
	}
	if store.createdParams.Source != "" {
		t.Errorf("store should not have been called")
	}
}

func TestImport_RejectsInvalidGPX(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name       string
		gpx        []byte
		wantReason gpx.Reason
	}{
		{"malformed xml", []byte("<gpx><trk><unclosed></gpx>"), gpx.MalformedXML},
		{"empty track", []byte(`<?xml version="1.0"?><gpx version="1.1"><trk><trkseg></trkseg></trk></gpx>`), gpx.EmptyTrack},
		{"input too large", make([]byte, gpx.MaxInputBytes+1), gpx.InputTooLarge},
		{
			"disconnected segments",
			[]byte(`<?xml version="1.0"?><gpx version="1.1"><trk>
				<trkseg><trkpt lat="42.1" lon="-8.1"></trkpt></trkseg>
				<trkseg><trkpt lat="42.2" lon="-8.2"></trkpt></trkseg>
			</trk></gpx>`),
			gpx.DisconnectedSegments,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{}
			uc := drafts.NewUseCase(store)

			_, err := uc.Import(ctx, drafts.ImportInput{
				RawGPX: tc.gpx,
				Source: "Valid Source",
			})
			var valErr *gpx.ValidationError
			if !errors.As(err, &valErr) || valErr.Reason != tc.wantReason {
				t.Errorf("got %v, want reason %v", err, tc.wantReason)
			}
		})
	}
}

func TestImport_StorageFailure(t *testing.T) {
	ctx := context.Background()
	storeErr := errors.New("db connection failure")
	store := &fakeStore{createErr: storeErr}
	uc := drafts.NewUseCase(store)

	secretMarker := "SECRET_GPX_MARKER_DO_NOT_LEAK"
	customGPX := strings.Replace(validGPXWithElevation, "Test Route", secretMarker, 1)

	_, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(customGPX),
		Source: "Valid Source",
	})
	if !errors.Is(err, storeErr) {
		t.Errorf("expected wrapped storeErr, got %v", err)
	}
	if strings.Contains(err.Error(), secretMarker) {
		t.Errorf("error leaked gpx content: %v", err)
	}
}
