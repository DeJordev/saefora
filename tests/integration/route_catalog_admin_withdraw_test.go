//go:build integration

package integration_test

import (
	"strings"
	"testing"
)

func TestRouteCatalogAdminProcessWithdrawal(t *testing.T) {
	cli := newAdminCLI(t)
	routeID := cli.importRoute(withdrawalTrackGPX(10))
	t.Cleanup(func() { deleteRouteForecastReferences(t, cli.pool, routeID) })
	flags := revisionFlags(routeID, 1)
	cli.route(0, append([]string{"edit", "--file", cli.file("withdraw-ready.json", readyEditJSON())}, flags...)...)
	cli.approveByAdmin(flags)

	withdraw := append([]string{"withdraw", "--actor", "editora", "--reason", withdrawalReason}, flags...)
	if unpublished := cli.route(2, withdraw...); !strings.Contains(unpublished, "error: route revision is not public and cannot be withdrawn") {
		t.Fatalf("withdrawal of an unpublished revision = %q", unpublished)
	}
	cli.route(0, append([]string{"publish", "--actor", "editora"}, flags...)...)
	if missing := cli.route(2, append([]string{"withdraw", "--actor", "editora"}, flags...)...); !strings.Contains(missing, "--reason is required") {
		t.Fatalf("withdrawal without a reason = %q", missing)
	}
	assertPublicRevisionNumber(t, cli.pool, routeID, 1)

	output := cli.route(0, withdraw...)
	if outputField(t, output, "state") != "withdrawn" || outputField(t, output, "revision_number") != "1" || outputField(t, output, "target_retirement") != "retired" {
		t.Fatalf("withdraw output = %q", output)
	}
	var withdrawn bool
	if err := cli.pool.QueryRow(t.Context(), `SELECT withdrawn_at IS NOT NULL FROM routes WHERE id = $1`, routeID).Scan(&withdrawn); err != nil || !withdrawn {
		t.Fatalf("route withdrawn = %v (%v)", withdrawn, err)
	}
	assertPublicRevisionNumber(t, cli.pool, routeID, 1)
	assertKeysInactive(t, cli.pool, routeID, 1, 3)

	repeated := cli.route(0, append([]string{"withdraw", "--actor", "outra-editora", "--reason", "otro motivo"}, flags...)...)
	if repeated != output || len(withdrawalRows(t, cli.pool, routeID)) != 1 {
		t.Fatalf("repeat changed the withdrawal: first=%q repeat=%q", output, repeated)
	}
	cli.assertNothingPrivatePrinted(withdrawalReason, "otro motivo", adminEvidenceSecret, "<gpx", "postgres://")
}
