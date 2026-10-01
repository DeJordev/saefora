//go:build integration

package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/reconcile"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// reconciler returns the combined pass over a registry at the instant.
func (f stagingFixture) reconciler(at time.Time, registry staging.Registry) *reconcile.UseCase {
	clock := func() time.Time { return at }
	targets := staging.NewUseCase(f.store, registry, clock)
	return reconcile.NewUseCase(f.store, publication.NewUseCase(f.store, targets, clock), targets, clock)
}

// reconciledRevision returns routeID's outcome for the revision number from a
// pass that may also hold other routes' work found in the shared database.
func reconciledRevision(report reconcile.Report, routeID uuid.UUID, number int) (reconcile.Outcome, bool) {
	for _, out := range report.Outcomes {
		if out.RouteID == routeID && out.RevisionNumber == number {
			return out, true
		}
	}
	return reconcile.Outcome{}, false
}

// alwaysFailingRegistry never deactivates the reference named failKey.
type alwaysFailingRegistry struct {
	staging.Registry
	failKey string
}

func (r alwaysFailingRegistry) Deactivate(ctx context.Context, capability, reference string) (forecast.TargetReference, error) {
	if reference == r.failKey {
		return forecast.TargetReference{}, errors.New("injected permanent deactivation failure")
	}
	return r.Registry.Deactivate(ctx, capability, reference)
}

// seedPendingRetirements leaves a cancelled private staging and a withdrawn
// public revision whose retirement failed mid-way and is still pending.
func (f stagingFixture) seedPendingRetirements(t *testing.T, at time.Time) (cancelled, withdrawn uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	cancelled = f.importApprovedExpiryTrack(t, 17)
	f.stage(t, cancelled, 1)
	outage := &faultingRegistry{Registry: f.registry, failKey: staging.SourceReference(cancelled, 1, 1)}
	if _, err := staging.NewUseCase(f.store, outage, func() time.Time { return at }).Cancel(ctx, cancelRevision(cancelled, 1)); !errors.Is(err, staging.ErrRetirementPending) {
		t.Fatalf("Cancel during outage: %v", err)
	}
	withdrawn = f.importApprovedExpiryTrack(t, 18)
	f.publishFirst(t, withdrawn)
	if _, err := f.outageWithdrawer(at, staging.SourceReference(withdrawn, 1, 2)).Withdraw(ctx, withdrawal(withdrawn, 1)); !errors.Is(err, publication.ErrRetirementPending) {
		t.Fatalf("Withdraw during outage: %v", err)
	}
	return cancelled, withdrawn
}

// assertCategoryRetired checks that the pass retired revision 1 of route
// under the category, recording its expiry only when recorded is true.
func assertCategoryRetired(t *testing.T, f stagingFixture, report reconcile.Report, route uuid.UUID, category reconcile.Category, recorded bool) {
	t.Helper()
	out, found := reconciledRevision(report, route, 1)
	if !found || out.Category != category || out.ExpiryRecorded != recorded || !out.Retired || out.Err != nil {
		t.Errorf("route %s: outcome %+v (found %v), want %s recorded=%v retired", route, out, found, category, recorded)
	}
	assertKeysInactive(t, f.pool, route, 1, 3)
}

func TestRouteCatalogReconcile_OnePassCoversEveryCategoryThenConverges(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	publicRoute := f.publishExpiring(t, 15, expires)
	privateRoute := f.importExpiringWithdrawalTrack(t, 16, expires)
	f.stage(t, privateRoute, 1)

	at := expires.Add(time.Minute)
	cancelled, withdrawn := f.seedPendingRetirements(t, at)

	report, err := f.reconciler(at, f.registry).Run(ctx, reconcile.MaxBatch)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	assertCategoryRetired(t, f, report, publicRoute, reconcile.PublicExpiry, true)
	assertCategoryRetired(t, f, report, privateRoute, reconcile.PrivateExpiry, true)
	assertCategoryRetired(t, f, report, cancelled, reconcile.Cancelled, false)
	assertCategoryRetired(t, f, report, withdrawn, reconcile.Released, false)
	assertStagingClosure(t, f.pool, publicRoute, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
	assertStagingClosure(t, f.pool, privateRoute, 1, stagingClosure{status: "closed", kind: "permission_expired", retirement: "retired", attempts: 1, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
	f.assertObserved(t, publicRoute, publication.RouteState{PublicRevision: 1})
	f.assertObserved(t, withdrawn, publication.RouteState{PublicRevision: 1, Withdrawn: true})

	// A successful repetition has no further effect on these revisions.
	again, err := f.reconciler(at.Add(time.Hour), f.registry).Run(ctx, reconcile.MaxBatch)
	if err != nil {
		t.Fatalf("repeat Run: %v", err)
	}
	for _, route := range []uuid.UUID{publicRoute, privateRoute, cancelled, withdrawn} {
		if _, found := reconciledRevision(again, route, 1); found {
			t.Errorf("route %s was processed again", route)
		}
	}
	if rows := expiryRows(t, f.pool, publicRoute); len(rows) != 1 {
		t.Fatalf("expiries = %+v, want the single original record", rows)
	}
}

// assertPendingAfterExpiry checks that the pass recorded the public expiry of
// revision 1 while its retirement stayed pending.
func assertPendingAfterExpiry(t *testing.T, report reconcile.Report, routeID uuid.UUID) {
	t.Helper()
	out, found := reconciledRevision(report, routeID, 1)
	if !found || !out.ExpiryRecorded || out.Retired || out.Problem != reconcile.RetirementPending || out.Category != reconcile.PublicExpiry {
		t.Fatalf("outcome = %+v (found %v), want the expiry recorded with pending retirement", out, found)
	}
}

func TestRouteCatalogReconcile_APublicExpiryWithFailedRetirementResumesOnlyUnfinishedReferences(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.publishExpiring(t, 19, expires)
	at := expires.Add(time.Minute)
	outage := &faultingRegistry{Registry: f.registry, failKey: staging.SourceReference(routeID, 1, 1)}

	first, err := f.reconciler(at, outage).Run(ctx, reconcile.MaxBatch)
	if err != nil {
		t.Fatalf("Run during outage: %v", err)
	}
	assertPendingAfterExpiry(t, first, routeID)
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "pending", attempts: 1, outcomes: []string{"deactivated", "", "deactivated"}})
	if eligibleRevision(t, f.pool, routeID, at) != 0 {
		t.Fatal("route stayed eligible while retirement was pending")
	}

	second, err := f.reconciler(at.Add(time.Minute), f.registry).Run(ctx, reconcile.MaxBatch)
	if err != nil {
		t.Fatalf("Run after the outage: %v", err)
	}
	assertCategoryRetired(t, f, second, routeID, reconcile.Released, false)
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 2, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
	if rows := expiryRows(t, f.pool, routeID); len(rows) != 1 || !rows[0].recorded.Equal(at) {
		t.Fatalf("expiries = %+v, want the original record at %v", rows, at)
	}
}

func TestRouteCatalogReconcile_ASharedReferenceStaysActiveForAnUnrelatedOwner(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.publishExpiring(t, 20, expires)
	// A private revision 2 registers the same coordinates under its own references.
	deriveApprovedRevision2(t, f, routeID)
	clearPermissionExpiry(t, f.pool, routeID, 2)
	f.stage(t, routeID, 2)

	if _, err := f.reconciler(expires.Add(time.Minute), f.registry).Run(ctx, reconcile.MaxBatch); err != nil {
		t.Fatalf("Run: %v", err)
	}

	assertKeysInactive(t, f.pool, routeID, 1, 3)
	assertKeysRegistered(t, f.pool, routeID, 2, 3)
}

func TestRouteCatalogReconcile_AFailingRevisionDoesNotStarveHealthyOnes(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	at := expires.Add(time.Minute)
	failing := f.importApprovedExpiryTrack(t, 21)
	healthy := f.importApprovedExpiryTrack(t, 22)
	for _, route := range []uuid.UUID{failing, healthy} {
		f.stage(t, route, 1)
		if _, err := f.useCase(at).Cancel(ctx, cancelRevision(route, 1)); err != nil {
			t.Fatalf("Cancel: %v", err)
		}
	}
	for _, route := range []uuid.UUID{failing, healthy} {
		makeRetirementPending(t, f, route)
	}
	registry := alwaysFailingRegistry{Registry: f.registry, failKey: staging.SourceReference(failing, 1, 0)}

	// A budget of one revision per pass: the failing revision is attempted and
	// then yields to never-attempted work until the healthy one is retired.
	for pass := 0; pass < 50; pass++ {
		if readStagingClosure(t, f.pool, healthy, 1).retirement == "retired" {
			break
		}
		if _, err := f.reconciler(at, registry).Run(ctx, 1); err != nil {
			t.Fatalf("Run %d: %v", pass, err)
		}
	}
	if got := readStagingClosure(t, f.pool, healthy, 1); got.retirement != "retired" {
		t.Fatalf("healthy revision = %+v, want it retired despite the failing one", got)
	}
	if got := readStagingClosure(t, f.pool, failing, 1); got.retirement != "pending" || got.attempts > 1 {
		t.Fatalf("failing revision = %+v, want pending after at most one attempt before the healthy one", got)
	}
}

func TestRouteCatalogReconcile_ABudgetOfOneBoundsWorkAcrossCategories(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	f.publishExpiring(t, 23, expires)
	f.publishExpiring(t, 24, expires)
	at := expires.Add(time.Minute)

	report, err := f.reconciler(at, f.registry).Run(ctx, 1)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.Outcomes) != 1 || report.Counts().Processed != 1 {
		t.Fatalf("outcomes = %+v, want exactly one revision for a budget of one", report.Outcomes)
	}
}

func TestRouteCatalogReconcile_ReplacementAndExpiryRaceNeverWithdrawTheNewRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.publishExpiring(t, 25, expires)
	deriveApprovedRevision2(t, f, routeID)
	clearPermissionExpiry(t, f.pool, routeID, 2)
	f.stage(t, routeID, 2)
	at := expires.Add(time.Minute)

	var wg sync.WaitGroup
	var replaceErr, reconcileErr error
	start := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, replaceErr = f.publisher(at).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1}))
	}()
	go func() {
		defer wg.Done()
		<-start
		_, reconcileErr = f.reconciler(at, f.registry).Run(ctx, reconcile.MaxBatch)
	}()
	close(start)
	wg.Wait()

	// Promotion at `at` may itself find revision 2 fine; revision 1's expiry is
	// irrelevant to it.
	if replaceErr != nil || reconcileErr != nil {
		t.Fatalf("Promote = %v, Run = %v", replaceErr, reconcileErr)
	}
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 2})
	if eligibleRevision(t, f.pool, routeID, at) != 2 {
		t.Fatal("the newer revision is not the eligible public revision")
	}
	if w := withdrawalRows(t, f.pool, routeID); len(w) != 0 {
		t.Fatalf("withdrawals = %+v, want none", w)
	}
	if rows := expiryRows(t, f.pool, routeID); len(rows) > 1 {
		t.Fatalf("expiries = %+v, want at most one for the replaced revision", rows)
	}
	assertKeysRegistered(t, f.pool, routeID, 2, 3)
	assertKeysInactive(t, f.pool, routeID, 1, 3)
}

// makeRetirementPending returns a retired revision 1 to never-attempted
// pending retirement, as a closure whose deactivation never succeeded.
func makeRetirementPending(t *testing.T, f stagingFixture, route uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `
		UPDATE route_target_references SET retirement_outcome = NULL, retired_at = NULL
		WHERE route_revision_id = (SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = 1)`, route); err != nil {
		t.Fatalf("reset outcomes: %v", err)
	}
	if _, err := f.pool.Exec(ctx, `
		UPDATE route_target_stagings SET retirement_status = 'pending', retired_at = NULL, retirement_attempts = 0, last_retirement_attempt_at = NULL
		WHERE route_revision_id = (SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = 1)`, route); err != nil {
		t.Fatalf("reset staging: %v", err)
	}
}
