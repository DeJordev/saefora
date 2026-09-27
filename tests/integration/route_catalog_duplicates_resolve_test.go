//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

func TestRouteCatalogDuplicates_ResolveExistingRoute(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := duplicates.NewUseCase(store, store)
	ctx := context.Background()

	wkt := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	targetID, targetRevID := insertDraftWithWKT(t, pool, wkt, "Target Route", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, targetID) })

	srcID, srcRevID := insertDraftWithWKT(t, pool, wkt, "Source Route", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, srcID) })

	// Add editorial data and a point to source draft.
	draftsUC := drafts.NewUseCase(store)
	pts := []drafts.PointSelection{{GPXIndex: 0}}
	_, err := draftsUC.Edit(ctx, drafts.EditInput{
		RouteID:        srcID,
		RevisionNumber: 1,
		NameGL:         drafts.Set("Nome Orixe"),
		Points:         &pts,
	})
	if err != nil {
		t.Fatalf("edit source draft: %v", err)
	}

	decidedAt := time.Date(2026, 9, 27, 12, 0, 0, 123456789, time.UTC)
	input := duplicates.ResolutionInput{
		SourceRouteID:        srcID,
		SourceRevisionNumber: 1,
		DecisionKind:         duplicates.DecisionKindExistingRoute,
		Actor:                "editor@example.com",
		DecidedAt:            decidedAt,
		CandidateRouteIDs:    []uuid.UUID{targetID},
		CandidateRevisionIDs: []int64{targetRevID},
		TargetRouteID:        &targetID,
	}

	res, err := uc.Resolve(ctx, input)
	if err != nil {
		t.Fatalf("resolve existing route: %v", err)
	}

	if *res.NewRouteID != targetID || *res.NewRevisionNumber != 2 {
		t.Fatalf("expected new revision 2 on target %v, got route %v rev %v", targetID, *res.NewRouteID, *res.NewRevisionNumber)
	}

	assertTargetRevision(t, pool, *res.NewRevisionID, srcRevID, res.DecisionID)
	assertSourceAndPublicRevisions(t, pool, targetID, srcID, srcRevID, *res.NewRevisionID)

	// Idempotent retry: identical repeat returns existing result.
	resRepeat, err := uc.Resolve(ctx, input)
	if err != nil {
		t.Fatalf("idempotent repeat failed: %v", err)
	}
	if resRepeat.DecisionID != res.DecisionID || *resRepeat.NewRevisionID != *res.NewRevisionID {
		t.Errorf("expected identical result on repeat, got %+v", resRepeat)
	}
	changedActor := input
	changedActor.Actor = "another-editor@example.com"
	_, err = uc.Resolve(ctx, changedActor)
	if !errors.Is(err, duplicates.ErrConflict) {
		t.Errorf("expected conflict when retry changes actor, got %v", err)
	}

	// Conflicting repeat returns ErrConflict.
	otherID := uuid.New()
	conflictInput := input
	conflictInput.TargetRouteID = &otherID
	conflictInput.CandidateRouteIDs = []uuid.UUID{otherID}
	_, err = uc.Resolve(ctx, conflictInput)
	if !errors.Is(err, duplicates.ErrConflict) {
		t.Errorf("expected ErrConflict on conflicting repeat, got %v", err)
	}
	_ = targetRevID
}

func assertTargetRevision(t *testing.T, pool *pgxpool.Pool, newRevID, srcRevID, decisionID int64) {
	t.Helper()
	var (
		derivedFromID   pgtype.Int8
		dupResolutionID pgtype.Int8
		targetNameGL    pgtype.Text
	)
	err := pool.QueryRow(context.Background(), `
		SELECT derived_from_revision_id, duplicate_resolution_id, name_gl
		FROM route_revisions WHERE id = $1;
	`, newRevID).Scan(&derivedFromID, &dupResolutionID, &targetNameGL)
	if err != nil {
		t.Fatalf("query target revision: %v", err)
	}
	if !derivedFromID.Valid || derivedFromID.Int64 != srcRevID {
		t.Errorf("expected derived_from_revision_id to be %d, got %v", srcRevID, derivedFromID)
	}
	if !dupResolutionID.Valid || dupResolutionID.Int64 != decisionID {
		t.Errorf("expected duplicate_resolution_id to be %d, got %v", decisionID, dupResolutionID)
	}
	if !targetNameGL.Valid || targetNameGL.String != "Nome Orixe" {
		t.Errorf("expected name_gl to be copied, got %v", targetNameGL)
	}
}

func assertSourceAndPublicRevisions(
	t *testing.T,
	pool *pgxpool.Pool,
	targetID, srcID uuid.UUID,
	srcRevID, newRevID int64,
) {
	t.Helper()
	ctx := context.Background()
	var (
		resolvedIntoID pgtype.Int8
		targetPubRevID pgtype.Int8
		sourcePubRevID pgtype.Int8
	)
	err := pool.QueryRow(ctx, `
		SELECT resolved_into_revision_id FROM route_revisions WHERE id = $1;
	`, srcRevID).Scan(&resolvedIntoID)
	if err != nil {
		t.Fatalf("query source revision: %v", err)
	}
	if !resolvedIntoID.Valid || resolvedIntoID.Int64 != newRevID {
		t.Errorf("expected resolved_into_revision_id to be %d, got %v", newRevID, resolvedIntoID)
	}

	_ = pool.QueryRow(ctx, `SELECT current_public_revision_id FROM routes WHERE id = $1`, targetID).Scan(&targetPubRevID)
	_ = pool.QueryRow(ctx, `SELECT current_public_revision_id FROM routes WHERE id = $1`, srcID).Scan(&sourcePubRevID)
	if targetPubRevID.Valid || sourcePubRevID.Valid {
		t.Errorf("expected public revisions to remain NULL, got target=%v, src=%v", targetPubRevID, sourcePubRevID)
	}
}

func TestRouteCatalogDuplicates_ResolveDistinctIdentity(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := duplicates.NewUseCase(store, store)
	ctx := context.Background()

	wkt := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	candID, candRevID := insertDraftWithWKT(t, pool, wkt, "Candidate Route", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, candID) })

	srcID, srcRevID := insertDraftWithWKT(t, pool, wkt, "Source Route", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, srcID) })

	decidedAt := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	reason := "Trazado complementario homologado por federación"
	input := duplicates.ResolutionInput{
		SourceRouteID:        srcID,
		SourceRevisionNumber: 1,
		DecisionKind:         duplicates.DecisionKindDistinctIdentity,
		Actor:                "editor@example.com",
		DecidedAt:            decidedAt,
		CandidateRouteIDs:    []uuid.UUID{candID},
		CandidateRevisionIDs: []int64{candRevID},
		Reason:               &reason,
	}

	res, err := uc.Resolve(ctx, input)
	if err != nil {
		t.Fatalf("resolve distinct identity: %v", err)
	}

	if res.DecisionKind != duplicates.DecisionKindDistinctIdentity || res.NewRouteID != nil {
		t.Errorf("expected distinct identity without new route id, got %+v", res)
	}

	assertDistinctIdentitySourceRev(t, pool, srcRevID, res.DecisionID)
	assertDistinctIdentityResolutionRecord(t, pool, res.DecisionID, reason)

	// Idempotent repeat: identical repeat succeeds.
	resRepeat, err := uc.Resolve(ctx, input)
	if err != nil {
		t.Fatalf("idempotent repeat failed: %v", err)
	}
	if resRepeat.DecisionID != res.DecisionID {
		t.Errorf("expected same decision id on repeat, got %d", resRepeat.DecisionID)
	}
	changedTime := input
	changedTime.DecidedAt = decidedAt.Add(time.Minute)
	_, err = uc.Resolve(ctx, changedTime)
	if !errors.Is(err, duplicates.ErrConflict) {
		t.Errorf("expected conflict when retry changes decision time, got %v", err)
	}

	// Conflicting repeat with different reason fails with ErrConflict.
	diffReason := "Outro motivo diferente"
	diffInput := input
	diffInput.Reason = &diffReason
	_, err = uc.Resolve(ctx, diffInput)
	if !errors.Is(err, duplicates.ErrConflict) {
		t.Errorf("expected ErrConflict on different reason, got %v", err)
	}
}

func assertDistinctIdentitySourceRev(t *testing.T, pool *pgxpool.Pool, srcRevID, decisionID int64) {
	t.Helper()
	var (
		resolvedIntoID  pgtype.Int8
		dupResolutionID pgtype.Int8
	)
	err := pool.QueryRow(context.Background(), `
		SELECT resolved_into_revision_id, duplicate_resolution_id
		FROM route_revisions WHERE id = $1;
	`, srcRevID).Scan(&resolvedIntoID, &dupResolutionID)
	if err != nil {
		t.Fatalf("query source revision: %v", err)
	}
	if resolvedIntoID.Valid {
		t.Errorf("expected resolved_into_revision_id to be NULL, got %v", resolvedIntoID)
	}
	if !dupResolutionID.Valid || dupResolutionID.Int64 != decisionID {
		t.Errorf("expected duplicate_resolution_id %d, got %v", decisionID, dupResolutionID)
	}
}

func assertDistinctIdentityResolutionRecord(t *testing.T, pool *pgxpool.Pool, decisionID int64, reason string) {
	t.Helper()
	var storedReason pgtype.Text
	err := pool.QueryRow(context.Background(), `
		SELECT distinct_reason FROM route_duplicate_resolutions WHERE id = $1;
	`, decisionID).Scan(&storedReason)
	if err != nil {
		t.Fatalf("query resolution record: %v", err)
	}
	if !storedReason.Valid || storedReason.String != reason {
		t.Errorf("expected reason %q, got %v", reason, storedReason)
	}
}

func TestRouteCatalogDuplicates_ResolveValidationAndConstraints(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := duplicates.NewUseCase(store, store)
	ctx := context.Background()

	wkt := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	candID, candRevID := insertDraftWithWKT(t, pool, wkt, "Candidate Route", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, candID) })

	srcID, srcRevID := insertDraftWithWKT(t, pool, wkt, "Source Route", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, srcID) })

	now := time.Now()
	reason := "Motivo valido"

	// 1. Stale candidates: candidate in CandidateRouteIDs is not a match.
	unmatchedID := uuid.New()
	staleInput := duplicates.ResolutionInput{
		SourceRouteID:        srcID,
		SourceRevisionNumber: 1,
		DecisionKind:         duplicates.DecisionKindDistinctIdentity,
		Actor:                "editor@example.com",
		DecidedAt:            now,
		CandidateRouteIDs:    []uuid.UUID{unmatchedID},
		CandidateRevisionIDs: []int64{candRevID},
		Reason:               &reason,
	}
	_, err := uc.Resolve(ctx, staleInput)
	if !errors.Is(err, duplicates.ErrStaleCandidates) {
		t.Errorf("expected ErrStaleCandidates for unmatched candidate, got %v", err)
	}

	// 2. Source already published cannot be resolved.
	_, _ = pool.Exec(ctx, `UPDATE routes SET current_public_revision_id = $1 WHERE id = $2`, srcRevID, srcID)
	pubInput := duplicates.ResolutionInput{
		SourceRouteID:        srcID,
		SourceRevisionNumber: 1,
		DecisionKind:         duplicates.DecisionKindDistinctIdentity,
		Actor:                "editor@example.com",
		DecidedAt:            now,
		CandidateRouteIDs:    []uuid.UUID{candID},
		CandidateRevisionIDs: []int64{candRevID},
		Reason:               &reason,
	}
	_, err = uc.Resolve(ctx, pubInput)
	if !errors.Is(err, duplicates.ErrSourceAlreadyPublished) {
		t.Errorf("expected ErrSourceAlreadyPublished for published source, got %v", err)
	}
	_, _ = pool.Exec(ctx, `UPDATE routes SET current_public_revision_id = NULL WHERE id = $1`, srcID)

	// 3. Not found source revision.
	notFoundInput := pubInput
	notFoundInput.SourceRevisionNumber = 99
	_, err = uc.Resolve(ctx, notFoundInput)
	if !errors.Is(err, duplicates.ErrNotFound) {
		t.Errorf("expected ErrNotFound for nonexistent revision, got %v", err)
	}
}
