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
	assertReplacementAndRestorationByAdmin(t, cli)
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

// assertReplacementAndRestorationByAdmin proves through the process that a
// derived revision of a public route replaces it only on publish, that the
// old targets retire, that a superseded revision cannot publish again, and
// that a withdrawn route returns under its id through a new revision.
func assertReplacementAndRestorationByAdmin(t *testing.T, cli *adminCLI) {
	t.Helper()
	routeID := cli.importRoute(reviewInteriorGPX(43))
	t.Cleanup(func() { deleteRouteForecastReferences(t, cli.pool, routeID) })
	first, second, third := revisionFlags(routeID, 1), revisionFlags(routeID, 2), revisionFlags(routeID, 3)
	cli.route(0, append([]string{"edit", "--file", cli.file("replace-ready.json", readyEditJSON())}, first...)...)
	cli.approveByAdmin(first)
	cli.route(0, append([]string{"publish", "--actor", "editora"}, first...)...)

	edited := strings.Replace(readyEditJSON(), "Ruta do Tambre", "Ruta do Tambre revisada", 1)
	cli.route(0, append([]string{"edit", "--file", cli.file("replace-revised.json", edited)}, first...)...)
	cli.approveByAdmin(second)
	assertPublicRevisionNumber(t, cli.pool, routeID, 1)
	replaced := cli.route(0, append([]string{"publish", "--actor", "editora"}, second...)...)
	assertReplacedByAdmin(t, cli, routeID, replaced, 2, 1)
	if repeated := cli.route(0, append([]string{"publish", "--actor", "outra-editora"}, second...)...); repeated != replaced {
		t.Fatalf("repeat changed the replacement: first=%q repeat=%q", replaced, repeated)
	}
	if superseded := cli.route(2, append([]string{"publish", "--actor", "editora"}, first...)...); !strings.Contains(superseded, "error: route revision staging is closed") {
		t.Fatalf("superseded revision publication = %q", superseded)
	}

	// Withdrawal is RC-15's command; its stored state is seeded here.
	mustExec(t, cli.pool, `UPDATE routes SET withdrawn_at = now() WHERE id = $1`, routeID)
	cli.route(0, append([]string{"edit", "--file", cli.file("restore.json", readyEditJSON())}, second...)...)
	cli.approveByAdmin(third)
	restored := cli.route(0, append([]string{"publish", "--actor", "editora"}, third...)...)
	assertReplacedByAdmin(t, cli, routeID, restored, 3, 2)
}

func (cli *adminCLI) approveByAdmin(flags []string) {
	cli.route(0, append([]string{"validate", "--actor", "editora"}, flags...)...)
	cli.route(0, append([]string{"approve", "--actor", "editora"}, flags...)...)
}

// assertReplacedByAdmin checks a replacement's output and stored state: the
// new revision is public and not withdrawn, the decision names the replaced
// revision, and the replaced revision's references are retired.
func assertReplacedByAdmin(t *testing.T, cli *adminCLI, routeID uuid.UUID, output string, number, old int) {
	t.Helper()
	if outputField(t, output, "revision_number") != strconv.Itoa(number) ||
		outputField(t, output, "replaced_revision_number") != strconv.Itoa(old) ||
		outputField(t, output, "replaced_target_retirement") != "retired" {
		t.Fatalf("replacement output = %q", output)
	}
	assertPublicRevisionNumber(t, cli.pool, routeID, number)
	var withdrawn bool
	if err := cli.pool.QueryRow(context.Background(), `SELECT withdrawn_at IS NOT NULL FROM routes WHERE id = $1`, routeID).Scan(&withdrawn); err != nil || withdrawn {
		t.Fatalf("route withdrawn = %v (%v)", withdrawn, err)
	}
	if replacedRevisionOf(t, cli.pool, routeID, number) != old || len(publicationDecisions(t, cli.pool, routeID)) != number {
		t.Fatalf("decisions = %+v", publicationDecisions(t, cli.pool, routeID))
	}
	assertKeysInactive(t, cli.pool, routeID, old, 3)
	assertKeysActive(t, cli, routeID, number)
}

func assertKeysActive(t *testing.T, cli *adminCLI, routeID uuid.UUID, number int) {
	t.Helper()
	for ordinal := range 3 {
		if refs := registryReferences(t, cli.pool, staging.SourceReference(routeID, number, ordinal)); len(refs) != 1 || !refs[0].active {
			t.Fatalf("revision %d target %d: registry refs %+v", number, ordinal, refs)
		}
	}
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
