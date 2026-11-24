package publication_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

func TestLiftSyncBlockRejectsInvalidInput(t *testing.T) {
	routeID := uuid.New()
	for _, in := range []publication.LiftSyncBlockInput{
		{RevisionNumber: 1, Actor: "editor", Reason: "reviewed"},
		{RouteID: routeID, Actor: "editor", Reason: "reviewed"},
		{RouteID: routeID, RevisionNumber: int(int64(math.MaxInt32) + 1), Actor: "editor", Reason: "reviewed"},
		{RouteID: routeID, RevisionNumber: 1, Actor: " sync:xunta", Reason: "reviewed"},
		{RouteID: routeID, RevisionNumber: 1, Actor: " ", Reason: "reviewed"},
		{RouteID: routeID, RevisionNumber: 1, Actor: "editor", Reason: " "},
	} {
		uc := publication.NewUseCase(nil, nil, fixedClock(promoteTime))
		if _, err := uc.LiftSyncBlock(context.Background(), in); !errors.Is(err, publication.ErrInvalidInput) {
			t.Errorf("lift %+v: %v, want ErrInvalidInput", in, err)
		}
	}
}

func TestLiftSyncBlockPreservesOriginalDecision(t *testing.T) {
	candidate := stagedCandidate(3)
	store := newFakeStore(candidate)
	store.blockedThrough = 3
	in := publication.LiftSyncBlockInput{RouteID: candidate.RouteID, RevisionNumber: candidate.Number, Actor: "editor", Reason: "reviewed"}
	ctx := context.Background()
	uc := publication.NewUseCase(store, nil, fixedClock(promoteTime))
	got, err := uc.LiftSyncBlock(ctx, in)
	want := publication.LiftSyncBlockResult{
		RouteID: in.RouteID, RevisionNumber: in.RevisionNumber, Actor: in.Actor,
		LiftedAt: promoteTime, ThroughRevision: 3,
	}
	if err != nil || got != want {
		t.Fatalf("lift = %+v, %v, want %+v", got, err, want)
	}
	in.Actor, in.Reason = "another editor", "another reason"
	uc = publication.NewUseCase(store, nil, fixedClock(promoteTime.Add(time.Hour)))
	got, err = uc.LiftSyncBlock(ctx, in)
	if err != nil || got != want {
		t.Fatalf("repeat = %+v, %v, want %+v", got, err, want)
	}
}

func TestLiftSyncBlockRefusesAZeroInstant(t *testing.T) {
	candidate := stagedCandidate(3)
	store := newFakeStore(candidate)
	store.blockedThrough = 3
	in := publication.LiftSyncBlockInput{RouteID: candidate.RouteID, RevisionNumber: candidate.Number, Actor: "editor", Reason: "reviewed"}

	_, err := publication.NewUseCase(store, nil, fixedClock(time.Time{})).LiftSyncBlock(context.Background(), in)
	if !errors.Is(err, publication.ErrInvalidInput) || store.lift != (publication.LiftSyncBlockResult{}) {
		t.Fatalf("lift at a zero instant: %v with stored lift %+v, want ErrInvalidInput without storage", err, store.lift)
	}
}

// failingLiftStore fails the lift with an error that carries no category.
type failingLiftStore struct{ publication.Store }

func (failingLiftStore) LiftSyncBlock(context.Context, publication.LiftSyncBlockInput, time.Time) (publication.LiftSyncBlockResult, error) {
	return publication.LiftSyncBlockResult{}, errInjected
}

func TestLiftSyncBlockReturnsSafeErrors(t *testing.T) {
	candidate := stagedCandidate(3)
	in := publication.LiftSyncBlockInput{RouteID: candidate.RouteID, RevisionNumber: candidate.Number, Actor: "editor", Reason: "reviewed"}
	for _, tc := range []struct {
		name  string
		store publication.Store
		want  error
	}{
		{"storage fails", failingLiftStore{}, publication.ErrStorageFailure},
		{"no block", newFakeStore(candidate), publication.ErrNoSyncBlock},
		{"no block is a wrong state", newFakeStore(candidate), publication.ErrWrongState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := publication.NewUseCase(tc.store, nil, fixedClock(promoteTime)).LiftSyncBlock(context.Background(), in)
			if !errors.Is(err, tc.want) || strings.Contains(err.Error(), errInjected.Error()) || got != (publication.LiftSyncBlockResult{}) {
				t.Fatalf("lift = %+v, %v, want a safe %v", got, err, tc.want)
			}
		})
	}
}
