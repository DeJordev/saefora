//go:build integration

package integration_test

import (
	"strings"
	"testing"
	"time"
)

func TestRouteCatalogAdminProcessReconcile(t *testing.T) {
	cli := newAdminCLI(t)
	routeID := cli.importRoute(expiryTrackGPX(26))
	t.Cleanup(func() { deleteRouteForecastReferences(t, cli.pool, routeID) })
	flags := revisionFlags(routeID, 1)
	cli.route(0, append([]string{"edit", "--file", cli.file("reconcile-ready.json", readyEditJSON())}, flags...)...)
	cli.approveByAdmin(flags)
	cli.route(0, append([]string{"publish", "--actor", "editora"}, flags...)...)

	assertReconcileRejectsInvalidInput(t, cli)

	// While the permission is valid the route is left alone.
	before := cli.route(0, "reconcile")
	if strings.Contains(before, routeID.String()) || outputField(t, before, "limit") != "100" {
		t.Fatalf("reconcile before expiry = %q", before)
	}
	assertKeysRegistered(t, cli.pool, routeID, 1, 3)

	if _, err := cli.pool.Exec(t.Context(), `
		UPDATE route_revisions SET permission_expires_at = now() - interval '1 minute' WHERE route_id = $1`, routeID); err != nil {
		t.Fatalf("expire the permission: %v", err)
	}
	if eligibleRevision(t, cli.pool, routeID, time.Now()) != 0 {
		t.Fatal("route stayed eligible after its permission expired, before any reconciliation")
	}

	output := cli.route(0, "reconcile")
	want := "revision: route_id=" + routeID.String() + " revision_number=1 category=public_expiry expiry_recorded=true target_retirement=retired\n"
	if !strings.Contains(output, want) {
		t.Fatalf("reconcile output = %q, want the line %q", output, want)
	}
	if rows := expiryRows(t, cli.pool, routeID); len(rows) != 1 {
		t.Fatalf("expiries = %+v, want one", rows)
	}
	assertKeysInactive(t, cli.pool, routeID, 1, 3)
	assertPublicRevisionNumber(t, cli.pool, routeID, 1)

	repeated := cli.route(0, "reconcile", "--limit", "1")
	if strings.Contains(repeated, routeID.String()) || outputField(t, repeated, "limit") != "1" {
		t.Fatalf("repeat = %q, want the recorded route skipped", repeated)
	}
	cli.assertNothingPrivatePrinted(adminEvidenceSecret, "<gpx", "postgres://", "latitude", "route-catalog/")
}

// assertReconcileRejectsInvalidInput proves that invalid limits exit 2 and
// help exits 0, none of them reaching the database.
func assertReconcileRejectsInvalidInput(t *testing.T, cli *adminCLI) {
	t.Helper()
	for _, limit := range []string{"0", "101", "ten"} {
		if msg := cli.route(2, "reconcile", "--limit", limit); !strings.Contains(msg, "--limit must be an integer from 1 to 100") {
			t.Fatalf("limit %q: %q", limit, msg)
		}
	}
	if help := cli.route(0, "reconcile", "--help"); !strings.Contains(help, "Usage: admin route reconcile") {
		t.Fatalf("help = %q", help)
	}
}
