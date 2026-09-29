//go:build integration

package integration_test

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

func TestRouteCatalogAdminProcessFirstPublication(t *testing.T) {
	cli := newAdminCLI(t)
	assertRejectedCannotPublish(t, cli)
	routeID := cli.importRoute(reviewInteriorGPX(41))
	t.Cleanup(func() { deleteRouteForecastReferences(t, cli.pool, routeID) })
	flags := revisionFlags(routeID, 1)
	cli.route(0, append([]string{"edit", "--file", cli.file("ready.json", readyEditJSON())}, flags...)...)
	cli.route(0, append([]string{"validate", "--actor", "editora"}, flags...)...)

	invalid := cli.route(2, append([]string{"publish", "--actor", "editora"}, flags...)...)
	if !strings.Contains(invalid, "cannot be published") {
		t.Fatalf("validated revision failure = %q", invalid)
	}
	assertStillPrivate(t, cli.pool, routeID)
	cli.route(0, append([]string{"approve", "--actor", "editora"}, flags...)...)
	output := cli.route(0, append([]string{"publish", "--actor", "editora"}, flags...)...)
	assertPublishedByAdmin(t, cli, routeID, output)
	repeated := cli.route(0, append([]string{"publish", "--actor", "outra-editora"}, flags...)...)
	if repeated != output || len(publicationDecisions(t, cli.pool, routeID)) != 1 {
		t.Fatalf("repeat changed publication: first=%q repeat=%q", output, repeated)
	}
	cli.assertNothingPrivatePrinted(adminEvidenceSecret, "<gpx", "postgres://")
}

func assertRejectedCannotPublish(t *testing.T, cli *adminCLI) {
	t.Helper()
	routeID := cli.importRoute(reviewInteriorGPX(42))
	flags := revisionFlags(routeID, 1)
	cli.route(0, append([]string{"reject", "--actor", "editora", "--reason", "Revisar procedencia"}, flags...)...)
	failed := cli.route(2, append([]string{"publish", "--actor", "editora"}, flags...)...)
	if !strings.Contains(failed, "cannot be published") {
		t.Fatalf("rejected revision failure = %q", failed)
	}
	assertStillPrivate(t, cli.pool, routeID)
}

func assertPublishedByAdmin(t *testing.T, cli *adminCLI, routeID uuid.UUID, output string) {
	t.Helper()
	if outputField(t, output, "state") != "published" || outputField(t, output, "route_id") != routeID.String() {
		t.Fatalf("publication output = %q", output)
	}
	targetLines := regexp.MustCompile(`(?m)^target_revision_id: ([0-9]+)$`).FindAllStringSubmatch(output, -1)
	if len(targetLines) != 3 {
		t.Fatalf("ordered targets = %q", output)
	}
	assertPublicRevisionNumber(t, cli.pool, routeID, 1)
	decisions := publicationDecisions(t, cli.pool, routeID)
	if len(decisions) != 1 || decisions[0].actor != "editora" || decisions[0].outcome != "published" || time.Since(decisions[0].decidedAt) > 5*time.Minute {
		t.Fatalf("publication decisions = %+v", decisions)
	}
	assertAdminTargets(t, cli, routeID, targetLines)
	var count int
	if err := cli.pool.QueryRow(context.Background(), `SELECT count(*) FROM route_target_references WHERE route_revision_id = (SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = 1)`, routeID).Scan(&count); err != nil || count != 3 {
		t.Fatalf("staged reference count = %d (%v)", count, err)
	}
}

func assertAdminTargets(t *testing.T, cli *adminCLI, routeID uuid.UUID, targetLines [][]string) {
	t.Helper()
	for ordinal, line := range targetLines {
		id, _ := strconv.ParseInt(line[1], 10, 64)
		refs := registryReferences(t, cli.pool, staging.SourceReference(routeID, 1, ordinal))
		if len(refs) != 1 || !refs[0].active || refs[0].revision != id {
			t.Fatalf("target %d: output id %d, registry refs %+v", ordinal, id, refs)
		}
	}
}
