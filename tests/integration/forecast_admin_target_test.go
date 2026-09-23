//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/forecast/adminapp"
)

// runForecastAdmin invokes the real "admin forecast" command surface
// in-process, using the production connectPostgresRegistry (DATABASE_URL
// from the test process environment), exactly as the compiled cmd/admin
// binary would dispatch it.
func runForecastAdmin(args ...string) (stdout, stderr string, status int) {
	var out, errOut bytes.Buffer
	status = adminapp.Run(context.Background(), args, &out, &errOut)
	return out.String(), errOut.String(), status
}

// expectForecastAdminSuccess runs a forecast admin command, fails the test
// naming step if it did not exit 0, and fails it if stdout is missing any
// string in wantContains.
func expectForecastAdminSuccess(t *testing.T, step string, wantContains []string, args ...string) {
	t.Helper()

	out, errOut, status := runForecastAdmin(args...)
	if status != 0 {
		t.Fatalf("%s: expected status 0, got %d; stderr=%q", step, status, errOut)
	}
	for _, want := range wantContains {
		if !strings.Contains(out, want) {
			t.Fatalf("%s: expected output to contain %q, got %q", step, want, out)
		}
	}
}

// TestForecastAdminTargetLifecycleRegisterMoveDeactivateReactivate proves
// FC-12's documented command surface end to end against real PostgreSQL: a
// coordinate change through register performs the revision move (FC-11's
// domain behaviour, exposed here with no dedicated "move" command), and
// deactivate/reactivate are idempotent.
func TestForecastAdminTargetLifecycleRegisterMoveDeactivateReactivate(t *testing.T) {
	_, pool := forecastTargetRegistry(t)
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	activeRef := "active " + sourceCapability + "/" + sourceReference
	inactiveRef := "inactive " + sourceCapability + "/" + sourceReference

	originalLat, originalLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, originalLat, originalLon) })
	movedLat, movedLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, movedLat, movedLon) })
	originalPoint := fmt.Sprintf("point=%f,%f", originalLat, originalLon)
	movedPoint := fmt.Sprintf("point=%f,%f", movedLat, movedLon)

	// register: opens the original active association.
	expectForecastAdminSuccess(t, "register", []string{activeRef, originalPoint},
		"target", "register",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
		"--latitude", fmt.Sprintf("%f", originalLat),
		"--longitude", fmt.Sprintf("%f", originalLon),
	)

	// register again at a different coordinate: an explicit move.
	expectForecastAdminSuccess(t, "move", []string{activeRef, movedPoint},
		"target", "register",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
		"--latitude", fmt.Sprintf("%f", movedLat),
		"--longitude", fmt.Sprintf("%f", movedLon),
	)

	// deactivate: closes the current (moved) association.
	expectForecastAdminSuccess(t, "deactivate", []string{inactiveRef},
		"target", "deactivate",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
	)

	// deactivate again: idempotent no-op, still inactive.
	expectForecastAdminSuccess(t, "repeated deactivate", []string{inactiveRef},
		"target", "deactivate",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
	)

	// reactivate: resumes at the last registered (moved) coordinate.
	expectForecastAdminSuccess(t, "reactivate", []string{activeRef, movedPoint},
		"target", "reactivate",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
	)

	// reactivate again: idempotent no-op, still active at the same point.
	expectForecastAdminSuccess(t, "repeated reactivate", []string{activeRef},
		"target", "reactivate",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
	)

	// deactivate an unregistered reference: safe not-found usage error.
	_, errOut, status := runForecastAdmin(
		"target", "deactivate",
		"--source-capability", sourceCapability,
		"--source-reference", uniqueSourceReference(t),
	)
	if status != 2 {
		t.Fatalf("deactivate unregistered: expected status 2, got %d", status)
	}
	if !strings.Contains(errOut, "not found") {
		t.Fatalf("deactivate unregistered: expected a not-found error, got %q", errOut)
	}
}
