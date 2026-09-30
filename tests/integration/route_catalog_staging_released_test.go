//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// releaseStaging marks the ready staging of routeID's revision number as
// released from publication, as a publication switch does.
func (f stagingFixture) releaseStaging(t *testing.T, routeID uuid.UUID, number int) {
	t.Helper()
	mustExec(t, f.pool, `
		UPDATE route_target_stagings SET retirement_status = 'pending'
		WHERE status = 'ready' AND route_revision_id =
			(SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = $2)`, routeID, number)
}

func TestRouteCatalogStagingReleased_RetiresReferencesAndStaysClosed(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.importExpiringApproved(t, 45, expires)
	f.stage(t, routeID, 1)
	f.releaseStaging(t, routeID, 1)
	key := staging.RevisionKey{RouteID: routeID, RevisionNumber: 1}

	// After expiry the released staging is neither closed nor restaged.
	later := f.useCase(expires.Add(time.Minute))
	if _, err := later.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1}); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("Stage released revision: %v, want ErrClosed", err)
	}
	if _, err := later.Cancel(ctx, cancelRevision(routeID, 1)); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("Cancel released revision: %v, want ErrClosed", err)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "pending", outcomes: []string{"", "", ""}})

	retired, err := f.useCase(time.Now()).RetireReleased(ctx, key)
	if err != nil || !retired {
		t.Fatalf("RetireReleased = %v, %v", retired, err)
	}
	deactivated := []string{"deactivated", "deactivated", "deactivated"}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: deactivated})
	assertKeysInactive(t, f.pool, routeID, 1, 3)

	// A repeat makes no registry call and records no further attempt.
	if retired, err := f.useCase(time.Now()).RetireReleased(ctx, key); err != nil || !retired {
		t.Fatalf("repeat RetireReleased = %v, %v", retired, err)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: deactivated})

	// Reconciliation finds nothing left and never closes a released revision.
	if report, err := later.Reconcile(ctx, staging.MaxReconcileBatch); err != nil || reconciled(report, key) {
		t.Fatalf("Reconcile revisited the retired released revision: %+v, %v", report, err)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: deactivated})
}

func reconciled(report staging.ReconcileReport, key staging.RevisionKey) bool {
	for _, outcome := range report.Outcomes {
		if outcome.RouteID == key.RouteID && outcome.RevisionNumber == key.RevisionNumber {
			return true
		}
	}
	return false
}
