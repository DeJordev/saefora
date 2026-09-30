package publication_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// replacementCandidate returns revision 2, approved and fully staged, of a
// route whose public revision is revision 1 with id 40.
func replacementCandidate() publication.Candidate {
	c := stagedCandidate(3)
	c.Current = &publication.PublicRevision{ID: 40, Number: 1}
	return c
}

// withdrawnCandidate returns revision 2 of a route withdrawn while revision 1
// was public, whose references retire with the given status.
func withdrawnCandidate(retirement staging.RetirementStatus) publication.Candidate {
	c := replacementCandidate()
	c.Withdrawn, c.Current.Retirement = true, retirement
	return c
}

func observing(c publication.Candidate, actor string, observed publication.RouteState) publication.PromoteInput {
	in := promoteInput(c, actor)
	in.Observed = observed
	return in
}

func TestPromoteReplacesThePublicRevisionAndRetiresTheOldReferences(t *testing.T) {
	c := replacementCandidate()
	store, retirer := newFakeStore(c), &fakeRetirer{}

	got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).
		Promote(context.Background(), observing(c, "editora", publication.RouteState{PublicRevision: 1}))
	if err != nil {
		t.Fatalf("Promote: %v", err)
	}

	assertEditorialTargets(t, c.RouteID, got.Targets, 3)
	if got.Replaced == nil || *got.Replaced != (publication.Replaced{RevisionNumber: 1, Retired: true}) {
		t.Fatalf("replaced = %+v, want revision 1 retired", got.Replaced)
	}
	if state := store.state(); state != (publication.RouteState{PublicRevision: 2}) || len(store.decisions) != 1 || store.replacedBy[got.Decision.ID] != 40 {
		t.Fatalf("state = %+v, decisions = %+v, replaced = %v", state, store.decisions, store.replacedBy)
	}
	want := []staging.RevisionKey{{RouteID: c.RouteID, RevisionNumber: 1}}
	if !slices.Equal(retirer.calls, want) {
		t.Fatalf("retirements = %+v, want %+v", retirer.calls, want)
	}
}

func TestPromoteKeepsACommittedReplacementWhenRetirementFails(t *testing.T) {
	c := replacementCandidate()
	store, retirer := newFakeStore(c), &fakeRetirer{fail: []error{staging.Failure(staging.ErrRetirementPending, errInjected)}}
	in := observing(c, "editora", publication.RouteState{PublicRevision: 1})

	got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Promote(context.Background(), in)
	assertSafeRetirementPending(t, err)
	assertCommittedWithPendingRetirement(t, got, store)

	// A repeat, even by another actor with a stale observation, confirms the
	// decision and resumes only the pending retirement.
	again, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime.Add(time.Hour))).
		Promote(context.Background(), promoteInput(c, "revisor"))
	if err != nil || again.Decision != got.Decision || !again.Replaced.Retired {
		t.Fatalf("repeat = %+v, %v; want the original decision with retirement complete", again, err)
	}
	assertAttempts(t, store, retirer, 1, 2)

	// The real retirer persists completion; reflect that state in the store
	// because this stub only returns the retirement result.
	store.candidate.Replaced.Retirement = staging.RetirementRetired

	// Once retired, a further repeat makes no retirement attempt.
	if _, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Promote(context.Background(), in); err != nil {
		t.Fatalf("third Promote: %v", err)
	}
	assertAttempts(t, store, retirer, 1, 2)
}

func assertSafeRetirementPending(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, publication.ErrRetirementPending) || strings.Contains(err.Error(), "42.880") {
		t.Fatalf("Promote = %v, want a safe ErrRetirementPending", err)
	}
}

func assertCommittedWithPendingRetirement(t *testing.T, got publication.Result, store *fakeStore) {
	t.Helper()
	if got.Decision.ID != 1 || got.Replaced == nil || got.Replaced.Retired || !store.public() {
		t.Fatalf("result = %+v, public = %v; want the committed publication with pending retirement", got, store.public())
	}
}

// assertAttempts checks the committed decisions and the retirement attempts,
// at most one per Promote invocation.
func assertAttempts(t *testing.T, store *fakeStore, retirer *fakeRetirer, decisions, retirements int) {
	t.Helper()
	if len(store.decisions) != decisions || len(retirer.calls) != retirements {
		t.Fatalf("decisions = %+v, retirement attempts = %d; want %d and %d", store.decisions, len(retirer.calls), decisions, retirements)
	}
}

func TestPromoteRestoresAWithdrawnRouteUnderTheSameID(t *testing.T) {
	for _, tc := range []struct {
		name        string
		retirement  staging.RetirementStatus
		wantRetires int
	}{
		{"withdrawal retirement pending", staging.RetirementPending, 1},
		{"withdrawal retirement complete", staging.RetirementRetired, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := withdrawnCandidate(tc.retirement)
			store, retirer := newFakeStore(c), &fakeRetirer{}

			got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).
				Promote(context.Background(), observing(c, "editora", publication.RouteState{PublicRevision: 1, Withdrawn: true}))
			if err != nil || got.RouteID != c.RouteID || got.Replaced == nil || !got.Replaced.Retired || got.Replaced.RevisionNumber != 1 {
				t.Fatalf("Promote = %+v, %v", got, err)
			}
			if state := store.state(); state != (publication.RouteState{PublicRevision: 2}) {
				t.Fatalf("state = %+v, want revision 2 public and not withdrawn", state)
			}
			if len(retirer.calls) != tc.wantRetires || store.candidate.Replaced.Retirement != tc.retirement {
				t.Fatalf("retirements = %d, replaced status = %s", len(retirer.calls), store.candidate.Replaced.Retirement)
			}
		})
	}
}

func TestPromoteNeverReplaysAnOldPublicationDecision(t *testing.T) {
	decided := &publication.Decision{ID: 9, Actor: "editora", DecidedAt: promoteTime.Add(-time.Hour)}
	for _, tc := range []struct {
		name   string
		mutate func(*publication.Candidate)
	}{
		{"revision of a withdrawn route", func(c *publication.Candidate) {
			c.Withdrawn, c.Published, c.Decision = true, true, decided
			c.Current = &publication.PublicRevision{ID: c.ID, Number: c.Number, Retirement: staging.RetirementPending}
		}},
		{"superseded revision", func(c *publication.Candidate) {
			c.Decision, c.Staging.Retirement = decided, staging.RetirementRetired
			c.Current = &publication.PublicRevision{ID: 50, Number: 3}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stagedCandidate(3)
			tc.mutate(&c)
			store, retirer := newFakeStore(c), &fakeRetirer{}
			before := store.state()

			_, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).
				Promote(context.Background(), observing(c, "editora", before))
			if !errors.Is(err, publication.ErrWrongState) || store.state() != before || len(store.decisions) != 0 || len(retirer.calls) != 0 {
				t.Fatalf("Promote = %v; state %+v, decisions %+v, retirements %d", err, store.state(), store.decisions, len(retirer.calls))
			}
		})
	}
}

func TestPromoteRefusesARouteStateItDidNotObserve(t *testing.T) {
	for _, tc := range []struct {
		name     string
		c        publication.Candidate
		observed publication.RouteState
	}{
		{"never public, now public", replacementCandidate(), publication.RouteState{}},
		{"another replacement won", replacementCandidate(), publication.RouteState{PublicRevision: 3}},
		{"withdrawn after observation", withdrawnCandidate(staging.RetirementPending), publication.RouteState{PublicRevision: 1}},
		{"restored after observation", replacementCandidate(), publication.RouteState{PublicRevision: 1, Withdrawn: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, retirer := newFakeStore(tc.c), &fakeRetirer{}
			before := store.state()

			_, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).
				Promote(context.Background(), observing(tc.c, "editora", tc.observed))
			if !errors.Is(err, publication.ErrConflict) || store.state() != before || len(store.decisions) != 0 || len(retirer.calls) != 0 {
				t.Fatalf("Promote = %v; state %+v, decisions %+v, retirements %d", err, store.state(), store.decisions, len(retirer.calls))
			}
		})
	}
}

func TestPromoteReplacementFailureKeepsTheOldRevisionPublic(t *testing.T) {
	expiry := promoteTime
	for _, tc := range []struct {
		name   string
		mutate func(*publication.Candidate, *fakeStore)
		want   error
	}{
		{"incomplete staging", func(c *publication.Candidate, _ *fakeStore) { c.Staging.Status = staging.StatusStaging }, publication.ErrNotStaged},
		{"permission expires at the decision instant", func(c *publication.Candidate, _ *fakeStore) { c.PermissionExpiresAt = &expiry }, publication.ErrPermissionExpired},
		{"corrupt ordered targets", func(c *publication.Candidate, _ *fakeStore) { c.Staging.References[1].TargetRevision = 0 }, publication.ErrCorruptData},
		{"switch write fails", func(_ *publication.Candidate, s *fakeStore) { s.failPublish = errInjected }, publication.ErrStorageFailure},
		{"competing switch", func(_ *publication.Candidate, s *fakeStore) { s.failPublish = publication.ErrConflict }, publication.ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := replacementCandidate()
			store := newFakeStore(c)
			tc.mutate(&store.candidate, store)
			retirer := &fakeRetirer{}

			_, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).
				Promote(context.Background(), observing(c, "editora", publication.RouteState{PublicRevision: 1}))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Promote = %v, want %v", err, tc.want)
			}
			if store.state() != (publication.RouteState{PublicRevision: 1}) || store.candidate.Current.Retirement != "" || len(store.decisions) != 0 || len(retirer.calls) != 0 {
				t.Fatalf("failure changed the old publication: state %+v, current %+v, retirements %d", store.state(), store.candidate.Current, len(retirer.calls))
			}
		})
	}
}

func TestPromoteReplacementRecoversALostCommitAcknowledgement(t *testing.T) {
	c := replacementCandidate()
	store, retirer := newFakeStore(c), &fakeRetirer{}
	store.loseCommit = errInjected
	in := observing(c, "editora", publication.RouteState{PublicRevision: 1})

	if _, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Promote(context.Background(), in); !errors.Is(err, publication.ErrStorageFailure) {
		t.Fatalf("Promote with a lost acknowledgement: %v, want ErrStorageFailure", err)
	}
	if len(retirer.calls) != 0 {
		t.Fatal("retirement ran before the switch was proven committed")
	}
	got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime.Add(time.Minute))).Promote(context.Background(), in)
	if err != nil || got.Decision.ID != 1 || !got.Decision.DecidedAt.Equal(promoteTime) || !got.Replaced.Retired || len(store.decisions) != 1 || len(retirer.calls) != 1 {
		t.Fatalf("repeat = %+v, %v; decisions %+v, retirements %d", got, err, store.decisions, len(retirer.calls))
	}
}

func TestObserveReportsTheCommittedRouteState(t *testing.T) {
	c := withdrawnCandidate(staging.RetirementPending)
	store := newFakeStore(c)
	uc := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime))

	if got, err := uc.Observe(context.Background(), c.RouteID); err != nil || got != (publication.RouteState{PublicRevision: 1, Withdrawn: true}) {
		t.Fatalf("Observe = %+v, %v", got, err)
	}
	if _, err := uc.Observe(context.Background(), uuid.Nil); !errors.Is(err, publication.ErrInvalidInput) {
		t.Fatalf("Observe nil route: %v", err)
	}
	if _, err := uc.Observe(context.Background(), uuid.New()); !errors.Is(err, publication.ErrNotFound) {
		t.Fatalf("Observe missing route: %v", err)
	}
	store.failObserve = errInjected
	if _, err := uc.Observe(context.Background(), c.RouteID); !errors.Is(err, publication.ErrStorageFailure) || strings.Contains(err.Error(), "42.880") {
		t.Fatalf("Observe storage failure: %v", err)
	}
}
