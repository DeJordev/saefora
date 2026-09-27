//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	adminEvidenceSecret = "confidential-admin-evidence-91"
	adminReasonSecret   = "confidential-admin-reason-92"
)

// adminCLI runs the real admin binary and keeps every output so a test can
// prove that no private value was printed by any command.
type adminCLI struct {
	t       *testing.T
	bin     string
	dir     string
	pool    *pgxpool.Pool
	printed strings.Builder
}

func newAdminCLI(t *testing.T) *adminCLI {
	t.Helper()
	return &adminCLI{t: t, bin: buildAdminBinary(t), dir: t.TempDir(), pool: routeCatalogPool(t)}
}

// route runs `admin route args...`, requires exit status want and returns
// stdout on success or stderr otherwise.
func (c *adminCLI) route(want int, args ...string) string {
	c.t.Helper()
	stdout, stderr, status := runAdminCommand(c.t, c.bin, nil, append([]string{"route"}, args...)...)
	c.printed.WriteString(stdout + stderr)
	if status != want {
		c.t.Fatalf("admin route %s: status %d, want %d; stdout=%q stderr=%q", args[0], status, want, stdout, stderr)
	}
	if want != 0 {
		if stdout != "" {
			c.t.Fatalf("admin route %s failed but printed a stdout record: %q", args[0], stdout)
		}
		return stderr
	}
	if stderr != "" {
		c.t.Fatalf("admin route %s succeeded with stderr %q", args[0], stderr)
	}
	return stdout
}

func (c *adminCLI) file(name, content string) string {
	c.t.Helper()
	path := filepath.Join(c.dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		c.t.Fatalf("write %s: %v", name, err)
	}
	return path
}

// importRoute imports raw GPX through the CLI and schedules cleanup.
func (c *adminCLI) importRoute(raw []byte) uuid.UUID {
	c.t.Helper()
	gpxPath := c.file(uuid.NewString()+".gpx", string(raw))
	routeID := uuid.MustParse(outputField(c.t, c.route(0, "import", "--gpx", gpxPath, "--source", "Federación Galega"), "route_id"))
	c.t.Cleanup(func() { deleteRouteAndRevisions(c.t, c.pool, routeID) })
	return routeID
}

func (c *adminCLI) assertNothingPrivatePrinted(secrets ...string) {
	c.t.Helper()
	assertForbiddenStrings(c.t, c.printed.String(), secrets)
}

func revisionFlags(routeID uuid.UUID, revision int) []string {
	return []string{"--route-id", routeID.String(), "--revision", strconv.Itoa(revision)}
}

func outputField(t *testing.T, out, key string) string {
	t.Helper()
	match := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `: (.*)$`).FindStringSubmatch(out)
	if match == nil {
		t.Fatalf("missing %q in output %q", key, out)
	}
	return match[1]
}

// readyEditJSON is a complete editorial patch selecting the first three points.
func readyEditJSON() string {
	reviewed := time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339)
	return fmt.Sprintf(`{
		"name_gl": "Ruta do Tambre", "short_description_gl": "Ruta pola beira do río.",
		"author": "Comunidade de Montes", "rights_basis": "license",
		"rights_description": "CC-BY-SA 4.0", "public_attribution": "Comunidade de Montes (CC-BY-SA 4.0)",
		"permission_evidence_reference": %q,
		"rights_reviewed_at": %q, "rights_review_status": "permitted",
		"access_reviewed_at": %q, "access_review_status": "permitted",
		"intended_duration_minutes": 180,
		"points": [{"gpx_index": 0}, {"gpx_index": 1}, {"gpx_index": 2}]
	}`, adminEvidenceSecret, reviewed, reviewed)
}

func revisionState(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, revision int) string {
	t.Helper()
	var state string
	err := pool.QueryRow(context.Background(),
		`SELECT editorial_state FROM route_revisions WHERE route_id = $1 AND revision_number = $2`, routeID, revision).Scan(&state)
	if err != nil {
		t.Fatalf("read state of revision %d: %v", revision, err)
	}
	return state
}

func TestRouteCatalogAdminProcessEditorialReview(t *testing.T) {
	cli := newAdminCLI(t)
	routeID := cli.importRoute(reviewInteriorGPX(20))

	blocked := cli.route(0, append([]string{"readiness"}, revisionFlags(routeID, 1)...)...)
	assertContainsString(t, blocked, "ready: false\n")
	assertContainsString(t, blocked, "blocker: field=name_gl code=missing ")

	edited := cli.route(0, append([]string{"edit", "--file", cli.file("ready.json", readyEditJSON())}, revisionFlags(routeID, 1)...)...)
	if outputField(t, edited, "revision_number") != "1" || outputField(t, edited, "state") != "draft" {
		t.Fatalf("unexpected edit output %q", edited)
	}
	ready := cli.route(0, append([]string{"readiness"}, revisionFlags(routeID, 1)...)...)
	assertContainsString(t, ready, "ready: true\n")
	assertContainsString(t, ready, "geographic_status: eligible\n")
	assertContainsString(t, ready, "blockers: none\n")
	assertContainsString(t, cli.route(0, append([]string{"duplicates"}, revisionFlags(routeID, 1)...)...), "candidates: none\n")

	rejectAndCorrect(t, cli, routeID)
	validateEditAndApprove(t, cli, routeID)

	refused := cli.route(2, append([]string{"approve", "--actor", "editora"}, revisionFlags(routeID, 1)...)...)
	assertContainsString(t, refused, "error: a conflicting editorial decision is already recorded; inspect the revision before retrying\n")
	assertDraftUnpublished(t, cli.pool, routeID)
	cli.assertNothingPrivatePrinted(adminEvidenceSecret, adminReasonSecret, "43.000", "-7.95", "<gpx", "SELECT", "postgres://")
}

// rejectAndCorrect rejects revision 1 with ordered reasons and prepares
// revision 2 from it, leaving the rejected revision intact.
func rejectAndCorrect(t *testing.T, cli *adminCLI, routeID uuid.UUID) {
	t.Helper()
	rejected := cli.route(0, append([]string{"reject", "--actor", "editora",
		"--reason", adminReasonSecret + " attribution", "--reason", "access review"}, revisionFlags(routeID, 1)...)...)
	if outputField(t, rejected, "state") != "rejected" {
		t.Fatalf("unexpected reject output %q", rejected)
	}
	var reasons []string
	var actor string
	err := cli.pool.QueryRow(context.Background(), `SELECT reasons, actor FROM route_revision_decisions WHERE id = $1`,
		outputField(t, rejected, "decision_id")).Scan(&reasons, &actor)
	if err != nil || actor != "editora" || strings.Join(reasons, "|") != adminReasonSecret+" attribution|access review" {
		t.Fatalf("stored rejection = %q by %q, %v", reasons, actor, err)
	}
	assertDraftUnpublished(t, cli.pool, routeID)

	refused := cli.route(2, append([]string{"edit", "--file", cli.file("late.json", `{"name_gl":"Outra"}`)}, revisionFlags(routeID, 1)...)...)
	assertContainsString(t, refused, "error: route revision is not editable in its current state\n")

	corrected := cli.route(0, append([]string{"correct"}, revisionFlags(routeID, 1)...)...)
	want := fmt.Sprintf("route_id: %s\nsource_revision_number: 1\nrevision_number: 2\nstate: draft\n", routeID)
	if corrected != want {
		t.Fatalf("got %q, want %q", corrected, want)
	}
	if state := revisionState(t, cli.pool, routeID, 1); state != "rejected" {
		t.Fatalf("rejected revision became %q", state)
	}
}

// validateEditAndApprove edits revision 2 in place, validates it, proves that
// a later edit derives revision 3 while revision 2 stays frozen, and approves
// revision 2 privately.
func validateEditAndApprove(t *testing.T, cli *adminCLI, routeID uuid.UUID) {
	t.Helper()
	inPlace := cli.route(0, append([]string{"edit", "--file", cli.file("duration.json", `{"intended_duration_minutes": 200}`)}, revisionFlags(routeID, 2)...)...)
	if outputField(t, inPlace, "revision_number") != "2" {
		t.Fatalf("draft was not edited in place: %q", inPlace)
	}
	assertSpanishReviewLifecycle(t, cli, routeID, 2)

	validated := cli.route(0, append([]string{"validate", "--actor", "editora"}, revisionFlags(routeID, 2)...)...)
	assertDecisionStored(t, cli.pool, validated, routeID, "validated")

	derived := cli.route(0, append([]string{"edit", "--file", cli.file("frozen.json", `{"intended_duration_minutes": 210}`)}, revisionFlags(routeID, 2)...)...)
	if outputField(t, derived, "revision_number") != "3" || outputField(t, derived, "state") != "draft" {
		t.Fatalf("frozen revision did not derive a draft: %q", derived)
	}
	var duration int
	err := cli.pool.QueryRow(context.Background(),
		`SELECT intended_duration_minutes FROM route_revisions WHERE route_id = $1 AND revision_number = 2`, routeID).Scan(&duration)
	if err != nil || duration != 200 {
		t.Fatalf("validated content changed to %d, %v", duration, err)
	}

	approved := cli.route(0, append([]string{"approve", "--actor", "editora"}, revisionFlags(routeID, 2)...)...)
	assertDecisionStored(t, cli.pool, approved, routeID, "approved")
	assertDraftUnpublished(t, cli.pool, routeID)
}

func assertDecisionStored(t *testing.T, pool *pgxpool.Pool, out string, routeID uuid.UUID, state string) {
	t.Helper()
	if outputField(t, out, "state") != state || outputField(t, out, "route_id") != routeID.String() {
		t.Fatalf("unexpected decision output %q", out)
	}
	var resulting, actor string
	var decidedAt time.Time
	err := pool.QueryRow(context.Background(),
		`SELECT resulting_state, actor, decided_at FROM route_revision_decisions WHERE id = $1 AND route_id = $2`,
		outputField(t, out, "decision_id"), routeID).Scan(&resulting, &actor, &decidedAt)
	if err != nil || resulting != state || actor != "editora" || time.Since(decidedAt) > 5*time.Minute {
		t.Fatalf("stored decision = %q by %q at %v, %v", resulting, actor, decidedAt, err)
	}
	if got := revisionState(t, pool, routeID, mustAtoi(t, outputField(t, out, "revision_number"))); got != state {
		t.Fatalf("revision state %q, want %q", got, state)
	}
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return n
}

// assertSpanishReviewLifecycle stores Spanish text, marks that stored text
// reviewed through the CLI and proves that changing the text resets its review.
func assertSpanishReviewLifecycle(t *testing.T, cli *adminCLI, routeID uuid.UUID, revision int) {
	t.Helper()
	spanishStatus := func() string {
		var status *string
		err := cli.pool.QueryRow(context.Background(),
			`SELECT spanish_review_status FROM route_revisions WHERE route_id = $1 AND revision_number = $2`, routeID, revision).Scan(&status)
		if err != nil || status == nil {
			t.Fatalf("read Spanish review status: %v", err)
		}
		return *status
	}
	cli.route(0, append([]string{"edit", "--file", cli.file("es.json", `{"name_es": "Ruta del Tambre", "spanish_reviewed": true}`)}, revisionFlags(routeID, revision)...)...)
	if got := spanishStatus(); got != "pending" {
		t.Fatalf("new Spanish text must await review, got %q", got)
	}
	cli.route(0, append([]string{"edit", "--file", cli.file("es-reviewed.json", `{"spanish_reviewed": true}`)}, revisionFlags(routeID, revision)...)...)
	if got := spanishStatus(); got != "reviewed" {
		t.Fatalf("Spanish review status %q, want reviewed", got)
	}
	cli.route(0, append([]string{"edit", "--file", cli.file("es-changed.json", `{"name_es": "Ruta por el Tambre"}`)}, revisionFlags(routeID, revision)...)...)
	if got := spanishStatus(); got != "pending" {
		t.Fatalf("changed Spanish text kept review status %q", got)
	}
}
