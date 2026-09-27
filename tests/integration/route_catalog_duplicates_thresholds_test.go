//go:build integration

package integration_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

func TestRouteCatalogDuplicates_ThresholdBoundaries(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	ctx := context.Background()

	// Base track (~1.2 km).
	subjWKT := "SRID=4326;LINESTRING(-8.5450 42.8800, -8.5430 42.8850, -8.5400 42.8900)"
	subjID, _ := insertDraftWithWKT(t, pool, subjWKT, "Subj Base", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, subjID) })

	// 1. Just inside Hausdorff threshold: shift by 0.0003 deg latitude (~33m, threshold is 50m).
	insideWKT := "SRID=4326;LINESTRING(-8.5450 42.8803, -8.5430 42.8853, -8.5400 42.8903)"
	insideID, _ := insertDraftWithWKT(t, pool, insideWKT, "Inside Threshold", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, insideID) })

	// 2. Just outside Hausdorff threshold: shift by 0.0008 deg latitude (~88m, threshold is 50m).
	outsideWKT := "SRID=4326;LINESTRING(-8.5450 42.8808, -8.5430 42.8858, -8.5400 42.8908)"
	outsideID, _ := insertDraftWithWKT(t, pool, outsideWKT, "Outside Threshold", 1200.0)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, outsideID) })

	assertInsideThresholdMatches(t, ctx, store, subjID, insideID)
	assertOutsideThresholdExcludes(t, ctx, store, subjID, outsideID)
}

func assertInsideThresholdMatches(t *testing.T, ctx context.Context, store *postgres.Store, subjID, insideID uuid.UUID) {
	t.Helper()
	candidates, err := store.FindCandidates(ctx, subjID, 1)
	if err != nil {
		t.Fatalf("find candidates: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected exactly 1 candidate (inside threshold), got %d: %+v", len(candidates), candidates)
	}
	if candidates[0].RouteID != insideID {
		t.Errorf("expected candidate %v to match, got %v", insideID, candidates[0].RouteID)
	}
	if candidates[0].MatchKind != duplicates.MatchKindLikely {
		t.Errorf("expected MatchKindLikely, got %v", candidates[0].MatchKind)
	}

	// Verify symmetry: detecting from insideID finds subjID.
	insideCandidates, err := store.FindCandidates(ctx, insideID, 1)
	if err != nil {
		t.Fatalf("find candidates from insideID: %v", err)
	}
	if len(insideCandidates) != 1 || insideCandidates[0].RouteID != subjID {
		t.Errorf("expected symmetric match for subjID, got %+v", insideCandidates)
	}
}

func assertOutsideThresholdExcludes(t *testing.T, ctx context.Context, store *postgres.Store, subjID, outsideID uuid.UUID) {
	t.Helper()
	outsideCandidates, err := store.FindCandidates(ctx, outsideID, 1)
	if err != nil {
		t.Fatalf("find candidates from outsideID: %v", err)
	}
	for _, c := range outsideCandidates {
		if c.RouteID == subjID {
			t.Errorf("expected outsideID not to match subjID, but it matched: %+v", c)
		}
	}
}
