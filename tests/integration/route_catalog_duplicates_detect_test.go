//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

func insertDraftWithWKT(t *testing.T, pool *pgxpool.Pool, trackWKT, source string, distanceM float64) (uuid.UUID, int64) {
	t.Helper()
	ctx := context.Background()
	routeID := uuid.New()
	ascent := 100.0
	gpxBytes := []byte(fmt.Sprintf("<gpx creator=%q><trk><trkseg><trkpt lat=\"42.880\" lon=\"-8.545\"><ele>100.0</ele></trkpt><trkpt lat=\"42.885\" lon=\"-8.543\"><ele>150.0</ele></trkpt><trkpt lat=\"42.890\" lon=\"-8.540\"><ele>200.0</ele></trkpt></trkseg></trk></gpx>", source))

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	revID, err := insertRouteDraftTx(ctx, tx, routeID, source, gpxBytes, trackWKT, distanceM, &ascent)
	if err != nil {
		t.Fatalf("insert draft: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit draft: %v", err)
	}
	return routeID, revID
}

func TestRouteCatalogDuplicates_ExactMatchFixtures(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	ctx := context.Background()

	// Base line in Santiago de Compostela.
	subjWKT := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	subjID, _ := insertDraftWithWKT(t, pool, subjWKT, "Fonte A", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, subjID) })

	// Exact same coordinates, different metadata.
	exactWKT := subjWKT
	exactID, _ := insertDraftWithWKT(t, pool, exactWKT, "Fonte B (metadata distinta)", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, exactID) })

	// Reversed coordinates.
	revWKT := "SRID=4326;LINESTRING(-8.540 42.890, -8.543 42.885, -8.545 42.880)"
	revID, _ := insertDraftWithWKT(t, pool, revWKT, "Fonte C (inversa)", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, revID) })

	candidates, err := store.FindCandidates(ctx, subjID, 1)
	if err != nil {
		t.Fatalf("find candidates: %v", err)
	}

	if len(candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(candidates))
	}
	for _, c := range candidates {
		if c.MatchKind != duplicates.MatchKindExact {
			t.Errorf("expected MatchKindExact for route %v, got %v", c.RouteID, c.MatchKind)
		}
	}

	// Prove symmetry: reverse route detects subject as exact.
	revCandidates, err := store.FindCandidates(ctx, revID, 1)
	if err != nil {
		t.Fatalf("find candidates from reverse: %v", err)
	}
	foundSubj := false
	for _, c := range revCandidates {
		if c.RouteID == subjID && c.MatchKind == duplicates.MatchKindExact {
			foundSubj = true
		}
	}
	if !foundSubj {
		t.Error("expected subject to be detected symmetrically as exact match from reverse route")
	}
}

func TestRouteCatalogDuplicates_LikelyMatchFixtures(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	ctx := context.Background()

	// Base track (~1.5 km long).
	subjWKT := "SRID=4326;LINESTRING(-8.5450 42.8800, -8.5430 42.8850, -8.5400 42.8900)"
	subjID, _ := insertDraftWithWKT(t, pool, subjWKT, "Base Line", 1500.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, subjID) })

	// Resampled track with small GPS deviations (within ~15-20 meters).
	// Shift lat by 0.0001 (~11 meters).
	resampledWKT := "SRID=4326;LINESTRING(-8.5451 42.8801, -8.5440 42.8825, -8.5429 42.8851, -8.5415 42.8875, -8.5401 42.8901)"
	resampledID, _ := insertDraftWithWKT(t, pool, resampledWKT, "Resampled GPS", 1520.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, resampledID) })

	candidates, err := store.FindCandidates(ctx, subjID, 1)
	if err != nil {
		t.Fatalf("find candidates: %v", err)
	}

	if len(candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(candidates))
	}
	if candidates[0].RouteID != resampledID || candidates[0].MatchKind != duplicates.MatchKindLikely {
		t.Errorf("expected likely match for %v, got %v (%v)", resampledID, candidates[0].RouteID, candidates[0].MatchKind)
	}

	// Prove symmetry.
	symCandidates, err := store.FindCandidates(ctx, resampledID, 1)
	if err != nil {
		t.Fatalf("find candidates symmetric: %v", err)
	}
	if len(symCandidates) != 1 || symCandidates[0].RouteID != subjID || symCandidates[0].MatchKind != duplicates.MatchKindLikely {
		t.Errorf("expected symmetric likely match for subject, got %v", symCandidates)
	}
}

func TestRouteCatalogDuplicates_LoopFixtures(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	ctx := context.Background()

	// Circular loop A -> B -> C -> D -> A (~2 km loop).
	loopAWKT := "SRID=4326;LINESTRING(-8.540 42.880, -8.535 42.885, -8.540 42.890, -8.545 42.885, -8.540 42.880)"
	loopAID, _ := insertDraftWithWKT(t, pool, loopAWKT, "Loop A", 2000.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, loopAID) })

	// Same loop starting at point C (C -> D -> A -> B -> C) with tiny GPS variation.
	loopCWKT := "SRID=4326;LINESTRING(-8.54005 42.89005, -8.54505 42.88505, -8.54005 42.88005, -8.53505 42.88505, -8.54005 42.89005)"
	loopCID, _ := insertDraftWithWKT(t, pool, loopCWKT, "Loop C", 2010.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, loopCID) })

	candidates, err := store.FindCandidates(ctx, loopAID, 1)
	if err != nil {
		t.Fatalf("find candidates for loop: %v", err)
	}

	if len(candidates) != 1 {
		t.Fatalf("expected 1 likely candidate for loop with shifted start, got %d", len(candidates))
	}
	if candidates[0].RouteID != loopCID || candidates[0].MatchKind != duplicates.MatchKindLikely {
		t.Errorf("expected likely match for %v, got %v (%v)", loopCID, candidates[0].RouteID, candidates[0].MatchKind)
	}
}

func TestRouteCatalogDuplicates_NonMatches(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	ctx := context.Background()

	subjWKT := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	subjID, _ := insertDraftWithWKT(t, pool, subjWKT, "Subj", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, subjID) })

	// 1. Clearly different route (distant in Lugo: -7.5, 43.0).
	distantWKT := "SRID=4326;LINESTRING(-7.550 43.010, -7.548 43.015, -7.545 43.020)"
	distID, _ := insertDraftWithWKT(t, pool, distantWKT, "Distant", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, distID) })

	// 2. Nearby endpoints with divergent middle (> 300m away in middle).
	divergentWKT := "SRID=4326;LINESTRING(-8.545 42.880, -8.555 42.885, -8.540 42.890)"
	divID, _ := insertDraftWithWKT(t, pool, divergentWKT, "Divergent Middle", 1600.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, divID) })

	// 3. Substantial but partial shared section (shares first segment then stops).
	partialWKT := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885)"
	partID, _ := insertDraftWithWKT(t, pool, partialWKT, "Partial Section", 600.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, partID) })

	// 4. Loop vs open track.
	loopWKT := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890, -8.545 42.880)"
	loopID, _ := insertDraftWithWKT(t, pool, loopWKT, "Loop", 1800.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, loopID) })

	candidates, err := store.FindCandidates(ctx, subjID, 1)
	if err != nil {
		t.Fatalf("find candidates: %v", err)
	}

	if len(candidates) != 0 {
		t.Fatalf("expected 0 candidates for non-matches, got %d: %+v", len(candidates), candidates)
	}
}

func TestRouteCatalogDuplicates_SearchScopeAndGrouping(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	ctx := context.Background()

	subjWKT := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	subjID, _ := insertDraftWithWKT(t, pool, subjWKT, "Subj", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, subjID) })

	gpxBytes := []byte("<gpx><trk><trkseg><trkpt lat=\"42.8\" lon=\"-8.5\"/></trkseg></trk></gpx>")
	likelyWKT := "SRID=4326;LINESTRING(-8.5451 42.8801, -8.5431 42.8851, -8.5401 42.8901)"
	candID := seedCandidateWithTwoRevisions(t, pool, gpxBytes, likelyWKT, subjWKT)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, candID) })

	// Add revision 2 to subject route: self-revisions must NOT appear in candidates.
	_, err := pool.Exec(ctx, `
		INSERT INTO route_revisions (route_id, revision_number, source, raw_gpx, track, distance_m, calculated_ascent_m)
		VALUES ($1, 2, 'Subj Rev 2', $2, ST_GeomFromEWKT($3), 1200.0, 50.0)
	`, subjID, gpxBytes, subjWKT)
	if err != nil {
		t.Fatalf("insert subj rev 2: %v", err)
	}

	candidates, err := store.FindCandidates(ctx, subjID, 1)
	if err != nil {
		t.Fatalf("find candidates: %v", err)
	}
	assertCandidateGroupProperties(t, candidates, candID)
	_, err = pool.Exec(ctx, `UPDATE routes SET current_public_revision_id =
		(SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = 2)
		WHERE id = $1`, candID)
	if err != nil {
		t.Fatalf("publish candidate fixture: %v", err)
	}
	publicCandidates, err := store.FindCandidates(ctx, subjID, 1)
	if err != nil {
		t.Fatalf("find public candidate: %v", err)
	}
	if len(publicCandidates) != 1 || publicCandidates[0].RouteTitle == nil || *publicCandidates[0].RouteTitle != "Ruta das Fervenzas" {
		t.Fatalf("expected published title only, got %+v", publicCandidates)
	}

	unknownID := uuid.New()
	_, err = store.FindCandidates(ctx, unknownID, 1)
	if !errors.Is(err, duplicates.ErrNotFound) {
		t.Errorf("expected ErrNotFound for unknown route, got %v", err)
	}
}

func seedCandidateWithTwoRevisions(t *testing.T, pool *pgxpool.Pool, gpxBytes []byte, likelyWKT, exactWKT string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	candID := uuid.New()
	ascent := 50.0
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = insertRouteDraftTx(ctx, tx, candID, "Cand Rev 1", gpxBytes, likelyWKT, 1210.0, &ascent)
	if err != nil {
		t.Fatalf("insert cand rev 1: %v", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO route_revisions (route_id, revision_number, source, raw_gpx, track, distance_m, calculated_ascent_m, name_gl)
		VALUES ($1, 2, 'Cand Rev 2', $2, ST_GeomFromEWKT($3), 1200.0, 50.0, 'Ruta das Fervenzas')
	`, candID, gpxBytes, exactWKT)
	if err != nil {
		t.Fatalf("insert cand rev 2: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit cand: %v", err)
	}
	return candID
}

func assertCandidateGroupProperties(t *testing.T, candidates []duplicates.Candidate, candID uuid.UUID) {
	t.Helper()
	if len(candidates) != 1 {
		t.Fatalf("expected 1 grouped candidate for candID, got %d", len(candidates))
	}
	cand := candidates[0]
	if cand.RouteID != candID {
		t.Errorf("expected candidate route id %v, got %v", candID, cand.RouteID)
	}
	if cand.MatchKind != duplicates.MatchKindExact {
		t.Errorf("expected overall MatchKindExact for candidate with exact revision, got %v", cand.MatchKind)
	}
	if len(cand.MatchedRevisionNumbers) != 2 {
		t.Errorf("expected 2 matched revision numbers, got %v", cand.MatchedRevisionNumbers)
	}
	if cand.RouteTitle != nil {
		t.Errorf("private editorial title must not appear in candidate report, got %q", *cand.RouteTitle)
	}
}
