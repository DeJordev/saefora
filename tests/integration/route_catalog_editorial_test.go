//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

func ptr[T any](v T) *T { return &v }


const (
	gpxEditorial5Points = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Cinco Puntos</name>
    <trkseg>
      <trkpt lat="42.8800" lon="-8.5450"><ele>100.0</ele></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>150.0</ele></trkpt>
      <trkpt lat="42.8820" lon="-8.5470"><ele>200.0</ele></trkpt>
      <trkpt lat="42.8830" lon="-8.5480"><ele>250.0</ele></trkpt>
      <trkpt lat="42.8840" lon="-8.5490"><ele>300.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`

	gpxEditorialMixedElevation = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Elevacion Mixta</name>
    <trkseg>
      <trkpt lat="42.8800" lon="-8.5450"></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>0.0</ele></trkpt>
      <trkpt lat="42.8820" lon="-8.5470"><ele>150.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`
)

// Proof 1 & 2: Import RC-05 draft, apply partial and full edits, verify isolation and privacy.
func TestRouteCatalogEditorial_PartialAndFullEditsIsolation(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	rawGPX := []byte(gpxEditorial5Points)
	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: rawGPX,
		Source: "Concello de Santiago",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	// Initial draft has no editorial data.
	initial, err := uc.Get(ctx, imported.RouteID, 1)
	if err != nil {
		t.Fatalf("get initial draft: %v", err)
	}
	if initial.NameGL != nil || len(initial.Points) != 0 {
		t.Fatalf("expected initial draft to have nil name and 0 points")
	}

	// 1. Save partial edits.
	edited, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:                 imported.RouteID,
		RevisionNumber:          1,
		Source:                  ptr("Fonte Corrixida"),
		NameGL:                  drafts.Set("Ruta do Monte"),
		ShortDescriptionGL:      drafts.Set("Paseo polo monte"),
		IntendedDurationMinutes: drafts.Set(90),
	})
	if err != nil {
		t.Fatalf("edit partial draft: %v", err)
	}

	// Verify immutable fields remain unchanged.
	if edited.RouteID != imported.RouteID || edited.RevisionID != imported.RevisionID || edited.RevisionNumber != 1 {
		t.Errorf("route identities changed: %+v", edited)
	}
	if edited.Source != "Fonte Corrixida" {
		t.Errorf("got source %q, want Fonte Corrixida", edited.Source)
	}
	if *edited.NameGL != "Ruta do Monte" || *edited.IntendedDurationMinutes != 90 {
		t.Errorf("partial fields mismatch: %+v", edited)
	}
	if edited.DistanceMeters != initial.DistanceMeters {
		t.Errorf("distance changed: got %f, want %f", edited.DistanceMeters, initial.DistanceMeters)
	}

	// Verify current_public_revision_id is still null.
	assertRouteHasNoPublicRevision(t, ctx, pool, imported.RouteID)

	// Verify raw GPX is unchanged in storage.
	storedGPX, err := store.GetRawGPX(ctx, imported.RevisionID)
	if err != nil || string(storedGPX) != string(rawGPX) {
		t.Errorf("raw gpx changed or could not be read: %v", err)
	}

	// 2. Full editorial data round-trip including rights, dates, and Spanish fields.
	now := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	expiry := now.Add(180 * 24 * time.Hour)
	evidenceRef := "archive/evidence/perm_2026.pdf"

	fullEdited, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:                     imported.RouteID,
		RevisionNumber:              1,
		NameES:                      drafts.Set("Ruta del Monte"),
		ShortDescriptionES:          drafts.Set("Paseo por el monte"),
		Author:                      drafts.Set("Antón"),
		RightsBasis:                 drafts.Set("express_permission"),
		RightsDescription:           drafts.Set("Autorización expresa do Concello"),
		PublicAttribution:           drafts.Set("Antón / Concello de Santiago"),
		PermissionEvidenceReference: drafts.Set(evidenceRef),
		RightsReviewedAt:            drafts.Set(now),
		RightsReviewStatus:          drafts.Set("permitted"),
		AccessReviewedAt:            drafts.Set(now),
		AccessReviewStatus:          drafts.Set("permitted"),
		PermissionExpiresAt:         drafts.Set(expiry),
		EditorialAscentMeters:       drafts.Set(185.5),
		EditorialAscentSource:       drafts.Set("Medición con barómetro calibrado"),
	})
	if err != nil {
		t.Fatalf("full edit: %v", err)
	}

	if *fullEdited.NameES != "Ruta del Monte" || *fullEdited.SpanishReviewStatus != "pending" {
		t.Errorf("spanish fields mismatch: name=%v, status=%v", fullEdited.NameES, fullEdited.SpanishReviewStatus)
	}
	if *fullEdited.Author != "Antón" || *fullEdited.RightsBasis != "express_permission" {
		t.Errorf("rights mismatch: %+v", fullEdited)
	}
	if *fullEdited.EditorialAscentMeters != 185.5 || *fullEdited.EditorialAscentSource != "Medición con barómetro calibrado" {
		t.Errorf("editorial ascent mismatch: %+v", fullEdited)
	}

	// Verify private evidence reference was stored in DB but is NOT exposed on Draft struct.
	var dbEvidence *string
	err = pool.QueryRow(ctx, `SELECT permission_evidence_reference FROM route_revisions WHERE id = $1`, imported.RevisionID).Scan(&dbEvidence)
	if err != nil || dbEvidence == nil || *dbEvidence != evidenceRef {
		t.Fatalf("expected evidence reference in DB to be %q, got %v", evidenceRef, dbEvidence)
	}

	// 3. Mark Spanish reviewed, then edit Spanish text to prove status resets to pending.
	isReviewed := true
	revEdited, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:         imported.RouteID,
		RevisionNumber:  1,
		SpanishReviewed: &isReviewed,
	})
	if err != nil || *revEdited.SpanishReviewStatus != "reviewed" {
		t.Fatalf("expected spanish status reviewed, got %v (err %v)", revEdited.SpanishReviewStatus, err)
	}

	// Text edit resets it:
	resetEdited, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:            imported.RouteID,
		RevisionNumber:     1,
		ShortDescriptionES: drafts.Set("Novo texto en castelán"),
	})
	if err != nil || *resetEdited.SpanishReviewStatus != "pending" {
		t.Fatalf("expected spanish status reset to pending, got %v (err %v)", resetEdited.SpanishReviewStatus, err)
	}

	// 4. Test explicit clear vs omitted: Clear author, omit duration.
	cleared, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:                 imported.RouteID,
		RevisionNumber:          1,
		Author:                  drafts.Clear[string](),
		IntendedDurationMinutes: drafts.Keep[int](),
	})
	if err != nil {
		t.Fatalf("clear edit: %v", err)
	}
	if cleared.Author != nil {
		t.Errorf("expected author to be nil after clear, got %v", cleared.Author)
	}
	if cleared.IntendedDurationMinutes == nil || *cleared.IntendedDurationMinutes != 90 {
		t.Errorf("expected duration to remain 90, got %v", cleared.IntendedDurationMinutes)
	}
}

// Proof 3: Ordered evaluation points (0, 1, 2, 3, 5 points, GPX elevation, editorial replacement, clear).
func TestRouteCatalogEditorial_PointsSelectionAndAltitude(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points), // 5 points: ele 100, 150, 200, 250, 300
		Source: "Club de Montaña",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	// 1. Select 3 points with mix of default GPX elevation and editorial replacement.
	pts := []drafts.PointSelection{
		{GPXIndex: 0}, // ele 100.0 from GPX
		{
			GPXIndex: 2, // ele 200.0 from GPX replaced by 215.0 editorial
			EditorialAltitude: &drafts.EditorialAltitude{
				AltitudeMeters: 215.0,
				Source:         "Cota vértice IGN 1234",
			},
		},
		{GPXIndex: 4}, // ele 300.0 from GPX
	}

	draft3, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported.RouteID,
		RevisionNumber: 1,
		Points:         &pts,
	})
	if err != nil {
		t.Fatalf("edit 3 points: %v", err)
	}

	if len(draft3.Points) != 3 {
		t.Fatalf("got %d points, want 3", len(draft3.Points))
	}

	// Point 0: GPX elevation 100
	if draft3.Points[0].Ordinal != 0 || draft3.Points[0].GPXIndex != 0 {
		t.Errorf("pt 0 indices mismatch: %+v", draft3.Points[0])
	}
	if draft3.Points[0].AltitudeProvenance != drafts.ProvenanceGPX || *draft3.Points[0].AltitudeMeters != 100.0 {
		t.Errorf("pt 0 altitude mismatch: %+v", draft3.Points[0])
	}
	if draft3.Points[0].Coordinate.Latitude != 42.8800 {
		t.Errorf("pt 0 coord mismatch: %+v", draft3.Points[0].Coordinate)
	}

	// Point 1 (GPXIndex 2): Editorial altitude 215
	if draft3.Points[1].Ordinal != 1 || draft3.Points[1].GPXIndex != 2 {
		t.Errorf("pt 1 indices mismatch: %+v", draft3.Points[1])
	}
	if draft3.Points[1].AltitudeProvenance != drafts.ProvenanceEditorial || *draft3.Points[1].AltitudeMeters != 215.0 {
		t.Errorf("pt 1 altitude mismatch: %+v", draft3.Points[1])
	}
	if draft3.Points[1].AltitudeSource == nil || *draft3.Points[1].AltitudeSource != "Cota vértice IGN 1234" {
		t.Errorf("pt 1 altitude source mismatch: %+v", draft3.Points[1])
	}

	// Point 2 (GPXIndex 4): GPX elevation 300
	if draft3.Points[2].AltitudeProvenance != drafts.ProvenanceGPX || *draft3.Points[2].AltitudeMeters != 300.0 {
		t.Errorf("pt 2 altitude mismatch: %+v", draft3.Points[2])
	}

	// 2. Clear editorial replacement on point 1 (GPXIndex 2) -> restores GPX elevation 200.0.
	ptsClear := []drafts.PointSelection{
		{GPXIndex: 0},
		{GPXIndex: 2, EditorialAltitude: nil}, // cleared
		{GPXIndex: 4},
	}
	draftRestored, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported.RouteID,
		RevisionNumber: 1,
		Points:         &ptsClear,
	})
	if err != nil {
		t.Fatalf("edit cleared replacement: %v", err)
	}
	if draftRestored.Points[1].AltitudeProvenance != drafts.ProvenanceGPX || *draftRestored.Points[1].AltitudeMeters != 200.0 {
		t.Errorf("clearing replacement failed to restore GPX elevation 200: %+v", draftRestored.Points[1])
	}

	// 3. Round-trip 5 points.
	pts5 := []drafts.PointSelection{
		{GPXIndex: 0}, {GPXIndex: 1}, {GPXIndex: 2}, {GPXIndex: 3}, {GPXIndex: 4},
	}
	draft5, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported.RouteID,
		RevisionNumber: 1,
		Points:         &pts5,
	})
	if err != nil || len(draft5.Points) != 5 {
		t.Fatalf("expected 5 points, got %d (err %v)", len(draft5.Points), err)
	}

	// 4. Round-trip 0, 1, 2 points on a draft (allowed in draft state).
	for _, count := range []int{0, 1, 2} {
		subPts := pts5[:count]
		draftSub, err := uc.Edit(ctx, drafts.EditInput{
			RouteID:        imported.RouteID,
			RevisionNumber: 1,
			Points:         &subPts,
		})
		if err != nil || len(draftSub.Points) != count {
			t.Fatalf("expected %d points, got %d (err %v)", count, len(draftSub.Points), err)
		}
	}
}

// Proof 3 part b: GPX with missing elevation and zero elevation.
func TestRouteCatalogEditorial_PointsMixedElevation(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorialMixedElevation), // pt 0: no ele, pt 1: 0.0, pt 2: 150.0
		Source: "Costas",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	pts := []drafts.PointSelection{
		{GPXIndex: 0}, // no elevation in GPX
		{GPXIndex: 1}, // 0.0 elevation in GPX
		{GPXIndex: 2}, // 150.0 elevation in GPX
	}

	draft, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported.RouteID,
		RevisionNumber: 1,
		Points:         &pts,
	})
	if err != nil {
		t.Fatalf("edit points: %v", err)
	}

	// Point 0 has absent altitude (nil, ProvenanceNone).
	if draft.Points[0].AltitudeMeters != nil || draft.Points[0].AltitudeProvenance != drafts.ProvenanceNone {
		t.Errorf("pt 0 expected absent altitude, got %+v", draft.Points[0])
	}
	// Point 1 has 0.0 altitude (not absent, ProvenanceGPX).
	if draft.Points[1].AltitudeMeters == nil || *draft.Points[1].AltitudeMeters != 0.0 || draft.Points[1].AltitudeProvenance != drafts.ProvenanceGPX {
		t.Errorf("pt 1 expected 0.0 altitude, got %+v", draft.Points[1])
	}
	// Point 2 has 150.0 altitude (ProvenanceGPX).
	if draft.Points[2].AltitudeMeters == nil || *draft.Points[2].AltitudeMeters != 150.0 || draft.Points[2].AltitudeProvenance != drafts.ProvenanceGPX {
		t.Errorf("pt 2 expected 150.0 altitude, got %+v", draft.Points[2])
	}
}

// Proof 4: Rejections preserve stored state.
func TestRouteCatalogEditorial_RejectionsPreserveStoredState(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points),
		Source: "Original Source",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	// Set baseline valid state.
	baseline, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:                 imported.RouteID,
		RevisionNumber:          1,
		NameGL:                  drafts.Set("Nome Válido"),
		IntendedDurationMinutes: drafts.Set(120),
	})
	if err != nil {
		t.Fatalf("set baseline: %v", err)
	}

	invalidCases := []struct {
		name      string
		input     drafts.EditInput
		wantErrIs error
	}{
		{
			name: "sixth point",
			input: drafts.EditInput{
				RouteID:        imported.RouteID,
				RevisionNumber: 1,
				Points: &[]drafts.PointSelection{
					{GPXIndex: 0}, {GPXIndex: 1}, {GPXIndex: 2},
					{GPXIndex: 3}, {GPXIndex: 4}, {GPXIndex: 5},
				},
			},
			wantErrIs: drafts.ErrInvalidPointCount,
		},
		{
			name: "duplicate index",
			input: drafts.EditInput{
				RouteID:        imported.RouteID,
				RevisionNumber: 1,
				Points: &[]drafts.PointSelection{
					{GPXIndex: 0}, {GPXIndex: 0},
				},
			},
			wantErrIs: drafts.ErrInvalidPointOrder,
		},
		{
			name: "decreasing index",
			input: drafts.EditInput{
				RouteID:        imported.RouteID,
				RevisionNumber: 1,
				Points: &[]drafts.PointSelection{
					{GPXIndex: 2}, {GPXIndex: 1},
				},
			},
			wantErrIs: drafts.ErrInvalidPointOrder,
		},
		{
			name: "out of range index",
			input: drafts.EditInput{
				RouteID:        imported.RouteID,
				RevisionNumber: 1,
				Points: &[]drafts.PointSelection{
					{GPXIndex: 10},
				},
			},
			wantErrIs: drafts.ErrPointIndexOutOfRange,
		},
		{
			name: "non-positive duration",
			input: drafts.EditInput{
				RouteID:                 imported.RouteID,
				RevisionNumber:          1,
				IntendedDurationMinutes: drafts.Set(0),
			},
			wantErrIs: drafts.ErrInvalidDuration,
		},
		{
			name: "negative editorial ascent",
			input: drafts.EditInput{
				RouteID:               imported.RouteID,
				RevisionNumber:        1,
				EditorialAscentMeters: drafts.Set(-1.0),
				EditorialAscentSource: drafts.Set("Map"),
			},
			wantErrIs: drafts.ErrInvalidAscent,
		},
		{
			name: "invalid status",
			input: drafts.EditInput{
				RouteID:            imported.RouteID,
				RevisionNumber:     1,
				RightsReviewStatus: drafts.Set("unrecognized_status"),
			},
			wantErrIs: drafts.ErrInvalidStatus,
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := uc.Edit(ctx, tc.input)
			if !errors.Is(err, tc.wantErrIs) {
				t.Fatalf("expected error %v, got %v", tc.wantErrIs, err)
			}

			// Verify state was NOT changed.
			current, err := uc.Get(ctx, imported.RouteID, 1)
			if err != nil {
				t.Fatalf("get after rejection: %v", err)
			}
			if *current.NameGL != *baseline.NameGL || *current.IntendedDurationMinutes != *baseline.IntendedDurationMinutes {
				t.Errorf("state was corrupted after rejected edit: %+v", current)
			}
		})
	}
}

// Proof 5: Scoping, public revision non-editable, and transaction rollback.
func TestRouteCatalogEditorial_IsolationAndRollback(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported1, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points),
		Source: "Ruta 1",
	})
	if err != nil {
		t.Fatalf("import draft 1: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported1.RouteID) })

	// 1. Another route's UUID cannot access revision 1 of route 1.
	otherUUID := uuid.New()
	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:        otherUUID,
		RevisionNumber: 1,
		NameGL:         drafts.Set("Invalido"),
	})
	if !errors.Is(err, drafts.ErrNotFound) {
		t.Errorf("expected ErrNotFound for wrong route UUID, got %v", err)
	}

	// 2. A published revision cannot be edited.
	_, err = pool.Exec(ctx, `UPDATE routes SET current_public_revision_id = $1 WHERE id = $2`, imported1.RevisionID, imported1.RouteID)
	if err != nil {
		t.Fatalf("set public revision: %v", err)
	}

	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported1.RouteID,
		RevisionNumber: 1,
		NameGL:         drafts.Set("Editando Publicada"),
	})
	if !errors.Is(err, drafts.ErrNotEditable) {
		t.Errorf("expected ErrNotEditable for published revision, got %v", err)
	}

	// Restore draft state for subsequent rollback test.
	_, _ = pool.Exec(ctx, `UPDATE routes SET current_public_revision_id = NULL WHERE id = $1`, imported1.RouteID)

	// Set a baseline name.
	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported1.RouteID,
		RevisionNumber: 1,
		NameGL:         drafts.Set("Nome Pre-Fallo"),
	})
	if err != nil {
		t.Fatalf("set baseline name: %v", err)
	}

	// 3. Test transaction rollback: UpdateEditorial fails during point insertion.
	// We directly call UpdateEditorial with a point that violates the database check constraint
	// (e.g. ordinal >= 5) after setting a new NameGL.
	err = store.UpdateEditorial(ctx, drafts.UpdateEditorialParams{
		RevisionID:    imported1.RevisionID,
		Source:        "Ruta 1",
		NameGL:        ptr("Nome Que Debería Reverter"),
		ReplacePoints: true,
		Points: []drafts.StoredPoint{
			{
				Ordinal:  10, // violates ordinal < 5 check constraint!
				GPXIndex: 0,
			},
		},
	})
	if err == nil {
		t.Fatalf("expected constraint violation error, got nil")
	}

	// Verify rollback: NameGL is still "Nome Pre-Fallo".
	afterRollback, err := uc.Get(ctx, imported1.RouteID, 1)
	if err != nil {
		t.Fatalf("get after rollback: %v", err)
	}
	if *afterRollback.NameGL != "Nome Pre-Fallo" {
		t.Errorf("transaction rollback failed: got %q, want Nome Pre-Fallo", *afterRollback.NameGL)
	}
}
