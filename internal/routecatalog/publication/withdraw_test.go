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

// publicCandidate returns revision 2 of a route, published by decision 9 and
// not withdrawn, whose ready staging holds three confirmed references.
func publicCandidate() publication.Candidate {
	c := stagedCandidate(3)
	c.Published = true
	c.Decision = &publication.Decision{ID: 9, Actor: "editora", DecidedAt: promoteTime.Add(-time.Hour)}
	c.Current = &publication.PublicRevision{ID: c.ID, Number: c.Number}
	return c
}

func withdrawInput(c publication.Candidate) publication.WithdrawInput {
	return publication.WithdrawInput{RouteID: c.RouteID, RevisionNumber: c.Number, Actor: "editora", Reason: "permiso retirado por la autoria"}
}

func TestWithdrawHidesTheRouteAndRetiresItsReferences(t *testing.T) {
	c := publicCandidate()
	store, retirer := newFakeStore(c), &fakeRetirer{}

	got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Withdraw(context.Background(), withdrawInput(c))
	if err != nil {
		t.Fatalf("Withdraw: %v", err)
	}

	want := publication.WithdrawResult{
		RouteID: c.RouteID, RevisionNumber: 2, Retired: true,
		Decision: publication.Decision{ID: 1, Actor: "editora", DecidedAt: promoteTime},
	}
	if got != want {
		t.Fatalf("result = %+v, want %+v", got, want)
	}
	if state := store.state(); state != (publication.RouteState{PublicRevision: 2, Withdrawn: true}) {
		t.Fatalf("state = %+v, want the public pointer kept and the route withdrawn", state)
	}
	if len(store.decisions) != 0 || len(store.withdrawals) != 1 || store.withdrawalReasons[0] != "permiso retirado por la autoria" {
		t.Fatalf("publication decisions = %+v, withdrawals = %+v, reasons = %q", store.decisions, store.withdrawals, store.withdrawalReasons)
	}
	if len(retirer.calls) != 1 || retirer.calls[0] != (staging.RevisionKey{RouteID: c.RouteID, RevisionNumber: 2}) {
		t.Fatalf("retirements = %+v, want only revision 2", retirer.calls)
	}
}

func TestWithdrawKeepsTheWithdrawalWhenRetirementFailsAndResumesOnRepeat(t *testing.T) {
	c := publicCandidate()
	store, retirer := newFakeStore(c), &fakeRetirer{fail: []error{staging.Failure(staging.ErrRetirementPending, errInjected)}}

	got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Withdraw(context.Background(), withdrawInput(c))
	assertSafeRetirementPending(t, err)
	if got.Decision.ID != 1 || got.Retired || !store.state().Withdrawn {
		t.Fatalf("result = %+v, state = %+v; want the committed withdrawal with pending retirement", got, store.state())
	}

	// A repeat by another actor with another reason and instant returns the
	// original decision and resumes only the pending retirement.
	again := publication.WithdrawInput{RouteID: c.RouteID, RevisionNumber: 2, Actor: "revisor", Reason: "otro motivo"}
	repeat, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime.Add(time.Hour))).Withdraw(context.Background(), again)
	if err != nil || repeat.Decision != got.Decision || !repeat.Retired {
		t.Fatalf("repeat = %+v, %v; want the original decision with retirement complete", repeat, err)
	}
	assertAttempts(t, store, retirer, 0, 2)
	if len(store.withdrawals) != 1 {
		t.Fatalf("withdrawals = %+v, want one", store.withdrawals)
	}
}

func TestWithdrawOfACompletedWithdrawalMakesNoFurtherAttempt(t *testing.T) {
	c := publicCandidate()
	store, retirer := newFakeStore(c), &fakeRetirer{}
	uc := publication.NewUseCase(store, retirer, fixedClock(promoteTime))
	first, err := uc.Withdraw(context.Background(), withdrawInput(c))
	if err != nil {
		t.Fatalf("Withdraw: %v", err)
	}

	// The real retirer persists completion; reflect it because this stub only
	// returns the retirement result.
	store.candidate.Current.Retirement = staging.RetirementRetired
	got, err := uc.Withdraw(context.Background(), withdrawInput(c))
	if err != nil || got.Decision != first.Decision || !got.Retired || len(retirer.calls) != 1 || len(store.withdrawals) != 1 {
		t.Fatalf("repeat = %+v, %v; attempts = %d, withdrawals = %d", got, err, len(retirer.calls), len(store.withdrawals))
	}
}

func TestWithdrawAcceptsAnExpiredPermission(t *testing.T) {
	c := publicCandidate()
	expired := promoteTime.Add(-time.Minute)
	c.PermissionExpiresAt = &expired
	store := newFakeStore(c)

	if _, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Withdraw(context.Background(), withdrawInput(c)); err != nil {
		t.Fatalf("Withdraw of an expired revision: %v", err)
	}
}

func TestWithdrawRefusesWhatItCannotWithdraw(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*publication.Candidate)
		want   error
	}{
		{"revision never public", func(c *publication.Candidate) { c.Published, c.Decision, c.Current = false, nil, nil }, publication.ErrWrongState},
		{"revision replaced by a newer one", func(c *publication.Candidate) {
			c.Published, c.Current = false, &publication.PublicRevision{ID: 50, Number: 3}
		}, publication.ErrConflict},
		{"public pointer without decision", func(c *publication.Candidate) { c.Decision = nil }, publication.ErrCorruptData},
		{"withdrawn without its decision", func(c *publication.Candidate) { c.Withdrawn = true }, publication.ErrCorruptData},
		{"staging not ready", func(c *publication.Candidate) { c.Staging.Status = staging.StatusClosed }, publication.ErrCorruptData},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := publicCandidate()
			tc.mutate(&c)
			store, retirer := newFakeStore(c), &fakeRetirer{}
			before := store.state()

			_, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Withdraw(context.Background(), withdrawInput(c))
			if !errors.Is(err, tc.want) || store.state() != before || len(store.withdrawals) != 0 || len(retirer.calls) != 0 {
				t.Fatalf("Withdraw = %v; state %+v, withdrawals %+v, retirements %d; want %v", err, store.state(), store.withdrawals, len(retirer.calls), tc.want)
			}
		})
	}
}

func TestWithdrawRejectsInvalidInputAndMissingRevisions(t *testing.T) {
	c := publicCandidate()
	for _, tc := range []struct {
		name   string
		mutate func(*publication.WithdrawInput, *fakeStore)
		want   error
	}{
		{"nil route", func(in *publication.WithdrawInput, _ *fakeStore) { in.RouteID = [16]byte{} }, publication.ErrInvalidInput},
		{"zero revision", func(in *publication.WithdrawInput, _ *fakeStore) { in.RevisionNumber = 0 }, publication.ErrInvalidInput},
		{"blank actor", func(in *publication.WithdrawInput, _ *fakeStore) { in.Actor = " " }, publication.ErrInvalidInput},
		{"blank reason", func(in *publication.WithdrawInput, _ *fakeStore) { in.Reason = "\t" }, publication.ErrInvalidInput},
		{"missing revision", func(_ *publication.WithdrawInput, s *fakeStore) { s.missing = true }, publication.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, retirer := newFakeStore(c), &fakeRetirer{}
			in := withdrawInput(c)
			tc.mutate(&in, store)

			_, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Withdraw(context.Background(), in)
			if !errors.Is(err, tc.want) || store.state().Withdrawn || len(retirer.calls) != 0 {
				t.Fatalf("Withdraw = %v, want %v with nothing changed", err, tc.want)
			}
		})
	}
}

func TestWithdrawFailureBeforeCommitChangesNothingAndNeverRetires(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*fakeStore)
		want   error
	}{
		{"write fails", func(s *fakeStore) { s.failWithdraw = errInjected }, publication.ErrStorageFailure},
		{"competing change", func(s *fakeStore) { s.failWithdraw = publication.ErrConflict }, publication.ErrConflict},
		{"read fails", func(s *fakeStore) { s.failLoad = errInjected }, publication.ErrStorageFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := publicCandidate()
			store, retirer := newFakeStore(c), &fakeRetirer{}
			tc.mutate(store)

			_, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Withdraw(context.Background(), withdrawInput(c))
			if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "42.880") {
				t.Fatalf("Withdraw = %v, want a safe %v", err, tc.want)
			}
			if store.state() != (publication.RouteState{PublicRevision: 2}) || store.candidate.Current.Retirement != "" || len(store.withdrawals) != 0 || len(retirer.calls) != 0 {
				t.Fatalf("failure changed the publication: state %+v, current %+v, retirements %d", store.state(), store.candidate.Current, len(retirer.calls))
			}
		})
	}
}

func TestWithdrawRecoversALostCommitAcknowledgement(t *testing.T) {
	c := publicCandidate()
	store, retirer := newFakeStore(c), &fakeRetirer{}
	store.loseCommit = errInjected
	in := withdrawInput(c)

	if _, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime)).Withdraw(context.Background(), in); !errors.Is(err, publication.ErrStorageFailure) {
		t.Fatalf("Withdraw with a lost acknowledgement: %v, want ErrStorageFailure", err)
	}
	if len(retirer.calls) != 0 {
		t.Fatal("retirement ran before the withdrawal was proven committed")
	}
	got, err := publication.NewUseCase(store, retirer, fixedClock(promoteTime.Add(time.Minute))).Withdraw(context.Background(), in)
	if err != nil || got.Decision.ID != 1 || !got.Decision.DecidedAt.Equal(promoteTime) || len(store.withdrawals) != 1 || len(retirer.calls) != 1 {
		t.Fatalf("repeat = %+v, %v; withdrawals %+v, retirements %d", got, err, store.withdrawals, len(retirer.calls))
	}
}
