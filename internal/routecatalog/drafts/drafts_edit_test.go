package drafts_test

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

func TestEdit_RoundTripEditorialFields(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.MustParse("b0000000-0000-0000-0000-000000000001")
	revID := int64(10)

	initialDraft := drafts.Draft{
		RouteID:        routeID,
		RevisionID:     revID,
		RevisionNumber: 1,
		Source:         "Initial Source",
		DistanceMeters: 5000,
	}

	initialStored := drafts.StoredRevisionForUpdate{
		EditorialState: routecatalog.StateDraft,
		RevisionID:     revID,
		RouteID:        routeID,
		RevisionNumber: 1,
		Source:         "Initial Source",
		RawGPX:         []byte(validGPXWithElevation),
		DistanceMeters: 5000,
	}

	store := &fakeStore{
		getDraft:       initialDraft,
		storedRevision: initialStored,
	}
	uc := drafts.NewUseCase(store)

	now := time.Date(2026, 9, 27, 10, 0, 0, 0, time.UTC)
	expiry := now.Add(365 * 24 * time.Hour)

	input := drafts.EditInput{
		RouteID:                     routeID,
		RevisionNumber:              1,
		Source:                      ptr("Updated Source"),
		NameGL:                      drafts.Set("Camiño do Faro"),
		ShortDescriptionGL:          drafts.Set("Ruta pola beira do mar"),
		NameES:                      drafts.Set("Camino del Faro"),
		ShortDescriptionES:          drafts.Set("Ruta junto al mar"),
		Author:                      drafts.Set("Xurxo"),
		RightsBasis:                 drafts.Set("license"),
		RightsDescription:           drafts.Set("CC-BY 4.0"),
		PublicAttribution:           drafts.Set("Foto e track: Xurxo (CC-BY 4.0)"),
		PermissionEvidenceReference: drafts.Set("archive/licenses/cc-by-4.0.pdf"),
		RightsReviewedAt:            drafts.Set(now),
		RightsReviewStatus:          drafts.Set("permitted"),
		AccessReviewedAt:            drafts.Set(now),
		AccessReviewStatus:          drafts.Set("permitted"),
		PermissionExpiresAt:         drafts.Set(expiry),
		IntendedDurationMinutes:     drafts.Set(180),
		EditorialAscentMeters:       drafts.Set(250.0),
		EditorialAscentSource:       drafts.Set("Guía oficial da Deputación"),
	}

	_, err := uc.Edit(ctx, input)
	if err != nil {
		t.Fatalf("unexpected edit error: %v", err)
	}

	if store.updateParams.Source != "Updated Source" {
		t.Errorf("got source %q, want %q", store.updateParams.Source, "Updated Source")
	}
	if *store.updateParams.NameGL != "Camiño do Faro" {
		t.Errorf("got name_gl %v, want %q", store.updateParams.NameGL, "Camiño do Faro")
	}
	if *store.updateParams.SpanishReviewStatus != "pending" {
		t.Errorf("got spanish review status %v, want pending", store.updateParams.SpanishReviewStatus)
	}
	if *store.updateParams.IntendedDurationMinutes != 180 {
		t.Errorf("got duration %v, want 180", store.updateParams.IntendedDurationMinutes)
	}
	if *store.updateParams.EditorialAscentMeters != 250.0 {
		t.Errorf("got ascent %v, want 250.0", store.updateParams.EditorialAscentMeters)
	}
	if *store.updateParams.EditorialAscentSource != "Guía oficial da Deputación" {
		t.Errorf("got ascent source %v, want Guía oficial da Deputación", store.updateParams.EditorialAscentSource)
	}
}

func TestEdit_SpanishReviewStatusWorkflow(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.New()

	stored := drafts.StoredRevisionForUpdate{
		EditorialState:      routecatalog.StateDraft,
		RevisionID:          1,
		RouteID:             routeID,
		RevisionNumber:      1,
		Source:              "Source",
		RawGPX:              []byte(validGPXWithElevation),
		NameES:              ptr("Camino Viejo"),
		ShortDescriptionES:  ptr("Desc"),
		SpanishReviewStatus: ptr("reviewed"),
	}

	store := &fakeStore{storedRevision: stored}
	uc := drafts.NewUseCase(store)

	// 1. Text edit on Spanish field forces status back to pending even if previously reviewed.
	_, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:        routeID,
		RevisionNumber: 1,
		NameES:         drafts.Set("Camino Nuevo"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.updateParams.SpanishReviewStatus == nil || *store.updateParams.SpanishReviewStatus != "pending" {
		t.Errorf("expected pending after name_es change, got %v", store.updateParams.SpanishReviewStatus)
	}

	// 2. Marking Spanish reviewed without text changes updates status to reviewed.
	stored.SpanishReviewStatus = ptr("pending")
	stored.NameES = ptr("Camino Nuevo")
	store.storedRevision = stored

	reviewed := true
	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:         routeID,
		RevisionNumber:  1,
		SpanishReviewed: &reviewed,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.updateParams.SpanishReviewStatus == nil || *store.updateParams.SpanishReviewStatus != "reviewed" {
		t.Errorf("expected reviewed, got %v", store.updateParams.SpanishReviewStatus)
	}
}

func TestEdit_OmittedVsClearedOptionalFields(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.New()

	stored := drafts.StoredRevisionForUpdate{
		EditorialState:          routecatalog.StateDraft,
		RevisionID:              1,
		RouteID:                 routeID,
		RevisionNumber:          1,
		Source:                  "Source",
		RawGPX:                  []byte(validGPXWithElevation),
		Author:                  ptr("Author 1"),
		IntendedDurationMinutes: ptr(120),
	}

	store := &fakeStore{storedRevision: stored}
	uc := drafts.NewUseCase(store)

	// Omitted fields (Keep) leave stored values intact; Clear sets to nil.
	_, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:                 routeID,
		RevisionNumber:          1,
		Author:                  drafts.Keep[string](), // omitted: keep
		IntendedDurationMinutes: drafts.Clear[int](),   // cleared: nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if store.updateParams.Author == nil || *store.updateParams.Author != "Author 1" {
		t.Errorf("expected author to remain Author 1, got %v", store.updateParams.Author)
	}
	if store.updateParams.IntendedDurationMinutes != nil {
		t.Errorf("expected duration to be cleared to nil, got %v", store.updateParams.IntendedDurationMinutes)
	}
}

func TestEdit_PointsValidation(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.New()

	stored := drafts.StoredRevisionForUpdate{
		EditorialState: routecatalog.StateDraft,
		RevisionID:     1,
		RouteID:        routeID,
		RevisionNumber: 1,
		Source:         "Source",
		RawGPX:         []byte(validGPXWithElevation), // 3 points: index 0, 1, 2
	}

	store := &fakeStore{storedRevision: stored}
	uc := drafts.NewUseCase(store)

	cases := []struct {
		name      string
		points    []drafts.PointSelection
		wantErrIs error
	}{
		{
			name: "more than 5 points",
			points: []drafts.PointSelection{
				{GPXIndex: 0}, {GPXIndex: 1}, {GPXIndex: 2},
				{GPXIndex: 3}, {GPXIndex: 4}, {GPXIndex: 5},
			},
			wantErrIs: drafts.ErrInvalidPointCount,
		},
		{
			name: "duplicate index",
			points: []drafts.PointSelection{
				{GPXIndex: 0}, {GPXIndex: 0},
			},
			wantErrIs: drafts.ErrInvalidPointOrder,
		},
		{
			name: "decreasing index",
			points: []drafts.PointSelection{
				{GPXIndex: 1}, {GPXIndex: 0},
			},
			wantErrIs: drafts.ErrInvalidPointOrder,
		},
		{
			name: "out of range index",
			points: []drafts.PointSelection{
				{GPXIndex: 0}, {GPXIndex: 3}, // track has only 3 points (0..2)
			},
			wantErrIs: drafts.ErrPointIndexOutOfRange,
		},
		{
			name: "negative editorial altitude",
			points: []drafts.PointSelection{
				{
					GPXIndex: 0,
					EditorialAltitude: &drafts.EditorialAltitude{
						AltitudeMeters: -10,
						Source:         "GPS",
					},
				},
			},
			wantErrIs: drafts.ErrInvalidAltitude,
		},
		{
			name: "non-finite editorial altitude",
			points: []drafts.PointSelection{
				{
					GPXIndex: 0,
					EditorialAltitude: &drafts.EditorialAltitude{
						AltitudeMeters: math.NaN(),
						Source:         "GPS",
					},
				},
			},
			wantErrIs: drafts.ErrInvalidAltitude,
		},
		{
			name: "empty source for editorial altitude",
			points: []drafts.PointSelection{
				{
					GPXIndex: 0,
					EditorialAltitude: &drafts.EditorialAltitude{
						AltitudeMeters: 100,
						Source:         "   ",
					},
				},
			},
			wantErrIs: drafts.ErrInvalidAltitude,
		},
		{
			name:   "valid 0 points",
			points: []drafts.PointSelection{},
		},
		{
			name: "valid 3 points with default GPX elevation and replacement",
			points: []drafts.PointSelection{
				{GPXIndex: 0}, // default GPX elevation
				{
					GPXIndex: 1,
					EditorialAltitude: &drafts.EditorialAltitude{
						AltitudeMeters: 300.0,
						Source:         "IGN Topographic Map 1:25000",
					},
				},
				{GPXIndex: 2},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := uc.Edit(ctx, drafts.EditInput{
				RouteID:        routeID,
				RevisionNumber: 1,
				Points:         &tc.points,
			})
			if tc.wantErrIs != nil {
				if !errors.Is(err, tc.wantErrIs) {
					t.Fatalf("expected error %v, got %v", tc.wantErrIs, err)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		})
	}
}

func TestEdit_DurationAndAscentValidation(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.New()

	stored := drafts.StoredRevisionForUpdate{
		EditorialState: routecatalog.StateDraft,
		RevisionID:     1,
		RouteID:        routeID,
		RevisionNumber: 1,
		Source:         "Source",
		RawGPX:         []byte(validGPXWithElevation),
	}

	store := &fakeStore{storedRevision: stored}
	uc := drafts.NewUseCase(store)

	// Non-positive duration is rejected.
	for _, dur := range []int{0, -1, -60} {
		_, err := uc.Edit(ctx, drafts.EditInput{
			RouteID:                 routeID,
			RevisionNumber:          1,
			IntendedDurationMinutes: drafts.Set(dur),
		})
		if !errors.Is(err, drafts.ErrInvalidDuration) {
			t.Errorf("duration %d: expected ErrInvalidDuration, got %v", dur, err)
		}
	}

	// Negative ascent is rejected.
	_, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:               routeID,
		RevisionNumber:        1,
		EditorialAscentMeters: drafts.Set(-5.0),
		EditorialAscentSource: drafts.Set("Map"),
	})
	if !errors.Is(err, drafts.ErrInvalidAscent) {
		t.Errorf("negative ascent: expected ErrInvalidAscent, got %v", err)
	}

	// Ascent without source is rejected.
	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:               routeID,
		RevisionNumber:        1,
		EditorialAscentMeters: drafts.Set(100.0),
		EditorialAscentSource: drafts.Set("   "),
	})
	if !errors.Is(err, drafts.ErrInvalidAscent) {
		t.Errorf("ascent without source: expected ErrInvalidAscent, got %v", err)
	}

	// Status validation: invalid rights status
	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:            routeID,
		RevisionNumber:     1,
		RightsReviewStatus: drafts.Set("approved"), // only pending, permitted, denied
	})
	if !errors.Is(err, drafts.ErrInvalidStatus) {
		t.Errorf("invalid status: expected ErrInvalidStatus, got %v", err)
	}
}

func TestEdit_RejectsDurationOutsideStoredIntegerRange(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("out-of-range int values require a 64-bit platform")
	}
	routeID := uuid.New()
	store := &fakeStore{storedRevision: drafts.StoredRevisionForUpdate{
		EditorialState: routecatalog.StateDraft,
		RevisionID:     1, RouteID: routeID, RevisionNumber: 1, Source: "Source",
	}}
	for _, minutes := range []int64{int64(math.MaxInt32) + 1, int64(math.MaxUint32) + 60} {
		_, err := drafts.NewUseCase(store).Edit(context.Background(), drafts.EditInput{
			RouteID: routeID, RevisionNumber: 1, IntendedDurationMinutes: drafts.Set(int(minutes)),
		})
		if !errors.Is(err, drafts.ErrInvalidDuration) {
			t.Errorf("duration %d should be rejected, got %v", minutes, err)
		}
	}
}

func TestEdit_RejectsPublicRevision(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.New()

	pubID := int64(1)
	stored := drafts.StoredRevisionForUpdate{
		EditorialState:          routecatalog.StateDraft,
		RevisionID:              pubID,
		RouteID:                 routeID,
		RevisionNumber:          1,
		Source:                  "Source",
		RawGPX:                  []byte(validGPXWithElevation),
		CurrentPublicRevisionID: &pubID,
	}

	store := &fakeStore{storedRevision: stored}
	uc := drafts.NewUseCase(store)

	_, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:        routeID,
		RevisionNumber: 1,
		Source:         ptr("New Source"),
	})
	if !errors.Is(err, drafts.ErrNotEditable) {
		t.Fatalf("expected ErrNotEditable, got %v", err)
	}
}

func TestEdit_PreservesFieldChangedByAnotherEditor(t *testing.T) {
	routeID := uuid.New()
	oldName := "Old name"
	newName := "New name"
	store := &fakeStore{storedRevision: drafts.StoredRevisionForUpdate{
		EditorialState: routecatalog.StateDraft,
		RevisionID:     1, RouteID: routeID, RevisionNumber: 1,
		Source: "Source", NameGL: &oldName,
	}}
	store.afterGetForUpdate = func() { store.storedRevision.NameGL = &newName }

	_, err := drafts.NewUseCase(store).Edit(context.Background(), drafts.EditInput{
		RouteID: routeID, RevisionNumber: 1, Author: drafts.Set("Author"),
	})
	if err != nil {
		t.Fatalf("edit draft: %v", err)
	}
	if store.updateParams.NameGL == nil || *store.updateParams.NameGL != newName {
		t.Errorf("concurrent name change overwritten: got %v, want %q", store.updateParams.NameGL, newName)
	}
}

func TestEdit_RejectsRevisionPublishedBeforeEditLock(t *testing.T) {
	routeID := uuid.New()
	store := &fakeStore{storedRevision: drafts.StoredRevisionForUpdate{
		EditorialState: routecatalog.StateDraft,
		RevisionID:     1, RouteID: routeID, RevisionNumber: 1, Source: "Source",
	}}
	store.afterGetForUpdate = func() {
		published := int64(1)
		store.storedRevision.CurrentPublicRevisionID = &published
	}

	_, err := drafts.NewUseCase(store).Edit(context.Background(), drafts.EditInput{
		RouteID: routeID, RevisionNumber: 1, Source: ptr("Changed source"),
	})
	if !errors.Is(err, drafts.ErrNotEditable) {
		t.Fatalf("published revision should reject edit, got %v", err)
	}
}

func ptr[T any](v T) *T { return &v }
