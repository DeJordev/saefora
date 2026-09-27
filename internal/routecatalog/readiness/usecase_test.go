package readiness_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

const sampleValidGPX = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Test</name>
    <trkseg>
      <trkpt lat="42.8800" lon="-8.5450"><ele>100.0</ele></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>150.0</ele></trkpt>
      <trkpt lat="42.8820" lon="-8.5470"><ele>200.0</ele></trkpt>
      <trkpt lat="42.8830" lon="-8.5480"><ele>250.0</ele></trkpt>
      <trkpt lat="42.8840" lon="-8.5490"><ele>300.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`

type fakeReader struct {
	snapshot readiness.RevisionSnapshot
	err      error
}

func (f *fakeReader) GetRevisionSnapshot(_ context.Context, _ uuid.UUID, _ int) (readiness.RevisionSnapshot, error) {
	if f.err != nil {
		return readiness.RevisionSnapshot{}, f.err
	}
	return f.snapshot, nil
}

type fakeEvaluator struct {
	result geography.Result
	err    error
}

func (f *fakeEvaluator) Evaluate(_ context.Context, _ gpx.Track, _ []int, _ *geography.ManualFinding) (geography.Result, error) {
	if f.err != nil {
		return geography.Result{}, f.err
	}
	return f.result, nil
}

type indexCheckingEvaluator struct{}

func (indexCheckingEvaluator) Evaluate(_ context.Context, track gpx.Track, indices []int, _ *geography.ManualFinding) (geography.Result, error) {
	last := -1
	for _, index := range indices {
		if index < 0 || index >= len(track.Points) || index <= last {
			return geography.Result{}, errors.New("invalid selected point index")
		}
		last = index
	}
	return geography.Result{Status: geography.Eligible, Reason: geography.ReasonInsideGalicia}, nil
}

func validSnapshotWithGPX() readiness.RevisionSnapshot {
	snap := validSnapshot()
	snap.RawGPX = []byte(sampleValidGPX)
	return snap
}

func TestValidateReadiness_InputValidation(t *testing.T) {
	ctx := context.Background()
	uc := readiness.NewUseCase(&fakeReader{}, &fakeEvaluator{})
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		input readiness.Input
	}{
		{
			name:  "nil route ID",
			input: readiness.Input{RouteID: uuid.Nil, RevisionNumber: 1, EvaluatedAt: evalTime},
		},
		{
			name:  "zero revision number",
			input: readiness.Input{RouteID: uuid.New(), RevisionNumber: 0, EvaluatedAt: evalTime},
		},
		{
			name:  "negative revision number",
			input: readiness.Input{RouteID: uuid.New(), RevisionNumber: -1, EvaluatedAt: evalTime},
		},
		{
			name:  "revision number exceeds stored integer range",
			input: readiness.Input{RouteID: uuid.New(), RevisionNumber: 1<<32 + 1, EvaluatedAt: evalTime},
		},
		{
			name:  "zero evaluation time",
			input: readiness.Input{RouteID: uuid.New(), RevisionNumber: 1, EvaluatedAt: time.Time{}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := uc.ValidateReadiness(ctx, tc.input)
			if !errors.Is(err, readiness.ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got: %v", err)
			}
		})
	}
}

func TestValidateReadiness_NotFound(t *testing.T) {
	ctx := context.Background()
	reader := &fakeReader{err: readiness.ErrNotFound}
	uc := readiness.NewUseCase(reader, &fakeEvaluator{})

	_, err := uc.ValidateReadiness(ctx, readiness.Input{
		RouteID:        uuid.New(),
		RevisionNumber: 1,
		EvaluatedAt:    time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
	})
	if !errors.Is(err, readiness.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got: %v", err)
	}
}

func TestValidateReadiness_OperationalErrorsDoNotExposePrivateDetails(t *testing.T) {
	privateDetail := "private-evidence-reference-123"
	cause := errors.New(privateDetail)
	snap := validSnapshotWithGPX()
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		reader    *fakeReader
		evaluator *fakeEvaluator
		want      error
	}{
		{name: "snapshot read", reader: &fakeReader{err: cause}, evaluator: &fakeEvaluator{}, want: readiness.ErrSnapshotUnavailable},
		{name: "corrupt stored geometry", reader: &fakeReader{err: fmt.Errorf("%w: %w", readiness.ErrCorruptData, cause)}, evaluator: &fakeEvaluator{}, want: readiness.ErrCorruptData},
		{name: "geographic assessment", reader: &fakeReader{snapshot: snap}, evaluator: &fakeEvaluator{err: cause}, want: readiness.ErrGeographyUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := readiness.NewUseCase(tc.reader, tc.evaluator)
			report, err := uc.ValidateReadiness(context.Background(), readiness.Input{
				RouteID: snap.RouteID, RevisionNumber: snap.RevisionNumber, EvaluatedAt: evalTime,
			})
			if err == nil || report.Ready || strings.Contains(err.Error(), privateDetail) {
				t.Fatalf("expected safe failure and no ready report, got report=%+v err=%v", report, err)
			}
			if !errors.Is(err, cause) {
				t.Fatalf("expected internal cause to remain available, got %v", err)
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected error category %v, got %v", tc.want, err)
			}
		})
	}
}

func TestValidateReadiness_CorruptGPX(t *testing.T) {
	ctx := context.Background()
	snap := validSnapshot()
	snap.RawGPX = []byte("not valid gpx xml")
	uc := readiness.NewUseCase(&fakeReader{snapshot: snap}, &fakeEvaluator{})

	_, err := uc.ValidateReadiness(ctx, readiness.Input{
		RouteID:        snap.RouteID,
		RevisionNumber: snap.RevisionNumber,
		EvaluatedAt:    time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
	})
	if !errors.Is(err, readiness.ErrCorruptData) {
		t.Fatalf("expected ErrCorruptData, got: %v", err)
	}
}

func TestValidateReadiness_TrackAndGPXPointCountsMustAgree(t *testing.T) {
	snap := validSnapshotWithGPX()
	snap.Track = snap.Track[:3]
	uc := readiness.NewUseCase(&fakeReader{snapshot: snap}, &fakeEvaluator{})

	_, err := uc.ValidateReadiness(context.Background(), readiness.Input{
		RouteID: snap.RouteID, RevisionNumber: snap.RevisionNumber,
		EvaluatedAt: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
	})
	if !errors.Is(err, readiness.ErrCorruptData) {
		t.Fatalf("expected ErrCorruptData for mismatched processed geometry, got: %v", err)
	}
}

func TestValidateReadiness_ProcessedTrackMustMatchOriginalGPX(t *testing.T) {
	snap := validSnapshotWithGPX()
	snap.Track[1].Longitude += 0.01
	uc := readiness.NewUseCase(&fakeReader{snapshot: snap}, &fakeEvaluator{})

	_, err := uc.ValidateReadiness(context.Background(), readiness.Input{
		RouteID: snap.RouteID, RevisionNumber: snap.RevisionNumber,
		EvaluatedAt: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
	})
	if !errors.Is(err, readiness.ErrCorruptData) {
		t.Fatalf("expected ErrCorruptData for mismatched processed geometry, got: %v", err)
	}
}

func TestValidateReadiness_GeographicStatuses(t *testing.T) {
	ctx := context.Background()
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	snap := validSnapshotWithGPX()

	tests := []struct {
		name        string
		geoResult   geography.Result
		wantReady   bool
		wantBlocker bool
		wantCode    string
	}{
		{
			name: "inside galicia eligible",
			geoResult: geography.Result{
				Status:          geography.Eligible,
				Reason:          geography.ReasonInsideGalicia,
				BoundaryEdition: "2026-07-28",
			},
			wantReady:   true,
			wantBlocker: false,
		},
		{
			name: "manual finding affirms galicia eligible",
			geoResult: geography.Result{
				Status:          geography.Eligible,
				Reason:          geography.ReasonManualFinding,
				BoundaryEdition: "2026-07-28",
			},
			wantReady:   true,
			wantBlocker: false,
		},
		{
			name: "outside galicia ineligible",
			geoResult: geography.Result{
				Status:          geography.Ineligible,
				Reason:          geography.ReasonOutsideGalicia,
				BoundaryEdition: "2026-07-28",
				Affected:        "segment:2",
			},
			wantReady:   false,
			wantBlocker: true,
			wantCode:    string(geography.ReasonOutsideGalicia),
		},
		{
			name: "manual finding rejects ineligible",
			geoResult: geography.Result{
				Status:          geography.Ineligible,
				Reason:          geography.ReasonManualFindingNo,
				BoundaryEdition: "2026-07-28",
			},
			wantReady:   false,
			wantBlocker: true,
			wantCode:    string(geography.ReasonManualFindingNo),
		},
		{
			name: "boundary uncertain needs review",
			geoResult: geography.Result{
				Status:          geography.NeedsReview,
				Reason:          geography.ReasonBoundaryUncertain,
				BoundaryEdition: "2026-07-28",
				Affected:        "segment:1",
			},
			wantReady:   false,
			wantBlocker: true,
			wantCode:    string(geography.ReasonBoundaryUncertain),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := readiness.NewUseCase(&fakeReader{snapshot: snap}, &fakeEvaluator{result: tc.geoResult})
			report, err := uc.ValidateReadiness(ctx, readiness.Input{
				RouteID:        snap.RouteID,
				RevisionNumber: snap.RevisionNumber,
				EvaluatedAt:    evalTime,
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if report.Ready != tc.wantReady {
				t.Fatalf("expected Ready=%v, got %v (blockers: %+v)", tc.wantReady, report.Ready, report.Blockers)
			}
			if report.BoundaryEdition != tc.geoResult.BoundaryEdition {
				t.Fatalf("expected BoundaryEdition=%s, got %s", tc.geoResult.BoundaryEdition, report.BoundaryEdition)
			}
			if report.GeographicStatus != tc.geoResult.Status {
				t.Fatalf("expected GeographicStatus=%s, got %s", tc.geoResult.Status, report.GeographicStatus)
			}
			hasGeo := false
			for _, b := range report.Blockers {
				if b.Field == "geography" {
					hasGeo = true
					if b.Code != tc.wantCode {
						t.Fatalf("expected code %s, got %s", tc.wantCode, b.Code)
					}
				}
			}
			if hasGeo != tc.wantBlocker {
				t.Fatalf("expected wantBlocker=%v, got %v", tc.wantBlocker, hasGeo)
			}
		})
	}
}

func TestValidateReadiness_MultipleBlockersCombined(t *testing.T) {
	ctx := context.Background()
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	snap := validSnapshotWithGPX()
	snap.NameGL = nil                     // blocker 1
	snap.IntendedDurationMinutes = ptr(0) // blocker 2

	geoResult := geography.Result{
		Status:          geography.Ineligible,
		Reason:          geography.ReasonOutsideGalicia,
		BoundaryEdition: "2026-07-28",
	}

	uc := readiness.NewUseCase(&fakeReader{snapshot: snap}, &fakeEvaluator{result: geoResult})
	report, err := uc.ValidateReadiness(ctx, readiness.Input{
		RouteID:        snap.RouteID,
		RevisionNumber: snap.RevisionNumber,
		EvaluatedAt:    evalTime,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report.Ready {
		t.Fatalf("expected Ready=false, got true")
	}
	if len(report.Blockers) != 3 {
		t.Fatalf("expected 3 blockers, got %d: %+v", len(report.Blockers), report.Blockers)
	}
}

func TestValidateReadiness_InvalidPointIndicesStillReportEditorialBlockers(t *testing.T) {
	snap := validSnapshotWithGPX()
	snap.NameGL = nil
	snap.Points[2].GPXIndex = 99
	uc := readiness.NewUseCase(&fakeReader{snapshot: snap}, indexCheckingEvaluator{})

	report, err := uc.ValidateReadiness(context.Background(), readiness.Input{
		RouteID: snap.RouteID, RevisionNumber: snap.RevisionNumber,
		EvaluatedAt: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("expected actionable report, got error: %v", err)
	}
	if report.Ready || !hasFieldBlocker(report.Blockers, "points_order") || !hasFieldBlocker(report.Blockers, "name_gl") {
		t.Fatalf("expected point and name blockers in non-ready report, got: %+v", report)
	}
	if report.GeographicStatus == geography.Eligible {
		t.Fatalf("unassessed selected points must not be reported as geographically eligible")
	}
}

func TestValidateReadiness_PrivacyPreservedInReport(t *testing.T) {
	ctx := context.Background()
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	snap := validSnapshotWithGPX()
	secretRef := "confidential-notarial-act-2026"
	snap.PermissionEvidenceReference = ptr(secretRef)
	snap.Author = nil // trigger blocker

	geoResult := geography.Result{
		Status:          geography.NeedsReview,
		Reason:          geography.ReasonBoundaryUncertain,
		BoundaryEdition: "2026-07-28",
		Affected:        "segment:3",
	}

	uc := readiness.NewUseCase(&fakeReader{snapshot: snap}, &fakeEvaluator{result: geoResult})
	report, err := uc.ValidateReadiness(ctx, readiness.Input{
		RouteID:        snap.RouteID,
		RevisionNumber: snap.RevisionNumber,
		EvaluatedAt:    evalTime,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, b := range report.Blockers {
		if strings.Contains(b.Message, secretRef) || strings.Contains(b.Message, "<gpx") {
			t.Fatalf("secret leaked in blocker: %+v", b)
		}
	}
}
