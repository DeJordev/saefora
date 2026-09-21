//go:build integration

package integration_test

import (
	"bytes"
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
	status = adminapp.Run(args, &out, &errOut)
	return out.String(), errOut.String(), status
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

	originalLat, originalLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, originalLat, originalLon) })
	movedLat, movedLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, movedLat, movedLon) })

	// register: opens the original active association.
	out, errOut, status := runForecastAdmin(
		"target", "register",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
		"--latitude", fmt.Sprintf("%f", originalLat),
		"--longitude", fmt.Sprintf("%f", originalLon),
	)
	if status != 0 {
		t.Fatalf("register: expected status 0, got %d; stderr=%q", status, errOut)
	}
	if !strings.Contains(out, "active "+sourceCapability+"/"+sourceReference) {
		t.Fatalf("register: expected an active reference, got %q", out)
	}
	if !strings.Contains(out, fmt.Sprintf("point=%f,%f", originalLat, originalLon)) {
		t.Fatalf("register: expected the original point, got %q", out)
	}

	// register again at a different coordinate: an explicit move.
	out, errOut, status = runForecastAdmin(
		"target", "register",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
		"--latitude", fmt.Sprintf("%f", movedLat),
		"--longitude", fmt.Sprintf("%f", movedLon),
	)
	if status != 0 {
		t.Fatalf("move: expected status 0, got %d; stderr=%q", status, errOut)
	}
	if !strings.Contains(out, "active "+sourceCapability+"/"+sourceReference) {
		t.Fatalf("move: expected an active reference, got %q", out)
	}
	if !strings.Contains(out, fmt.Sprintf("point=%f,%f", movedLat, movedLon)) {
		t.Fatalf("move: expected the moved point, got %q", out)
	}

	// deactivate: closes the current (moved) association.
	out, errOut, status = runForecastAdmin(
		"target", "deactivate",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
	)
	if status != 0 {
		t.Fatalf("deactivate: expected status 0, got %d; stderr=%q", status, errOut)
	}
	if !strings.Contains(out, "inactive "+sourceCapability+"/"+sourceReference) {
		t.Fatalf("deactivate: expected an inactive reference, got %q", out)
	}

	// deactivate again: idempotent no-op, still inactive.
	out, errOut, status = runForecastAdmin(
		"target", "deactivate",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
	)
	if status != 0 {
		t.Fatalf("repeated deactivate: expected status 0, got %d; stderr=%q", status, errOut)
	}
	if !strings.Contains(out, "inactive "+sourceCapability+"/"+sourceReference) {
		t.Fatalf("repeated deactivate: expected an inactive reference, got %q", out)
	}

	// reactivate: resumes at the last registered (moved) coordinate.
	out, errOut, status = runForecastAdmin(
		"target", "reactivate",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
	)
	if status != 0 {
		t.Fatalf("reactivate: expected status 0, got %d; stderr=%q", status, errOut)
	}
	if !strings.Contains(out, "active "+sourceCapability+"/"+sourceReference) {
		t.Fatalf("reactivate: expected an active reference, got %q", out)
	}
	if !strings.Contains(out, fmt.Sprintf("point=%f,%f", movedLat, movedLon)) {
		t.Fatalf("reactivate: expected the moved point resumed, got %q", out)
	}

	// reactivate again: idempotent no-op, still active at the same point.
	out, errOut, status = runForecastAdmin(
		"target", "reactivate",
		"--source-capability", sourceCapability,
		"--source-reference", sourceReference,
	)
	if status != 0 {
		t.Fatalf("repeated reactivate: expected status 0, got %d; stderr=%q", status, errOut)
	}
	if !strings.Contains(out, "active "+sourceCapability+"/"+sourceReference) {
		t.Fatalf("repeated reactivate: expected an active reference, got %q", out)
	}

	// deactivate an unregistered reference: safe not-found usage error.
	_, errOut, status = runForecastAdmin(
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
