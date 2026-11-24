package publication_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// syncedCandidate turns c into a validated synced revision of an osm route.
func syncedCandidate(c publication.Candidate) publication.Candidate {
	c.Origin, c.State, c.SyncActor = routecatalog.OriginSynced, routecatalog.StateValidated, "sync:osm"
	return c
}

func TestPromoteRefusesABlockedRevisionInEveryState(t *testing.T) {
	unstaged := syncedCandidate(withdrawnCandidate(staging.RetirementRetired))
	unstaged.Staging = nil
	replayed := syncedCandidate(publicCandidate())
	replayed.Withdrawn = true
	withdrawn := publication.RouteState{PublicRevision: 1, Withdrawn: true}
	for _, tc := range []struct {
		name      string
		candidate publication.Candidate
		observed  publication.RouteState
	}{
		{"ready revision", syncedCandidate(withdrawnCandidate(staging.RetirementRetired)), withdrawn},
		{"ready revision observed before the withdrawal", syncedCandidate(withdrawnCandidate(staging.RetirementPending)), publication.RouteState{PublicRevision: 1}},
		{"unstaged revision", unstaged, withdrawn},
		{"replay of the withdrawn publication", replayed, publication.RouteState{PublicRevision: 2, Withdrawn: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.candidate.SyncBlocked = true
			store, retirer := newFakeStore(tc.candidate), &fakeRetirer{}
			before := store.state()
			in := observing(tc.candidate, "sync:osm", tc.observed)
			in.Origin = routecatalog.OriginSynced

			_, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Promote(context.Background(), in)

			if !errors.Is(err, publication.ErrSyncBlocked) || !errors.Is(err, publication.ErrWrongState) {
				t.Fatalf("Promote: %v, want ErrSyncBlocked as a kind of ErrWrongState", err)
			}
			if store.state() != before {
				t.Fatalf("state = %+v, want %+v", store.state(), before)
			}
			assertAttempts(t, store, retirer, 0, 0)
		})
	}
}

func TestPromoteRestoresAWithdrawnSyncedRouteThatIsNotBlocked(t *testing.T) {
	c := syncedCandidate(withdrawnCandidate(staging.RetirementRetired))
	store := newFakeStore(c)
	in := observing(c, "sync:osm", publication.RouteState{PublicRevision: 1, Withdrawn: true})
	in.Origin = routecatalog.OriginSynced

	if _, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), in); err != nil {
		t.Fatalf("Promote: %v", err)
	}
	if state := store.state(); state != (publication.RouteState{PublicRevision: 2}) {
		t.Fatalf("state = %+v, want revision 2 public", state)
	}
}

func TestObserveReportsABlockedRoute(t *testing.T) {
	c := syncedCandidate(withdrawnCandidate(staging.RetirementRetired))
	store := newFakeStore(c)
	store.failObserve = publication.ErrSyncBlocked

	_, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Observe(context.Background(), c.RouteID)
	if !errors.Is(err, publication.ErrSyncBlocked) {
		t.Fatalf("Observe: %v, want ErrSyncBlocked", err)
	}
}

func TestSyncBlockedIsADistinctKindOfWrongState(t *testing.T) {
	for _, other := range []error{publication.ErrNotStaged, publication.ErrStagingClosed, publication.ErrPermissionExpired, publication.ErrConflict} {
		if errors.Is(publication.ErrSyncBlocked, other) {
			t.Errorf("ErrSyncBlocked matches %v", other)
		}
	}
}

// A manual actor that looked like a source would blur which path withdrew the route.
func TestWithdrawRejectsAnActorThatImpersonatesASource(t *testing.T) {
	for _, actor := range []string{"sync:osm", "sync:", " sync:xunta", "sync:outra"} {
		t.Run(actor, func(t *testing.T) {
			c := publicCandidate()
			store, retirer := newFakeStore(c), &fakeRetirer{}
			in := withdrawInput(c)
			in.Actor = actor

			_, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Withdraw(context.Background(), in)
			if !errors.Is(err, publication.ErrInvalidInput) || store.sessions != 0 || store.state().Withdrawn {
				t.Fatalf("Withdraw = %v with %d sessions, want ErrInvalidInput without storage", err, store.sessions)
			}
		})
	}
	c := publicCandidate()
	in := withdrawInput(c)
	in.Actor = "equipo sync: rutas"
	if _, err := publication.NewUseCase(newFakeStore(c), &fakeRetirer{}, fixedClock(promoteTime)).Withdraw(context.Background(), in); err != nil {
		t.Fatalf("an actor that only contains the prefix: %v", err)
	}
}
