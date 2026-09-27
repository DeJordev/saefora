package review_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

func TestCorrectPreparesLinkedDraftFromRejectedRevision(t *testing.T) {
	store := newFakeStore()
	store.rev.State = routecatalog.StateRejected

	correction, err := review.NewUseCase(store).Correct(context.Background(), review.CorrectInput{
		RouteID: store.rev.RouteID, RevisionNumber: 1,
	})
	if err != nil {
		t.Fatalf("correct: %v", err)
	}
	if correction.RouteID != store.rev.RouteID || correction.RevisionNumber != 2 || correction.SourceRevisionNumber != 1 {
		t.Fatalf("unexpected correction %+v", correction)
	}
	if len(store.tx.derivedFrom) != 1 || store.tx.derivedFrom[0] != store.rev.ID {
		t.Fatalf("correction must derive from the rejected revision, got %v", store.tx.derivedFrom)
	}
	if store.rev.State != routecatalog.StateRejected || len(store.committed) != 0 {
		t.Fatal("correction must leave the rejected revision and its decisions unchanged")
	}
}

func TestCorrectOnlyAppliesToRejectedRevisions(t *testing.T) {
	cases := map[string]struct {
		state  routecatalog.EditorialState
		mutate func(*review.Revision)
		want   error
	}{
		"draft":     {routecatalog.StateDraft, nil, review.ErrWrongState},
		"validated": {routecatalog.StateValidated, nil, review.ErrWrongState},
		"approved":  {routecatalog.StateApproved, nil, review.ErrWrongState},
		"published": {routecatalog.StateRejected, func(r *review.Revision) { r.Published = true }, review.ErrPublished},
	}
	for name, tc := range cases {
		store := newFakeStore()
		store.rev.State = tc.state
		if tc.mutate != nil {
			tc.mutate(&store.rev)
		}
		_, err := review.NewUseCase(store).Correct(context.Background(), review.CorrectInput{RouteID: store.rev.RouteID, RevisionNumber: 1})
		if !errors.Is(err, tc.want) || len(store.tx.derivedFrom) != 0 {
			t.Errorf("%s: expected %v without a new draft, got %v", name, tc.want, err)
		}
	}
}

func TestCorrectValidatesIdentityAndReportsSafeFailures(t *testing.T) {
	store := newFakeStore()
	uc := review.NewUseCase(store)
	if _, err := uc.Correct(context.Background(), review.CorrectInput{RouteID: uuid.Nil, RevisionNumber: 1}); !errors.Is(err, review.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	store.rev.State = routecatalog.StateRejected
	cause := errors.New("insert failed near secret-evidence-ref")
	store.tx.deriveErr = cause
	_, err := uc.Correct(context.Background(), review.CorrectInput{RouteID: store.rev.RouteID, RevisionNumber: 1})
	if !errors.Is(err, review.ErrStorageFailure) || !errors.Is(err, cause) || err.Error() != review.ErrStorageFailure.Error() {
		t.Fatalf("expected safe storage failure, got %v", err)
	}
}
