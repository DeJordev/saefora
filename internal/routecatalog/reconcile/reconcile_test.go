package reconcile_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/reconcile"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

var errInjected = errors.New("injected failure at 42.880,-8.545")

type fakeExpirer struct {
	outcomes []publication.ExpiryOutcome
	err      error
	limits   []int
	at       time.Time
}

func (f *fakeExpirer) ExpireDueAt(_ context.Context, at time.Time, limit int) ([]publication.ExpiryOutcome, error) {
	f.at = at
	f.limits = append(f.limits, limit)
	return f.outcomes, f.err
}

type fakeStager struct {
	report  staging.ReconcileReport
	err     error
	limits  []int
	skipped [][]staging.RevisionKey
	at      time.Time
}

func (f *fakeStager) ReconcileAt(_ context.Context, at time.Time, limit int, skip ...staging.RevisionKey) (staging.ReconcileReport, error) {
	f.at = at
	f.limits = append(f.limits, limit)
	f.skipped = append(f.skipped, skip)
	return f.report, f.err
}

func expiry(n int, recorded, retired bool, err error) publication.ExpiryOutcome {
	return publication.ExpiryOutcome{RouteID: uuid.New(), RevisionNumber: n, RecordedNow: recorded, Retired: retired, Err: err}
}

func TestRunSharesOneBudgetAndNeverRevisitsAnExpiredRevision(t *testing.T) {
	public := []publication.ExpiryOutcome{expiry(1, true, true, nil), expiry(2, true, false, publication.Failure(publication.ErrRetirementPending, errInjected))}
	expirer := &fakeExpirer{outcomes: public}
	stager := &fakeStager{report: staging.ReconcileReport{Outcomes: []staging.ReconcileOutcome{
		{RouteID: uuid.New(), RevisionNumber: 1, Closure: staging.ClosurePermissionExpired, ClosedNow: true, Retired: true},
	}}}

	report, err := reconcile.NewUseCase(expirer, stager).Run(context.Background(), 3)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !slices.Equal(expirer.limits, []int{3}) || !slices.Equal(stager.limits, []int{1}) {
		t.Fatalf("limits = %v and %v, want the public scan to spend part of 3 and staging only the remainder", expirer.limits, stager.limits)
	}
	wantSkip := []staging.RevisionKey{
		{RouteID: public[0].RouteID, RevisionNumber: 1},
		{RouteID: public[1].RouteID, RevisionNumber: 2},
	}
	if !slices.Equal(stager.skipped[0], wantSkip) {
		t.Fatalf("skipped = %+v, want the revisions the public expiry already processed", stager.skipped[0])
	}
	if len(report.Outcomes) != 3 {
		t.Fatalf("outcomes = %+v, want three", report.Outcomes)
	}
}

func TestRunDoesNotCallStagingWhenPublicExpiryUsesTheWholeBudget(t *testing.T) {
	expirer := &fakeExpirer{outcomes: []publication.ExpiryOutcome{expiry(1, true, true, nil)}}
	stager := &fakeStager{}

	report, err := reconcile.NewUseCase(expirer, stager).Run(context.Background(), 1)
	if err != nil || len(report.Outcomes) != 1 || len(stager.limits) != 0 {
		t.Fatalf("Run = %+v, %v; staging calls %v; want the capped pass to stop after the budget", report, err, stager.limits)
	}
}

func TestRunClassifiesEveryCategoryAndCountsOutcomes(t *testing.T) {
	cancelledID, releasedID, privateID := uuid.New(), uuid.New(), uuid.New()
	expirer := &fakeExpirer{outcomes: []publication.ExpiryOutcome{
		expiry(1, true, true, nil),
		expiry(2, true, false, publication.Failure(publication.ErrRetirementPending, errInjected)),
		expiry(3, false, false, publication.Failure(publication.ErrStorageFailure, errInjected)),
	}}
	stager := &fakeStager{report: staging.ReconcileReport{Outcomes: []staging.ReconcileOutcome{
		{RouteID: privateID, RevisionNumber: 1, Closure: staging.ClosurePermissionExpired, ClosedNow: true, Retired: true},
		{RouteID: cancelledID, RevisionNumber: 1, Closure: staging.ClosureCancelled, Retired: true},
		{RouteID: releasedID, RevisionNumber: 4, Released: true, Err: staging.Failure(staging.ErrRetirementPending, errInjected)},
	}}}

	report, err := reconcile.NewUseCase(expirer, stager).Run(context.Background(), 10)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	var categories []reconcile.Category
	for _, out := range report.Outcomes {
		categories = append(categories, out.Category)
		if out.Err != nil && strings.Contains(out.Err.Error(), "42.880") {
			t.Fatalf("outcome error %q leaks its cause", out.Err)
		}
	}
	wantCategories := []reconcile.Category{
		reconcile.PublicExpiry, reconcile.PublicExpiry, reconcile.PublicExpiry,
		reconcile.PrivateExpiry, reconcile.Cancelled, reconcile.Released,
	}
	if !slices.Equal(categories, wantCategories) {
		t.Fatalf("categories = %v, want %v", categories, wantCategories)
	}
	want := reconcile.Counts{Processed: 6, ExpiriesRecorded: 3, Retired: 3, Pending: 2, Failed: 1}
	if got := report.Counts(); got != want {
		t.Fatalf("counts = %+v, want %+v", got, want)
	}
	if !report.Unresolved() {
		t.Fatal("a report with failures and pending retirements must be unresolved")
	}
	problems := []reconcile.Problem{reconcile.NoProblem, reconcile.RetirementPending, reconcile.StorageFailure}
	for i, p := range problems {
		if report.Outcomes[i].Problem != p {
			t.Errorf("outcome %d problem = %q, want %q", i, report.Outcomes[i].Problem, p)
		}
	}
}

func TestRunOfAResolvedPassIsNotUnresolved(t *testing.T) {
	expirer := &fakeExpirer{outcomes: []publication.ExpiryOutcome{expiry(1, true, true, nil)}}
	report, err := reconcile.NewUseCase(expirer, &fakeStager{}).Run(context.Background(), 10)
	if err != nil || report.Unresolved() {
		t.Fatalf("Run = %+v, %v; want a resolved pass", report, err)
	}
	empty, err := reconcile.NewUseCase(&fakeExpirer{}, &fakeStager{}).Run(context.Background(), 10)
	if err != nil || len(empty.Outcomes) != 0 || empty.Unresolved() {
		t.Fatalf("empty Run = %+v, %v; want an empty resolved pass", empty, err)
	}
}

func TestRunStopsOnAScanFailureAndKeepsWhatWasRecorded(t *testing.T) {
	t.Run("public scan", func(t *testing.T) {
		expirer := &fakeExpirer{err: publication.Failure(publication.ErrStorageFailure, errInjected)}
		stager := &fakeStager{}
		report, err := reconcile.NewUseCase(expirer, stager).Run(context.Background(), 10)
		if !errors.Is(err, reconcile.ErrStorageFailure) || strings.Contains(err.Error(), "42.880") || len(stager.limits) != 0 || len(report.Outcomes) != 0 {
			t.Fatalf("Run = %+v, %v; staging calls %v; want a safe storage failure before any staging work", report, err, stager.limits)
		}
	})
	t.Run("staging scan after recorded expiry", func(t *testing.T) {
		expirer := &fakeExpirer{outcomes: []publication.ExpiryOutcome{expiry(1, true, true, nil)}}
		stager := &fakeStager{err: staging.Failure(staging.ErrStorageFailure, errInjected)}
		report, err := reconcile.NewUseCase(expirer, stager).Run(context.Background(), 10)
		if !errors.Is(err, reconcile.ErrStorageFailure) || strings.Contains(err.Error(), "42.880") || len(report.Outcomes) != 1 {
			t.Fatalf("Run = %+v, %v; want the recorded outcome kept with a safe storage failure", report, err)
		}
	})
	t.Run("cancelled context", func(t *testing.T) {
		expirer := &fakeExpirer{outcomes: []publication.ExpiryOutcome{expiry(1, true, true, nil)}, err: publication.Failure(publication.ErrStorageFailure, context.Canceled)}
		report, err := reconcile.NewUseCase(expirer, &fakeStager{}).Run(context.Background(), 10)
		if !errors.Is(err, reconcile.ErrStorageFailure) || len(report.Outcomes) != 1 {
			t.Fatalf("Run = %+v, %v; want the processed outcome kept and the pass stopped", report, err)
		}
	})
}

func TestRunRejectsALimitOutsideTheBound(t *testing.T) {
	for _, limit := range []int{0, -1, staging.MaxReconcileBatch + 1} {
		expirer := &fakeExpirer{}
		if _, err := reconcile.NewUseCase(expirer, &fakeStager{}).Run(context.Background(), limit); !errors.Is(err, reconcile.ErrInvalidInput) || len(expirer.limits) != 0 {
			t.Errorf("limit %d: %v, want ErrInvalidInput before any work", limit, err)
		}
	}
}

func TestRunUsesOneEvaluationInstantAcrossBothPhases(t *testing.T) {
	initial := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	ticks := 0
	clock := func() time.Time { ticks++; return initial.Add(time.Duration(ticks-1) * time.Hour) }
	expirer, stager := &fakeExpirer{}, &fakeStager{}
	_, err := reconcile.NewUseCase(expirer, stager, clock).Run(context.Background(), 10)
	if err != nil || ticks != 1 || !expirer.at.Equal(initial) || !stager.at.Equal(initial) {
		t.Fatalf("error=%v ticks=%d public=%v private=%v; want the initial instant for both", err, ticks, expirer.at, stager.at)
	}
}
