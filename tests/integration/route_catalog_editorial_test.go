//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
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

func TestRouteCatalogEditorial_PartialEditsAndIsolation(t *testing.T) {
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

	initial, err := uc.Get(ctx, imported.RouteID, 1)
	if err != nil {
		t.Fatalf("get initial draft: %v", err)
	}
	if initial.NameGL != nil || len(initial.Points) != 0 {
		t.Fatalf("expected initial draft to have nil name and 0 points")
	}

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

	assertPartialEditResults(t, edited, imported, initial)
	assertRouteHasNoPublicRevision(t, ctx, pool, imported.RouteID)

	storedGPX, err := store.GetRawGPX(ctx, imported.RevisionID)
	if err != nil || string(storedGPX) != string(rawGPX) {
		t.Errorf("raw gpx changed or could not be read: %v", err)
	}
}

func assertPartialEditResults(t *testing.T, edited drafts.Draft, imported drafts.ImportResult, initial drafts.Draft) {
	t.Helper()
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
}

func TestRouteCatalogEditorial_FullRoundTripAndPrivacy(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points),
		Source: "Concello de Santiago",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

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

	assertFullEditFields(t, fullEdited)

	var dbEvidence *string
	err = pool.QueryRow(ctx, `SELECT permission_evidence_reference FROM route_revisions WHERE id = $1`, imported.RevisionID).Scan(&dbEvidence)
	if err != nil || dbEvidence == nil || *dbEvidence != evidenceRef {
		t.Fatalf("expected evidence reference in DB to be %q, got %v", evidenceRef, dbEvidence)
	}
}

func assertFullEditFields(t *testing.T, fullEdited drafts.Draft) {
	t.Helper()
	if *fullEdited.NameES != "Ruta del Monte" || *fullEdited.SpanishReviewStatus != "pending" {
		t.Errorf("spanish fields mismatch: name=%v, status=%v", fullEdited.NameES, fullEdited.SpanishReviewStatus)
	}
	if *fullEdited.Author != "Antón" || *fullEdited.RightsBasis != "express_permission" {
		t.Errorf("rights mismatch: %+v", fullEdited)
	}
	if *fullEdited.EditorialAscentMeters != 185.5 || *fullEdited.EditorialAscentSource != "Medición con barómetro calibrado" {
		t.Errorf("editorial ascent mismatch: %+v", fullEdited)
	}
}

func TestRouteCatalogEditorial_SpanishReviewLifecycle(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points),
		Source: "Club",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:            imported.RouteID,
		RevisionNumber:     1,
		NameES:             drafts.Set("Ruta Inicial"),
		ShortDescriptionES: drafts.Set("Descrición Inicial"),
	})
	if err != nil {
		t.Fatalf("set spanish: %v", err)
	}

	isReviewed := true
	revEdited, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:         imported.RouteID,
		RevisionNumber:  1,
		SpanishReviewed: &isReviewed,
	})
	if err != nil || *revEdited.SpanishReviewStatus != "reviewed" {
		t.Fatalf("expected spanish status reviewed, got %v (err %v)", revEdited.SpanishReviewStatus, err)
	}

	resetEdited, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:            imported.RouteID,
		RevisionNumber:     1,
		ShortDescriptionES: drafts.Set("Novo texto en castelán"),
	})
	if err != nil || *resetEdited.SpanishReviewStatus != "pending" {
		t.Fatalf("expected spanish status reset to pending, got %v (err %v)", resetEdited.SpanishReviewStatus, err)
	}
}

func TestRouteCatalogEditorial_ClearVsKeep(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points),
		Source: "Club",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:                 imported.RouteID,
		RevisionNumber:          1,
		Author:                  drafts.Set("Xan"),
		IntendedDurationMinutes: drafts.Set(90),
	})
	if err != nil {
		t.Fatalf("set fields: %v", err)
	}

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

func TestRouteCatalogEditorial_PointsSelectionAndReplacement(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points),
		Source: "Club de Montaña",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	pts := []drafts.PointSelection{
		{GPXIndex: 0},
		{
			GPXIndex: 2,
			EditorialAltitude: &drafts.EditorialAltitude{
				AltitudeMeters: 215.0,
				Source:         "Cota vértice IGN 1234",
			},
		},
		{GPXIndex: 4},
	}

	draft3, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported.RouteID,
		RevisionNumber: 1,
		Points:         &pts,
	})
	if err != nil {
		t.Fatalf("edit 3 points: %v", err)
	}

	assertThreePointsProperties(t, draft3)

	ptsClear := []drafts.PointSelection{
		{GPXIndex: 0},
		{GPXIndex: 2, EditorialAltitude: nil},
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
}

func assertThreePointsProperties(t *testing.T, draft drafts.Draft) {
	t.Helper()
	if len(draft.Points) != 3 {
		t.Fatalf("got %d points, want 3", len(draft.Points))
	}
	if draft.Points[0].AltitudeProvenance != drafts.ProvenanceGPX || *draft.Points[0].AltitudeMeters != 100.0 {
		t.Errorf("pt 0 altitude mismatch: %+v", draft.Points[0])
	}
	if draft.Points[1].AltitudeProvenance != drafts.ProvenanceEditorial || *draft.Points[1].AltitudeMeters != 215.0 {
		t.Errorf("pt 1 altitude mismatch: %+v", draft.Points[1])
	}
	if draft.Points[1].AltitudeSource == nil || *draft.Points[1].AltitudeSource != "Cota vértice IGN 1234" {
		t.Errorf("pt 1 altitude source mismatch: %+v", draft.Points[1])
	}
	if draft.Points[2].AltitudeProvenance != drafts.ProvenanceGPX || *draft.Points[2].AltitudeMeters != 300.0 {
		t.Errorf("pt 2 altitude mismatch: %+v", draft.Points[2])
	}
}

func TestRouteCatalogEditorial_PointsVariousCounts(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points),
		Source: "Club",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	pts5 := []drafts.PointSelection{
		{GPXIndex: 0}, {GPXIndex: 1}, {GPXIndex: 2}, {GPXIndex: 3}, {GPXIndex: 4},
	}

	for _, count := range []int{0, 1, 2, 5} {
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

func TestRouteCatalogEditorial_PointsMixedElevation(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorialMixedElevation),
		Source: "Costas",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	pts := []drafts.PointSelection{
		{GPXIndex: 0},
		{GPXIndex: 1},
		{GPXIndex: 2},
	}

	draft, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported.RouteID,
		RevisionNumber: 1,
		Points:         &pts,
	})
	if err != nil {
		t.Fatalf("edit points: %v", err)
	}

	expectations := []struct {
		idx      int
		wantAlt  *float64
		wantProv drafts.AltitudeProvenance
	}{
		{0, nil, drafts.ProvenanceNone},
		{1, ptr(0.0), drafts.ProvenanceGPX},
		{2, ptr(150.0), drafts.ProvenanceGPX},
	}

	for _, tc := range expectations {
		pt := draft.Points[tc.idx]
		if tc.wantAlt == nil {
			if pt.AltitudeMeters != nil || pt.AltitudeProvenance != tc.wantProv {
				t.Errorf("pt %d expected absent altitude, got %+v", tc.idx, pt)
			}
		} else {
			if pt.AltitudeMeters == nil || *pt.AltitudeMeters != *tc.wantAlt || pt.AltitudeProvenance != tc.wantProv {
				t.Errorf("pt %d expected %v altitude, got %+v", tc.idx, *tc.wantAlt, pt)
			}
		}
	}
}

func TestRouteCatalogEditorial_NegativeGPXElevation(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	rawGPX := strings.Replace(gpxEditorial5Points, "<ele>100.0</ele>", "<ele>-5.0</ele>", 1)
	imported, err := uc.Import(ctx, drafts.ImportInput{RawGPX: []byte(rawGPX), Source: "Coastal route"})
	if err != nil {
		t.Fatalf("import GPX with negative elevation: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	points := []drafts.PointSelection{{GPXIndex: 0}}
	edited, err := uc.Edit(ctx, drafts.EditInput{RouteID: imported.RouteID, RevisionNumber: 1, Points: &points})
	if err != nil {
		t.Fatalf("select point with negative GPX elevation: %v", err)
	}
	if len(edited.Points) != 1 || edited.Points[0].AltitudeMeters == nil || *edited.Points[0].AltitudeMeters != -5 || edited.Points[0].AltitudeProvenance != drafts.ProvenanceGPX {
		t.Errorf("GPX elevation changed: %+v", edited.Points)
	}
}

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

func TestRouteCatalogEditorial_IsolationAndRollback(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	imported, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxEditorial5Points),
		Source: "Ruta 1",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	otherUUID := uuid.New()
	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:        otherUUID,
		RevisionNumber: 1,
		NameGL:         drafts.Set("Invalido"),
	})
	if !errors.Is(err, drafts.ErrNotFound) {
		t.Errorf("expected ErrNotFound for wrong route UUID, got %v", err)
	}

	_, err = pool.Exec(ctx, `UPDATE routes SET current_public_revision_id = $1 WHERE id = $2`, imported.RevisionID, imported.RouteID)
	if err != nil {
		t.Fatalf("set public revision: %v", err)
	}

	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported.RouteID,
		RevisionNumber: 1,
		NameGL:         drafts.Set("Editando Publicada"),
	})
	if !errors.Is(err, drafts.ErrNotEditable) {
		t.Errorf("expected ErrNotEditable for published revision, got %v", err)
	}

	_, _ = pool.Exec(ctx, `UPDATE routes SET current_public_revision_id = NULL WHERE id = $1`, imported.RouteID)

	_, err = uc.Edit(ctx, drafts.EditInput{
		RouteID:        imported.RouteID,
		RevisionNumber: 1,
		NameGL:         drafts.Set("Nome Pre-Fallo"),
	})
	if err != nil {
		t.Fatalf("set baseline name: %v", err)
	}

	_, err = store.EditDraft(ctx, imported.RouteID, 1, func(stored drafts.StoredRevisionForUpdate) (drafts.UpdateEditorialParams, error) {
		return drafts.UpdateEditorialParams{
			RevisionID:    stored.RevisionID,
			Source:        "Ruta 1",
			NameGL:        ptr("Nome Que Debería Reverter"),
			ReplacePoints: true,
			Points: []drafts.StoredPoint{
				{
					Ordinal:  10,
					GPXIndex: 0,
				},
			},
		}, nil
	})
	if err == nil {
		t.Fatalf("expected constraint violation error, got nil")
	}

	afterRollback, err := uc.Get(ctx, imported.RouteID, 1)
	if err != nil {
		t.Fatalf("get after rollback: %v", err)
	}
	if *afterRollback.NameGL != "Nome Pre-Fallo" {
		t.Errorf("transaction rollback failed: got %q, want Nome Pre-Fallo", *afterRollback.NameGL)
	}
}
