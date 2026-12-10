//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

func TestRouteCatalogDuplicates_RejectsIncompleteCandidateSet(t *testing.T) {
	pool := routeCatalogPool(t)
	track := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	firstID, firstRevID := insertDraftWithWKT(t, pool, track, "first", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, firstID) })
	secondID, _ := insertDraftWithWKT(t, pool, track, "second", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, secondID) })
	sourceID, _ := insertDraftWithWKT(t, pool, track, "source", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, sourceID) })
	reason := "separate route"
	input := duplicates.ResolutionInput{
		SourceRouteID: sourceID, SourceRevisionNumber: 1,
		DecisionKind: duplicates.DecisionKindDistinctIdentity,
		Actor:        "editor", DecidedAt: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
		CandidateRouteIDs: []uuid.UUID{firstID}, CandidateRevisionIDs: []int64{firstRevID},
		Reason: &reason,
	}
	store := postgres.NewStore(pool)
	_, err := duplicates.NewUseCase(store, store).Resolve(context.Background(), input)
	if !errors.Is(err, duplicates.ErrStaleCandidates) {
		t.Fatalf("incomplete candidate set must be stale, got %v", err)
	}
}

func TestRouteCatalogDuplicates_ResolutionWorksWithOneConnection(t *testing.T) {
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	track := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	candidateID, candidateRevID := insertDraftWithWKT(t, pool, track, "candidate", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, candidateID) })
	sourceID, _ := insertDraftWithWKT(t, pool, track, "source", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, sourceID) })
	reason := "separate route"
	input := duplicates.ResolutionInput{
		SourceRouteID: sourceID, SourceRevisionNumber: 1,
		DecisionKind: duplicates.DecisionKindDistinctIdentity,
		Actor:        "editor", DecidedAt: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
		CandidateRouteIDs: []uuid.UUID{candidateID}, CandidateRevisionIDs: []int64{candidateRevID},
		Reason: &reason,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	store := postgres.NewStore(pool)
	if _, err := duplicates.NewUseCase(store, store).Resolve(ctx, input); err != nil {
		t.Fatalf("resolution with one connection: %v", err)
	}
}

func TestRouteCatalogDuplicates_RejectsChangedCandidateRevisions(t *testing.T) {
	pool := routeCatalogPool(t)
	track := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	candidateID, firstRevID := insertDraftWithWKT(t, pool, track, "candidate", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, candidateID) })
	sourceID, _ := insertDraftWithWKT(t, pool, track, "source", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, sourceID) })
	_, err := pool.Exec(context.Background(), `
		INSERT INTO route_revisions
		(route_id, revision_number, source, raw_gpx, track, distance_m)
		SELECT route_id, 2, source, raw_gpx, track, distance_m
		FROM route_revisions WHERE id = $1`, firstRevID)
	if err != nil {
		t.Fatal(err)
	}
	reason := "separate route"
	input := duplicates.ResolutionInput{
		SourceRouteID: sourceID, SourceRevisionNumber: 1,
		DecisionKind: duplicates.DecisionKindDistinctIdentity,
		Actor:        "editor", DecidedAt: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
		CandidateRouteIDs: []uuid.UUID{candidateID}, CandidateRevisionIDs: []int64{firstRevID},
		Reason: &reason,
	}
	store := postgres.NewStore(pool)
	_, err = duplicates.NewUseCase(store, store).Resolve(context.Background(), input)
	if !errors.Is(err, duplicates.ErrStaleCandidates) {
		t.Fatalf("changed matching revisions must be stale, got %v", err)
	}
}

// A dense area holds more than the search bound of revisions that cannot match:
// tracks farther than 100 m away and tracks too short to be a likely duplicate.
func TestRouteCatalogDuplicates_DenseUnrelatedRevisionsKeepTheSearchComplete(t *testing.T) {
	pool := routeCatalogPool(t)
	subjectTrack := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	for name, track := range map[string]string{
		"distant": "SRID=4326;LINESTRING(-8.547 42.880, -8.545 42.885, -8.542 42.890)",
		"shorter": "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885)",
	} {
		routeID, revID := insertDraftWithWKT(t, pool, track, name, 1200)
		t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })
		insertRevisionCopies(t, pool, revID, 101)
	}
	duplicateID, _ := insertDraftWithWKT(t, pool, subjectTrack, "duplicate", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, duplicateID) })
	sourceID, _ := insertDraftWithWKT(t, pool, subjectTrack, "source", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, sourceID) })

	got, err := postgres.NewStore(pool).FindCandidates(context.Background(), sourceID, 1)
	if err != nil || len(got) != 1 || got[0].RouteID != duplicateID || got[0].MatchKind != duplicates.MatchKindExact {
		t.Fatalf("candidates = %+v, %v, want only the exact duplicate %s", got, err, duplicateID)
	}
}

func TestRouteCatalogDuplicates_ReportsBroadSearchOfMatchingRevisions(t *testing.T) {
	pool := routeCatalogPool(t)
	track := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	matchingID, matchingRevID := insertDraftWithWKT(t, pool, track, "matching", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, matchingID) })
	sourceID, _ := insertDraftWithWKT(t, pool, track, "source", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, sourceID) })
	insertRevisionCopies(t, pool, matchingRevID, 101)

	_, err := postgres.NewStore(pool).FindCandidates(context.Background(), sourceID, 1)
	if !errors.Is(err, duplicates.ErrSearchIncomplete) {
		t.Fatalf("broad search must report incomplete, got %v", err)
	}
}

// insertRevisionCopies adds revisions 2 through last of the route that owns
// revID, each with the same track.
func insertRevisionCopies(t *testing.T, pool *pgxpool.Pool, revID int64, last int) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO route_revisions
		(route_id, revision_number, source, raw_gpx, track, distance_m)
		SELECT r.route_id, n, r.source, r.raw_gpx, r.track, r.distance_m
		FROM route_revisions r CROSS JOIN generate_series(2, $2::int) AS n
		WHERE r.id = $1`, revID, last)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRouteCatalogDuplicates_ConcurrentDecisionsKeepOneOutcome(t *testing.T) {
	pool := routeCatalogPool(t)
	track := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	candidateID, candidateRevID := insertDraftWithWKT(t, pool, track, "candidate", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, candidateID) })
	sourceID, sourceRevID := insertDraftWithWKT(t, pool, track, "source", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, sourceID) })
	store := postgres.NewStore(pool)
	uc := duplicates.NewUseCase(store, store)
	start := make(chan struct{})
	outcomes := make(chan error, 2)
	for _, reason := range []string{"distinct path A", "distinct path B"} {
		go func(reason string) {
			<-start
			_, err := uc.Resolve(context.Background(), duplicates.ResolutionInput{
				SourceRouteID: sourceID, SourceRevisionNumber: 1,
				DecisionKind: duplicates.DecisionKindDistinctIdentity,
				Actor:        "editor", DecidedAt: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
				CandidateRouteIDs: []uuid.UUID{candidateID}, CandidateRevisionIDs: []int64{candidateRevID},
				Reason: &reason,
			})
			outcomes <- err
		}(reason)
	}
	close(start)
	var successes int
	for range 2 {
		if err := <-outcomes; err == nil {
			successes++
		} else if !errors.Is(err, duplicates.ErrConflict) && !errors.Is(err, duplicates.ErrStorageFailure) {
			t.Fatalf("unexpected concurrent resolution error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("expected exactly one committed decision, got %d", successes)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM route_duplicate_resolutions WHERE source_revision_id = $1`, sourceRevID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected one decision row, got %d", count)
	}
}

func TestRouteCatalogDuplicates_RollsBackAfterDecisionInsertFailure(t *testing.T) {
	pool := routeCatalogPool(t)
	track := "SRID=4326;LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)"
	targetID, targetRevID := insertDraftWithWKT(t, pool, track, "target", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, targetID) })
	sourceID, sourceRevID := insertDraftWithWKT(t, pool, track, "source", 1200)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, sourceID) })
	// Directly exercise the persistence boundary to make its actor constraint fail
	// after it has inserted the destination revision within the transaction.
	_, err := postgres.NewStore(pool).ResolveDuplicate(context.Background(), duplicates.ResolutionInput{
		SourceRouteID: sourceID, SourceRevisionNumber: 1,
		DecisionKind: duplicates.DecisionKindExistingRoute,
		Actor:        "", DecidedAt: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
		CandidateRouteIDs: []uuid.UUID{targetID}, CandidateRevisionIDs: []int64{targetRevID},
		TargetRouteID: &targetID,
	})
	if !errors.Is(err, duplicates.ErrStorageFailure) {
		t.Fatalf("expected database constraint failure, got %v", err)
	}
	var targetRevisions, decisions int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM route_revisions WHERE route_id = $1`, targetID).Scan(&targetRevisions); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM route_duplicate_resolutions WHERE source_revision_id = $1`, sourceRevID).Scan(&decisions); err != nil {
		t.Fatal(err)
	}
	if targetRevisions != 1 || decisions != 0 {
		t.Fatalf("failed resolution left partial state: target revisions=%d, decisions=%d", targetRevisions, decisions)
	}
}
