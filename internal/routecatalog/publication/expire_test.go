package publication_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// expiringCandidate is a public, unwithdrawn revision whose permission expires
// at the given instant.
func expiringCandidate(at time.Time) publication.Candidate {
	c := publicCandidate()
	c.PermissionExpiresAt = &at
	return c
}

func TestExpireDueRecordsTheExpiryAtTheExactInstantAndRetires(t *testing.T) {
	expiry := promoteTime
	for _, now := range []time.Time{expiry, expiry.Add(time.Hour)} {
		c := expiringCandidate(expiry)
		store, retirer := newFakeStore(c), &fakeRetirer{}

		got, err := publication.NewUseCase(store, retirer, fixedClock(now)).ExpireDue(context.Background(), 10)
		if err != nil {
			t.Fatalf("ExpireDue at %v: %v", now, err)
		}
		want := publication.ExpiryOutcome{RouteID: c.RouteID, RevisionNumber: 2, RecordedNow: true, Retired: true}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("outcomes = %+v, want [%+v]", got, want)
		}
		assertAutomaticExpiry(t, store, expiry, now)
		if len(retirer.calls) != 1 || retirer.calls[0] != (staging.RevisionKey{RouteID: c.RouteID, RevisionNumber: 2}) {
			t.Fatalf("retirements = %+v, want only revision 2", retirer.calls)
		}
	}
}

// assertAutomaticExpiry checks the single committed expiry record: dated at
// the expiry instant, recorded at the pass instant, and never a withdrawal.
func assertAutomaticExpiry(t *testing.T, store *fakeStore, effective, recorded time.Time) {
	t.Helper()
	if len(store.expiries) != 1 {
		t.Fatalf("expiries = %+v, want one", store.expiries)
	}
	e := store.expiries[0]
	if !e.EffectiveAt.Equal(effective) || !e.RecordedAt.Equal(recorded) || len(store.withdrawals) != 0 || store.state().Withdrawn {
		t.Fatalf("expiry = %+v, withdrawals = %+v; want an automatic record dated at expiry, recorded now, with no withdrawal", e, store.withdrawals)
	}
}

func TestExpireDueLeavesARevisionAloneJustBeforeItsExpiry(t *testing.T) {
	c := expiringCandidate(promoteTime)
	store, retirer := newFakeStore(c), &fakeRetirer{}

	got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime.Add(-time.Nanosecond))).ExpireDue(context.Background(), 10)
	if err != nil || len(got) != 0 || len(store.expiries) != 0 || len(retirer.calls) != 0 {
		t.Fatalf("outcomes = %+v, %v; expiries = %+v, retirements = %d; want nothing before expiry", got, err, store.expiries, len(retirer.calls))
	}
}

func TestExpireDueNeverExpiresWhatIsNotDue(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*publication.Candidate)
	}{
		{"no expiry", func(c *publication.Candidate) { c.PermissionExpiresAt = nil }},
		{"future expiry", func(c *publication.Candidate) {
			future := promoteTime.Add(time.Second)
			c.PermissionExpiresAt = &future
		}},
		{"already withdrawn", func(c *publication.Candidate) { c.Withdrawn = true }},
		{"already recorded", func(c *publication.Candidate) { c.Expiry = &publication.Expiry{ID: 5} }},
		{"not the public revision", func(c *publication.Candidate) { c.Published = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := expiringCandidate(promoteTime.Add(-time.Minute))
			tc.mutate(&c)
			store, retirer := newFakeStore(c), &fakeRetirer{}

			got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).ExpireDue(context.Background(), 10)
			if err != nil || len(got) != 0 || len(store.expiries) != 0 || len(retirer.calls) != 0 {
				t.Fatalf("ExpireDue = %+v, %v; expiries %+v, retirements %d; want no effect", got, err, store.expiries, len(retirer.calls))
			}
		})
	}
}

func TestExpireDueRechecksTheRevisionUnderItsLock(t *testing.T) {
	c := expiringCandidate(promoteTime.Add(-time.Minute))
	store, retirer := newFakeStore(c), &fakeRetirer{}
	// The scan found the revision, but a competing withdrawal committed first.
	store.scanStale = true
	store.candidate.Withdrawn = true

	got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).ExpireDue(context.Background(), 10)
	if err != nil || len(got) != 0 || len(store.expiries) != 0 || len(retirer.calls) != 0 {
		t.Fatalf("ExpireDue = %+v, %v; expiries %+v, retirements %d; want the stale candidate skipped", got, err, store.expiries, len(retirer.calls))
	}
}

func TestExpireDueKeepsTheExpiryWhenRetirementFailsAndDoesNotRecordAgain(t *testing.T) {
	c := expiringCandidate(promoteTime.Add(-time.Minute))
	store, retirer := newFakeStore(c), &fakeRetirer{fail: []error{staging.Failure(staging.ErrRetirementPending, errInjected)}}
	uc := publication.NewUseCase(store, retirer, fixedClock(promoteTime))

	got, err := uc.ExpireDue(context.Background(), 10)
	if err != nil || len(got) != 1 || !got[0].RecordedNow || got[0].Retired {
		t.Fatalf("ExpireDue = %+v, %v; want the recorded expiry with pending retirement", got, err)
	}
	assertSafeRetirementPending(t, got[0].Err)

	again, err := uc.ExpireDue(context.Background(), 10)
	if err != nil || len(again) != 0 || len(store.expiries) != 1 || len(retirer.calls) != 1 {
		t.Fatalf("repeat = %+v, %v; expiries %d, retirements %d; want the recorded expiry left to the pending scan", again, err, len(store.expiries), len(retirer.calls))
	}
}

func TestExpireDueFailureBeforeCommitChangesNothingAndNeverRetires(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*fakeStore)
	}{
		{"write fails", func(s *fakeStore) { s.failExpire = errInjected }},
		{"read fails", func(s *fakeStore) { s.failLoad = errInjected }},
		{"lost commit acknowledgement", func(s *fakeStore) { s.loseCommit = errInjected }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := expiringCandidate(promoteTime.Add(-time.Minute))
			store, retirer := newFakeStore(c), &fakeRetirer{}
			tc.mutate(store)

			got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).ExpireDue(context.Background(), 10)
			if err != nil || len(got) != 1 || !errors.Is(got[0].Err, publication.ErrStorageFailure) || strings.Contains(got[0].Err.Error(), "42.880") {
				t.Fatalf("ExpireDue = %+v, %v; want one safe storage failure outcome", got, err)
			}
			if got[0].RecordedNow || len(retirer.calls) != 0 {
				t.Fatalf("outcome = %+v, retirements = %d; want no dependent effect before the commit is proven", got[0], len(retirer.calls))
			}
		})
	}
}

func TestExpireDueRecoversALostCommitAcknowledgementOnTheNextPass(t *testing.T) {
	c := expiringCandidate(promoteTime.Add(-time.Minute))
	store, retirer := newFakeStore(c), &fakeRetirer{}
	store.loseCommit = errInjected
	uc := publication.NewUseCase(store, retirer, fixedClock(promoteTime))
	if _, err := uc.ExpireDue(context.Background(), 10); err != nil {
		t.Fatalf("first pass: %v", err)
	}

	// The commit landed: the scan no longer offers the revision, and the
	// pending retirement belongs to the staging reconciliation.
	again, err := uc.ExpireDue(context.Background(), 10)
	if err != nil || len(again) != 0 || len(store.expiries) != 1 {
		t.Fatalf("second pass = %+v, %v; expiries %d; want the original record untouched", again, err, len(store.expiries))
	}
}

func TestExpireDueReportsAScanFailureSafelyAndRejectsInvalidLimits(t *testing.T) {
	c := expiringCandidate(promoteTime.Add(-time.Minute))
	store := newFakeStore(c)
	store.failScan = errInjected
	uc := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime))

	if _, err := uc.ExpireDue(context.Background(), 10); !errors.Is(err, publication.ErrStorageFailure) || strings.Contains(err.Error(), "42.880") {
		t.Fatalf("ExpireDue with a failing scan = %v, want a safe ErrStorageFailure", err)
	}
	for _, limit := range []int{0, -1, staging.MaxReconcileBatch + 1} {
		if _, err := uc.ExpireDue(context.Background(), limit); !errors.Is(err, publication.ErrInvalidInput) {
			t.Fatalf("ExpireDue(limit %d) = %v, want ErrInvalidInput", limit, err)
		}
	}
}

func TestPublicationOperationsOnAnExpiredRevisionAreCoherent(t *testing.T) {
	c := expiringCandidate(promoteTime.Add(-time.Minute))
	store, retirer := newFakeStore(c), &fakeRetirer{}
	uc := publication.NewUseCase(store, retirer, fixedClock(promoteTime))
	if _, err := uc.ExpireDue(context.Background(), 10); err != nil {
		t.Fatalf("ExpireDue: %v", err)
	}

	// Repeating its publication neither resurrects it nor reports corruption.
	if _, err := uc.Promote(context.Background(), promoteInput(c, "editora")); !errors.Is(err, publication.ErrPermissionExpired) {
		t.Fatalf("Promote of an expired public revision = %v, want ErrPermissionExpired", err)
	}
	// An explicit withdrawal still records the editorial decision.
	if _, err := uc.Withdraw(context.Background(), withdrawInput(c)); err != nil {
		t.Fatalf("Withdraw after expiry: %v", err)
	}
}

// cancellingRetirer cancels the pass after a completed retirement.
type cancellingRetirer struct{ cancel context.CancelFunc }

func (r cancellingRetirer) RetireReleased(context.Context, staging.RevisionKey) (bool, error) {
	r.cancel()
	return true, nil
}

func TestExpireDueReturnsCancellationAfterTheLastCompletedRevision(t *testing.T) {
	c := expiringCandidate(promoteTime)
	store := newFakeStore(c)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got, err := publication.NewUseCase(store, cancellingRetirer{cancel}, fixedClock(promoteTime)).ExpireDue(ctx, 1)
	if !errors.Is(err, context.Canceled) || len(got) != 1 || !got[0].RecordedNow || !got[0].Retired {
		t.Fatalf("outcomes=%+v error=%v; want completed work and cancellation", got, err)
	}
}
