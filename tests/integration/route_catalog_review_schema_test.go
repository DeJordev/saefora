//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestRouteCatalogReviewMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "16")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer conn.Close(ctx)

	reviewTables := []string{"route_revision_decisions", "route_boundary_findings"}
	stateColumn := []string{"editorial_state"}
	assertTablesExist(t, ctx, conn, reviewTables, true)
	assertColumnsExist(t, ctx, conn, "route_revisions", stateColumn, true)
	assertIndexExists(t, ctx, conn, "route_revision_decisions_one_terminal_idx", true)
	assertMigrationVersion(t, ctx, conn, 16)

	runGooseCommand(t, dispURL, "down-to", "15")
	assertMigrationVersion(t, ctx, conn, 15)
	assertTablesExist(t, ctx, conn, reviewTables, false)
	assertColumnsExist(t, ctx, conn, "route_revisions", stateColumn, false)
	assertTablesExist(t, ctx, conn, []string{"route_duplicate_resolutions", "route_revisions"}, true)

	runGooseCommand(t, dispURL, "up-to", "16")
	assertMigrationVersion(t, ctx, conn, 16)
	assertTablesExist(t, ctx, conn, reviewTables, true)
	assertColumnsExist(t, ctx, conn, "route_revisions", stateColumn, true)
}

func TestRouteCatalogReviewSchemaConstraints(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	track := "SRID=4326;LINESTRING(-7.901 42.401, -7.899 42.403, -7.897 42.405)"
	routeID, revID := insertDraftWithWKT(t, pool, track, "review-schema", 600)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })

	var state string
	if err := pool.QueryRow(ctx, `SELECT editorial_state FROM route_revisions WHERE id = $1`, revID).Scan(&state); err != nil {
		t.Fatalf("read editorial state: %v", err)
	}
	if state != "draft" {
		t.Fatalf("new revision state = %q, want draft", state)
	}

	insertDecision := `
		INSERT INTO route_revision_decisions (
			route_id, route_revision_id, decision_kind, actor, decided_at,
			previous_state, resulting_state, reasons, content_digest,
			boundary_edition, track_identity, geographic_status, geographic_reason
		) VALUES ($1, $2, $3, $4, now(), $5, $6, $7, 'digest', $8, $9, $10, $11)
		RETURNING id`
	geo := []any{"cnig", "track", "eligible", "inside_galicia"}
	noGeo := []any{nil, nil, nil, nil}
	cases := []struct {
		name string
		args []any
		ok   bool
	}{
		{"unknown state", append([]any{"validate", "editor", "draft", "published", nil}, geo...), false},
		{"validate from validated", append([]any{"validate", "editor", "validated", "validated", nil}, geo...), false},
		{"validate without geography", append([]any{"validate", "editor", "draft", "validated", nil}, noGeo...), false},
		{"reject without reasons", append([]any{"reject", "editor", "draft", "rejected", []string{}}, noGeo...), false},
		{"blank actor", append([]any{"reject", " ", "draft", "rejected", []string{"x"}}, noGeo...), false},
		{"approve from draft", append([]any{"approve", "editor", "draft", "approved", nil}, geo...), false},
		{"validate", append([]any{"validate", "editor", "draft", "validated", nil}, geo...), true},
		{"second validate", append([]any{"validate", "editor", "draft", "validated", nil}, geo...), false},
		{"approve", append([]any{"approve", "editor", "validated", "approved", nil}, geo...), true},
		{"reject after approve", append([]any{"reject", "editor", "validated", "rejected", []string{"x"}}, noGeo...), false},
	}
	for _, tc := range cases {
		args := append([]any{routeID, revID}, tc.args...)
		var id int64
		err := pool.QueryRow(ctx, insertDecision, args...).Scan(&id)
		if tc.ok && err != nil {
			t.Fatalf("%s: expected insert to succeed, got %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Fatalf("%s: expected constraint violation", tc.name)
		}
	}

	if _, err := pool.Exec(ctx, `UPDATE route_revisions SET editorial_state = 'published' WHERE id = $1`, revID); err == nil {
		t.Fatal("expected editorial_state check violation")
	}
}

func TestRouteCatalogReviewBoundaryFindingBelongsToValidation(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	track := "SRID=4326;LINESTRING(-7.851 42.451, -7.849 42.453, -7.847 42.455)"
	routeID, revID := insertDraftWithWKT(t, pool, track, "review-finding", 600)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })

	var rejectID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO route_revision_decisions (
			route_id, route_revision_id, decision_kind, actor, decided_at,
			previous_state, resulting_state, reasons, content_digest
		) VALUES ($1, $2, 'reject', 'editor', now(), 'draft', 'rejected', ARRAY['falta permiso'], 'digest')
		RETURNING id`, routeID, revID).Scan(&rejectID)
	if err != nil {
		t.Fatalf("insert rejection: %v", err)
	}
	insertFinding := `
		INSERT INTO route_boundary_findings (
			decision_id, decision_kind, boundary_edition, track_identity, affected,
			reviewer, reviewed_at, evidence, rationale, whole_route_in_galicia
		) VALUES ($1, $2, 'cnig', 'track', 'segment:1', 'reviewer', now(), 'evidence', 'rationale', $3)`
	if _, err := pool.Exec(ctx, insertFinding, rejectID, "reject", true); err == nil {
		t.Fatal("expected a finding on a rejection to be refused")
	}
	if _, err := pool.Exec(ctx, insertFinding, rejectID, "validate", true); err == nil {
		t.Fatal("expected a finding whose kind disagrees with its decision to be refused")
	}
}
