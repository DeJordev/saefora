//go:build integration

package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// importExpiringApproved approves slot's route with a permission that ends at
// expires and schedules cleanup of its forecast references.
func (f stagingFixture) importExpiringApproved(t *testing.T, slot int, expires time.Time) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, reviewInteriorGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	edit := drafts.EditInput{RouteID: imported.RouteID, RevisionNumber: 1, PermissionExpiresAt: drafts.Set(expires)}
	if _, err := f.drafts.Edit(context.Background(), edit); err != nil {
		t.Fatalf("set permission expiry: %v", err)
	}
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

// outcomeFor returns routeID's revision 1 outcome from a report that may also
// hold other routes' work found in the shared database.
func outcomeFor(t *testing.T, report staging.ReconcileReport, routeID uuid.UUID) staging.ReconcileOutcome {
	t.Helper()
	for _, out := range report.Outcomes {
		if out.RouteID == routeID && out.RevisionNumber == 1 {
			return out
		}
	}
	t.Fatalf("report %+v has no outcome for route %s", report.Outcomes, routeID)
	return staging.ReconcileOutcome{}
}

func closedAt(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) time.Time {
	t.Helper()
	var at time.Time
	err := pool.QueryRow(context.Background(), `
		SELECT s.closed_at FROM route_target_stagings s JOIN route_revisions r ON r.id = s.route_revision_id
		WHERE r.route_id = $1 AND r.revision_number = 1`, routeID).Scan(&at)
	if err != nil {
		t.Fatalf("read closure time: %v", err)
	}
	return at
}

func TestRouteCatalogStaging_ReconcileClosesExpiredPrivateStagingAndRetries(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Microsecond)
	private := f.importExpiringApproved(t, 28, expires)
	public := f.importExpiringApproved(t, 29, expires)
	f.stageAll(t, expires.Add(-time.Hour), private, public)
	mustExec(t, f.pool, `
		UPDATE routes SET current_public_revision_id =
			(SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = 1)
		WHERE id = $1`, public)
	after := expires.Add(time.Minute)
	outage := &faultingRegistry{Registry: f.registry, failKey: staging.SourceReference(private, 1, 0)}

	first, err := staging.NewUseCase(f.store, outage, func() time.Time { return after }).Reconcile(ctx, staging.MaxReconcileBatch)
	if err != nil {
		t.Fatalf("reconcile during outage: %v", err)
	}

	if out := outcomeFor(t, first, private); !out.ClosedNow || out.Retired || !errors.Is(out.Err, staging.ErrRetirementPending) {
		t.Fatalf("private outcome = %+v, want closed with retirement pending", out)
	}
	assertStagingClosure(t, f.pool, private, 1, stagingClosure{
		status: "closed", kind: "permission_expired", retirement: "pending", attempts: 1,
		outcomes: []string{"", "deactivated", "deactivated"},
	})
	if at := closedAt(t, f.pool, private); !at.Equal(expires) {
		t.Errorf("closed at %s, want the expiry instant %s", at, expires)
	}

	second, err := f.useCase(after).Reconcile(ctx, staging.MaxReconcileBatch)
	if err != nil {
		t.Fatalf("retry reconcile: %v", err)
	}
	if out := outcomeFor(t, second, private); out.ClosedNow || !out.Retired || out.Err != nil {
		t.Fatalf("retried outcome = %+v, want retired", out)
	}
	assertKeysInactive(t, f.pool, private, 1, 3)
	assertPublishedStagingUntouched(t, f.pool, public, first, second)
}

func (f stagingFixture) stageAll(t *testing.T, at time.Time, routeIDs ...uuid.UUID) {
	t.Helper()
	uc := f.useCase(at)
	for _, routeID := range routeIDs {
		if _, err := uc.Stage(context.Background(), staging.StageInput{RouteID: routeID, RevisionNumber: 1}); err != nil {
			t.Fatalf("stage route %s: %v", routeID, err)
		}
	}
}

// assertPublishedStagingUntouched proves that no reconciliation processed the
// published revision and that its staging and references stayed intact.
func assertPublishedStagingUntouched(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, reports ...staging.ReconcileReport) {
	t.Helper()
	for _, report := range reports {
		for _, out := range report.Outcomes {
			if out.RouteID == routeID {
				t.Fatalf("reconciliation touched the published revision: %+v", out)
			}
		}
	}
	if status := stagingStatus(t, pool, routeID, 1); status != "ready" {
		t.Fatalf("published staging status = %s, want untouched ready", status)
	}
	for i := 0; i < 3; i++ {
		if refs := registryReferences(t, pool, staging.SourceReference(routeID, 1, i)); len(refs) != 1 || !refs[0].active {
			t.Fatalf("published reference %d = %+v, want active", i, refs)
		}
	}
}

// blockingRegistry holds the first Register in flight until released.
type blockingRegistry struct {
	staging.Registry
	inFlight, release chan struct{}
	once              sync.Once
}

func (r *blockingRegistry) Register(ctx context.Context, capability, reference string, point forecast.Point) (forecast.TargetReference, error) {
	r.once.Do(func() {
		close(r.inFlight)
		<-r.release
	})
	return r.Registry.Register(ctx, capability, reference, point)
}

// waitForBlockedAdvisoryLock waits until some session waits for an advisory
// lock, proving the concurrent operation is queued behind the staging.
func waitForBlockedAdvisoryLock(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`).Scan(&waiting); err != nil {
			t.Fatalf("read advisory locks: %v", err)
		}
		if waiting > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("cancellation never waited for the staging lock")
}

func TestRouteCatalogStaging_CancellationWaitsForInFlightStaging(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 30)
	now := time.Now()
	blocking := &blockingRegistry{Registry: f.registry, inFlight: make(chan struct{}), release: make(chan struct{})}
	staged := make(chan error, 1)
	go func() {
		_, err := staging.NewUseCase(f.store, blocking, func() time.Time { return now }).Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1})
		staged <- err
	}()
	<-blocking.inFlight
	cancelled := make(chan error, 1)
	go func() {
		_, err := f.useCase(now).Cancel(ctx, cancelRevision(routeID, 1))
		cancelled <- err
	}()

	waitForBlockedAdvisoryLock(t, f.pool)
	close(blocking.release)

	if err := <-staged; err != nil {
		t.Fatalf("in-flight stage: %v", err)
	}
	if err := <-cancelled; err != nil {
		t.Fatalf("queued cancel: %v", err)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{
		status: "closed", kind: "cancelled", retirement: "retired", actor: "editora", attempts: 1,
		outcomes: []string{"deactivated", "deactivated", "deactivated"},
	})
	assertKeysInactive(t, f.pool, routeID, 1, 3)
	assertNoPublicRevision(t, f.pool, routeID)
}
