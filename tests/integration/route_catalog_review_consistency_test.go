//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

func TestRouteCatalogReview_DuplicateResolutionIsRechecked(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	dup := duplicates.NewUseCase(f.store, f.store)
	track := reviewInteriorGPX(4)
	subject := f.importReady(t, track)
	other := f.importReady(t, track)

	validate := review.ValidateInput{RouteID: subject.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime}
	_, err := f.review.Validate(ctx, validate)
	var blocked *review.BlockedError
	if !errors.As(err, &blocked) || !blockedWithCode(blocked, "unresolved") {
		t.Fatalf("expected unresolved duplicate blocker, got %v", err)
	}
	resolveDistinct(t, dup, subject.RouteID, "Traza compartida pero ruta distinta")
	if _, err := f.review.Validate(ctx, validate); err != nil {
		t.Fatalf("validate after distinct-identity resolution: %v", err)
	}

	newcomer := f.importReady(t, track)
	_, err = f.review.Approve(ctx, review.ApproveInput{RouteID: subject.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime.Add(time.Minute)})
	if !errors.As(err, &blocked) || !blockedWithCode(blocked, "stale_resolution") {
		t.Fatalf("expected stale resolution at approval, got %v", err)
	}

	// The newcomer becomes a revision of the other route; that derived
	// revision recognises the consumed newcomer draft as resolved.
	report, err := dup.Detect(ctx, newcomer.RouteID, 1)
	if err != nil {
		t.Fatalf("detect newcomer candidates: %v", err)
	}
	routes, revisions := candidateSets(report)
	resolved, err := dup.Resolve(ctx, duplicates.ResolutionInput{
		SourceRouteID: newcomer.RouteID, SourceRevisionNumber: 1, DecisionKind: duplicates.DecisionKindExistingRoute,
		Actor: "a", DecidedAt: reviewTime, CandidateRouteIDs: routes, CandidateRevisionIDs: revisions, TargetRouteID: &other.RouteID,
	})
	if err != nil {
		t.Fatalf("resolve newcomer into other route: %v", err)
	}
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: newcomer.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime}); !errors.Is(err, review.ErrConsumed) {
		t.Fatalf("consumed source: expected ErrConsumed, got %v", err)
	}
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: other.RouteID, RevisionNumber: *resolved.NewRevisionNumber, Actor: "a", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("validate derived revision under the chosen route: %v", err)
	}
}

func resolveDistinct(t *testing.T, dup *duplicates.UseCase, routeID uuid.UUID, reason string) {
	t.Helper()
	report, err := dup.Detect(context.Background(), routeID, 1)
	if err != nil {
		t.Fatalf("detect candidates: %v", err)
	}
	routes, revisions := candidateSets(report)
	_, err = dup.Resolve(context.Background(), duplicates.ResolutionInput{
		SourceRouteID: routeID, SourceRevisionNumber: 1, DecisionKind: duplicates.DecisionKindDistinctIdentity,
		Actor: "a", DecidedAt: reviewTime, CandidateRouteIDs: routes, CandidateRevisionIDs: revisions, Reason: &reason,
	})
	if err != nil {
		t.Fatalf("resolve distinct identity: %v", err)
	}
}

func candidateSets(report duplicates.DetectionReport) ([]uuid.UUID, []int64) {
	var routes []uuid.UUID
	var revisions []int64
	for _, candidate := range report.Candidates {
		routes = append(routes, candidate.RouteID)
		revisions = append(revisions, candidate.MatchedRevisionIDs...)
	}
	return routes, revisions
}

func blockedWithCode(blocked *review.BlockedError, code string) bool {
	for _, blocker := range blocked.Blockers {
		if blocker.Code == code {
			return true
		}
	}
	return false
}

func TestRouteCatalogReview_IdenticalRetryReplays(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(5))
	in := review.ValidateInput{RouteID: imported.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime.Add(789 * time.Nanosecond)}

	first, err := f.review.Validate(ctx, in)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	retry, err := f.review.Validate(ctx, in)
	if err != nil || retry != first {
		t.Fatalf("identical retry must replay the original outcome: %+v, %v", retry, err)
	}
	in.Actor = "b"
	if _, err := f.review.Validate(ctx, in); !errors.Is(err, review.ErrConflict) {
		t.Fatalf("changed actor: expected ErrConflict, got %v", err)
	}
	if f.decisionCount(t, imported.RouteID) != 1 {
		t.Fatal("retries must not add audit rows")
	}
}

func TestRouteCatalogReview_ConcurrentDecisionsKeepOneOutcome(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(6))
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: imported.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("validate: %v", err)
	}

	const workers = 6
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			at := reviewTime.Add(time.Minute)
			if i%2 == 0 {
				_, errs[i] = f.review.Approve(ctx, review.ApproveInput{RouteID: imported.RouteID, RevisionNumber: 1, Actor: fmt.Sprintf("editor-%d", i), DecidedAt: at})
				return
			}
			_, errs[i] = f.review.Reject(ctx, review.RejectInput{RouteID: imported.RouteID, RevisionNumber: 1, Actor: fmt.Sprintf("editor-%d", i), DecidedAt: at, Reasons: []string{"x"}})
		}(i)
	}
	wg.Wait()

	succeeded := 0
	for i, err := range errs {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, review.ErrConflict):
			t.Fatalf("worker %d: expected success or ErrConflict, got %v", i, err)
		}
	}
	var terminal int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM route_revision_decisions WHERE route_id = $1 AND decision_kind <> 'validate'`, imported.RouteID).Scan(&terminal); err != nil {
		t.Fatalf("count terminal decisions: %v", err)
	}
	if succeeded != 1 || terminal != 1 {
		t.Fatalf("expected exactly one committed outcome, got %d successes and %d rows", succeeded, terminal)
	}
}

func TestRouteCatalogReview_RollsBackStateWhenDecisionInsertFails(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(7))
	// Exercise the persistence boundary directly: the state update succeeds
	// before the blank actor violates the decision row constraint.
	_, err := f.store.Decide(ctx, imported.RouteID, 1, func(ctx context.Context, rev review.Revision, tx review.Transaction) (review.Result, error) {
		_, err := tx.RecordDecision(ctx, review.NewDecision{
			RevisionID: rev.ID, RouteID: rev.RouteID, Kind: review.DecisionReject, Actor: "",
			DecidedAt: reviewTime, Previous: routecatalog.StateDraft, Resulting: routecatalog.StateRejected,
			Reasons: []string{"x"}, ContentDigest: "digest",
		})
		return review.Result{}, err
	})
	if !errors.Is(err, review.ErrStorageFailure) {
		t.Fatalf("expected storage failure, got %v", err)
	}
	if f.state(t, imported.RouteID, 1) != "draft" || f.decisionCount(t, imported.RouteID) != 0 {
		t.Fatal("failed decision left partial state or audit rows")
	}
}
