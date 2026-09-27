package review_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

func TestBoundaryFindingIsStoredAtValidationAndRecheckedAtApproval(t *testing.T) {
	store := newFakeStore()
	store.tx.inBand = true
	uc := review.NewUseCase(store)
	in := validateInput(store)
	in.ManualFinding = affirmativeFinding()

	if _, err := uc.Validate(context.Background(), in); err != nil {
		t.Fatalf("validate with affirmative finding: %v", err)
	}
	stored := store.committed[0].Finding
	if stored == nil || *stored != *in.ManualFinding || store.committed[0].Geography.Reason != geography.ReasonManualFinding {
		t.Fatalf("validation must store the accepted finding, got %+v", store.committed[0])
	}
	store.tx.lastFinding = nil
	if _, err := uc.Approve(context.Background(), approveInput(store)); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if store.tx.lastFinding == nil || *store.tx.lastFinding != *stored {
		t.Fatal("approval must recheck geography with the finding accepted at validation")
	}
}

func TestApprovalRefusesObsoleteBoundaryFinding(t *testing.T) {
	store := newFakeStore()
	store.tx.inBand = true
	uc := review.NewUseCase(store)
	in := validateInput(store)
	in.ManualFinding = affirmativeFinding()
	if _, err := uc.Validate(context.Background(), in); err != nil {
		t.Fatalf("validate: %v", err)
	}
	// A new boundary edition makes the stored finding no longer applicable.
	store.rev.Decisions[0].Finding.BoundaryEdition = "edition-0"

	_, err := uc.Approve(context.Background(), approveInput(store))
	var blocked *review.BlockedError
	if !errors.As(err, &blocked) || !hasBlocker(blocked.Blockers, "geography") {
		t.Fatalf("expected geographic blocker for an obsolete finding, got %v", err)
	}
	assertNoSecret(t, err, blocked.Blockers)
}

func TestValidationRefusesUnusableBoundaryFindings(t *testing.T) {
	negative := affirmativeFinding()
	negative.WholeRouteInGalicia = false
	mismatched := affirmativeFinding()
	mismatched.TrackIdentity = "another-track"
	cases := map[string]struct {
		inBand  bool
		finding *geography.ManualFinding
		code    string
	}{
		"missing in band":      {true, nil, string(geography.ReasonBoundaryUncertain)},
		"negative":             {true, negative, string(geography.ReasonManualFindingNo)},
		"mismatched track":     {true, mismatched, string(geography.ReasonBoundaryUncertain)},
		"unneeded when inside": {false, affirmativeFinding(), "manual_finding_not_applicable"},
	}
	for name, tc := range cases {
		store := newFakeStore()
		store.tx.inBand = tc.inBand
		in := validateInput(store)
		in.ManualFinding = tc.finding
		_, err := review.NewUseCase(store).Validate(context.Background(), in)
		var blocked *review.BlockedError
		if !errors.As(err, &blocked) || !hasCode(blocked, tc.code) {
			t.Errorf("%s: expected blocker %s, got %v", name, tc.code, err)
			continue
		}
		if len(store.committed) != 0 {
			t.Errorf("%s: blocked validation recorded a decision", name)
		}
		assertNoSecret(t, err, blocked.Blockers)
	}
}

func TestDuplicateGate(t *testing.T) {
	routeB, routeC, source := uuid.New(), uuid.New(), uuid.New()
	candB := duplicates.Candidate{RouteID: routeB, MatchedRevisionIDs: []int64{7}}
	candC := duplicates.Candidate{RouteID: routeC, MatchedRevisionIDs: []int64{9}}
	distinct := func(subject uuid.UUID) *review.DuplicateResolution {
		return &review.DuplicateResolution{
			Kind: duplicates.DecisionKindDistinctIdentity, SourceRouteID: subject, SourceRevisionID: 41,
			CandidateRouteIDs: []uuid.UUID{routeB}, CandidateRevisions: []review.CandidateRevision{{RouteID: routeB, RevisionID: 7}},
		}
	}
	// The subject is the revision prepared under target route T for source S.
	target := func(subject uuid.UUID) *review.DuplicateResolution {
		return &review.DuplicateResolution{
			Kind: duplicates.DecisionKindExistingRoute, SourceRouteID: source, SourceRevisionID: 5, TargetRouteID: &subject,
			CandidateRouteIDs: []uuid.UUID{subject, routeB},
			CandidateRevisions: []review.CandidateRevision{
				{RouteID: subject, RevisionID: 3}, {RouteID: routeB, RevisionID: 7},
			},
		}
	}
	consumedSource := duplicates.Candidate{RouteID: source, MatchedRevisionIDs: []int64{5}}
	cases := []struct {
		name       string
		candidates []duplicates.Candidate
		resolution func(uuid.UUID) *review.DuplicateResolution
		searchErr  error
		code       string
	}{
		{"no candidates", nil, nil, nil, ""},
		{"unresolved", []duplicates.Candidate{candB}, nil, nil, "unresolved"},
		{"distinct identity still current", []duplicates.Candidate{candB}, distinct, nil, ""},
		{"distinct identity with new match", []duplicates.Candidate{candB, candC}, distinct, nil, "stale_resolution"},
		{"distinct identity with new revision", []duplicates.Candidate{{RouteID: routeB, MatchedRevisionIDs: []int64{7, 8}}}, distinct, nil, "stale_resolution"},
		{"target recognises consumed source", []duplicates.Candidate{consumedSource, candB}, target, nil, ""},
		{"target with unrelated new match", []duplicates.Candidate{consumedSource, candB, candC}, target, nil, "stale_resolution"},
		{"incomplete search", nil, nil, duplicates.ErrSearchIncomplete, "search_incomplete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			store.tx.candidates, store.tx.candErr = tc.candidates, tc.searchErr
			if tc.resolution != nil {
				store.rev.DuplicateResolution = tc.resolution(store.rev.RouteID)
			}
			_, err := review.NewUseCase(store).Validate(context.Background(), validateInput(store))
			if tc.code == "" {
				if err != nil {
					t.Fatalf("expected validation, got %v", err)
				}
				return
			}
			var blocked *review.BlockedError
			if !errors.As(err, &blocked) || !hasCode(blocked, tc.code) {
				t.Fatalf("expected duplicate blocker %s, got %v", tc.code, err)
			}
		})
	}
}

func TestDuplicateSearchFailureIsNotAnEmptySet(t *testing.T) {
	store := newFakeStore()
	store.tx.candErr = duplicates.ErrStorageFailure
	_, err := review.NewUseCase(store).Validate(context.Background(), validateInput(store))
	if !errors.Is(err, review.ErrStorageFailure) || len(store.committed) != 0 {
		t.Fatalf("expected failed search to block with a storage failure, got %v", err)
	}
}

func TestIdenticalRetriesReplayAndChangedRequestsConflict(t *testing.T) {
	store := newFakeStore()
	store.tx.inBand = true
	uc := review.NewUseCase(store)
	in := validateInput(store)
	in.DecidedAt = decisionTime.Add(123 * time.Nanosecond)
	in.ManualFinding = affirmativeFinding()
	first, err := uc.Validate(context.Background(), in)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}

	retry, err := uc.Validate(context.Background(), in)
	if err != nil || retry != first || len(store.committed) != 1 {
		t.Fatalf("identical retry must replay without a new row: %+v, %v, rows=%d", retry, err, len(store.committed))
	}
	changedActor, changedTime, changedFinding := in, in, in
	changedActor.Actor = "outra"
	changedTime.DecidedAt = decisionTime.Add(time.Second)
	other := affirmativeFinding()
	other.Rationale = "Outro motivo"
	changedFinding.ManualFinding = other
	for name, changed := range map[string]review.ValidateInput{"actor": changedActor, "time": changedTime, "finding": changedFinding} {
		if _, err := uc.Validate(context.Background(), changed); !errors.Is(err, review.ErrConflict) {
			t.Errorf("changed %s: expected ErrConflict, got %v", name, err)
		}
	}

	rejection := rejectInput(store, "Motivo")
	if _, err := uc.Reject(context.Background(), rejection); err != nil {
		t.Fatalf("reject validated: %v", err)
	}
	rejection.Reasons = []string{"Outro motivo"}
	if _, err := uc.Reject(context.Background(), rejection); !errors.Is(err, review.ErrConflict) {
		t.Fatalf("changed reasons: expected ErrConflict, got %v", err)
	}
	if len(store.committed) != 2 {
		t.Fatalf("conflicts must not add rows, got %d", len(store.committed))
	}
}

func hasCode(blocked *review.BlockedError, code string) bool {
	for _, blocker := range blocked.Blockers {
		if blocker.Code == code {
			return true
		}
	}
	return false
}
