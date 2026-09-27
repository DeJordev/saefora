//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const adminRationaleSecret = "confidential-admin-rationale-93"

func TestRouteCatalogAdminProcessBoundaryFindingAndDuplicates(t *testing.T) {
	cli := newAdminCLI(t)
	raw := boundaryBandGPX(t, cli.pool)

	first := cli.importRoute(raw)
	cli.route(0, append([]string{"edit", "--file", cli.file("ready.json", readyEditJSON())}, revisionFlags(first, 1)...)...)
	validateWithBoundaryFinding(t, cli, first)

	second := cli.importRoute(raw)
	resolveDistinctIdentity(t, cli, second)

	third := cli.importRoute(raw)
	resolveIntoExistingRoute(t, cli, third, first)

	for _, id := range []uuid.UUID{first, second, third} {
		assertDraftUnpublished(t, cli.pool, id)
	}
	cli.assertNothingPrivatePrinted(adminEvidenceSecret, adminReasonSecret, adminRationaleSecret, "<gpx", "SELECT", "postgres://")
}

// validateWithBoundaryFinding proves that a band route is blocked without a
// finding and validates with one built from the readiness identifiers.
func validateWithBoundaryFinding(t *testing.T, cli *adminCLI, routeID uuid.UUID) {
	t.Helper()
	report := cli.route(0, append([]string{"readiness"}, revisionFlags(routeID, 1)...)...)
	if outputField(t, report, "geographic_status") != "needs_review" {
		t.Fatalf("expected a boundary-band route, got %q", report)
	}

	blocked := cli.route(2, append([]string{"validate", "--actor", "editora"}, revisionFlags(routeID, 1)...)...)
	assertContainsString(t, blocked, "error: route revision has unresolved blockers; no decision was recorded\n")
	assertContainsString(t, blocked, "blocker: field=geography code=boundary_uncertain ")
	var decisions int
	if err := cli.pool.QueryRow(context.Background(), `SELECT count(*) FROM route_revision_decisions WHERE route_id = $1`, routeID).Scan(&decisions); err != nil || decisions != 0 {
		t.Fatalf("blocked validation recorded %d decisions, %v", decisions, err)
	}

	finding, err := json.Marshal(map[string]any{
		"boundary_edition": outputField(t, report, "boundary_edition"),
		"track_identity":   outputField(t, report, "track_identity"),
		"affected":         outputField(t, report, "affected"),
		"reviewer":         "revisora", "reviewed_at": "2026-09-27T09:00:00+02:00",
		"evidence": adminEvidenceSecret, "rationale": adminRationaleSecret, "whole_route_in_galicia": true,
	})
	if err != nil {
		t.Fatalf("encode finding: %v", err)
	}
	validated := cli.route(0, append([]string{"validate", "--actor", "editora", "--finding", cli.file("finding.json", string(finding))},
		revisionFlags(routeID, 1)...)...)
	assertDecisionStored(t, cli.pool, validated, routeID, "validated")
	var evidence string
	err = cli.pool.QueryRow(context.Background(), `SELECT evidence FROM route_boundary_findings WHERE decision_id = $1`,
		outputField(t, validated, "decision_id")).Scan(&evidence)
	if err != nil || evidence != adminEvidenceSecret {
		t.Fatalf("stored finding evidence %q, %v", evidence, err)
	}
}

// resolveDistinctIdentity refuses a stale candidate set, then keeps the
// route as a distinct identity for the complete reported set.
func resolveDistinctIdentity(t *testing.T, cli *adminCLI, routeID uuid.UUID) {
	t.Helper()
	routes, revisions := reportedCandidates(t, cli.route(0, append([]string{"duplicates"}, revisionFlags(routeID, 1)...)...))

	stale := decisionJSON(t, map[string]any{"kind": "distinct_identity", "candidate_route_ids": routes,
		"candidate_revision_ids": append(revisions, 1<<40), "reason": adminRationaleSecret})
	refused := cli.route(2, append([]string{"resolve-duplicate", "--actor", "editora", "--decision", cli.file("stale.json", stale)},
		revisionFlags(routeID, 1)...)...)
	assertContainsString(t, refused, "rerun 'admin route duplicates'")

	distinct := decisionJSON(t, map[string]any{"kind": "distinct_identity", "candidate_route_ids": routes,
		"candidate_revision_ids": revisions, "reason": adminRationaleSecret})
	out := cli.route(0, append([]string{"resolve-duplicate", "--actor", "editora", "--decision", cli.file("distinct.json", distinct)},
		revisionFlags(routeID, 1)...)...)
	if outputField(t, out, "decision") != "distinct_identity" || outputField(t, out, "route_id") != routeID.String() {
		t.Fatalf("unexpected resolution %q", out)
	}
	var linked int64
	err := cli.pool.QueryRow(context.Background(),
		`SELECT duplicate_resolution_id FROM route_revisions WHERE route_id = $1 AND revision_number = 1`, routeID).Scan(&linked)
	if err != nil || strconv.FormatInt(linked, 10) != outputField(t, out, "decision_id") {
		t.Fatalf("source revision linked to %d, %v", linked, err)
	}
}

// resolveIntoExistingRoute resolves source into target and proves that the
// source is consumed while the target gains a new private draft.
func resolveIntoExistingRoute(t *testing.T, cli *adminCLI, source, target uuid.UUID) {
	t.Helper()
	routes, revisions := reportedCandidates(t, cli.route(0, append([]string{"duplicates"}, revisionFlags(source, 1)...)...))
	decision := cli.file("existing.json", decisionJSON(t, map[string]any{"kind": "existing_route",
		"candidate_route_ids": routes, "candidate_revision_ids": revisions, "target_route_id": target}))
	out := cli.route(0, append([]string{"resolve-duplicate", "--actor", "editora", "--decision", decision}, revisionFlags(source, 1)...)...)
	if outputField(t, out, "route_id") != target.String() || outputField(t, out, "source_route_id") != source.String() {
		t.Fatalf("unexpected resolution %q", out)
	}
	newRevision := mustAtoi(t, outputField(t, out, "revision_number"))
	if state := revisionState(t, cli.pool, target, newRevision); state != "draft" {
		t.Fatalf("new target revision is %q", state)
	}
	if state := revisionState(t, cli.pool, target, 1); state != "validated" {
		t.Fatalf("validated target revision became %q", state)
	}
	var resolvedInto int64
	err := cli.pool.QueryRow(context.Background(),
		`SELECT resolved_into_revision_id FROM route_revisions WHERE route_id = $1 AND revision_number = 1`, source).Scan(&resolvedInto)
	if err != nil || strconv.FormatInt(resolvedInto, 10) != outputField(t, out, "revision_id") {
		t.Fatalf("source resolved into %d, %v", resolvedInto, err)
	}

	again := cli.route(2, append([]string{"resolve-duplicate", "--actor", "editora", "--decision", decision}, revisionFlags(source, 1)...)...)
	assertContainsString(t, again, "error: ")
}

var candidateLine = regexp.MustCompile(`(?m)^candidate: route_id=(\S+) kind=\S+ published=\S+ revision_ids=(\S+) revision_numbers=\S+$`)

// reportedCandidates returns the route ids and revision ids of a complete
// duplicates report, as an operator copies them into a decision file.
func reportedCandidates(t *testing.T, report string) ([]string, []int64) {
	t.Helper()
	matches := candidateLine.FindAllStringSubmatch(report, -1)
	if len(matches) == 0 {
		t.Fatalf("expected duplicate candidates, got %q", report)
	}
	var routes []string
	var revisions []int64
	for _, m := range matches {
		routes = append(routes, m[1])
		for _, id := range strings.Split(m[2], ",") {
			revisions = append(revisions, int64(mustAtoi(t, id)))
		}
	}
	return routes, revisions
}

func decisionJSON(t *testing.T, decision map[string]any) string {
	t.Helper()
	data, err := json.Marshal(decision)
	if err != nil {
		t.Fatalf("encode decision: %v", err)
	}
	return string(data)
}
