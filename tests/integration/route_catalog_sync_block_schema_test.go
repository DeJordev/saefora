//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRouteCatalogSyncBlockMigration(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "24")

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer conn.Close(ctx)

	tables := []string{"route_sync_blocks"}
	assertTablesExist(t, ctx, conn, tables, true)
	runGooseCommand(t, dispURL, "down-to", "23")
	assertMigrationVersion(t, ctx, conn, 23)
	assertTablesExist(t, ctx, conn, tables, false)

	fixture := syncedSchemaFixture{synced: uuid.New(), manual: uuid.New(), bare: uuid.New()}
	seedSyncBlockHistory(t, ctx, conn, fixture)
	runGooseCommand(t, dispURL, "up-to", "24")
	assertMigrationVersion(t, ctx, conn, 24)
	assertSyncBlockBackfill(t, ctx, conn, fixture.synced)

	rollback := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "db/migrations", "postgres", dispURL, "down-to", "23")
	rollback.Dir = "../.."
	if output, err := rollback.CombinedOutput(); err == nil || !strings.Contains(string(output), "contains withdrawal blocks") {
		t.Fatalf("rollback should reject existing blocks: %v\n%s", err, output)
	}
	assertMigrationVersion(t, ctx, conn, 24)
	assertSyncBlockBackfill(t, ctx, conn, fixture.synced)
	assertSyncBlockConstraints(t, ctx, conn, fixture)
	assertSyncBlockLift(t, ctx, conn, fixture)
}

// seedSyncBlockHistory seeds a synced route withdrawn from its current revision
// and from an earlier one, a withdrawn manual route, and a visible synced route.
// The visible route keeps a withdrawal decision so that only withdrawn_at
// excludes it from the backfill.
func seedSyncBlockHistory(t *testing.T, ctx context.Context, conn *pgx.Conn, f syncedSchemaFixture) {
	t.Helper()
	if err := pgx.BeginFunc(ctx, conn, f.seed(ctx)); err != nil {
		t.Fatalf("seed revisions: %v", err)
	}
	statements := []string{
		"INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (" + quoted(f.bare) + ", 'xunta', '0049/e05')",
		f.revision(nil),
		f.revision(map[string]string{"revision_number": "3"}),
		`INSERT INTO route_target_stagings (route_revision_id, route_id, status, created_at, ready_at)
		 SELECT id, route_id, 'ready', now(), now() FROM route_revisions WHERE revision_number < 3`,
		`INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at)
		 SELECT route_id, route_revision_id, 'published', 'editora', now() FROM route_target_stagings`,
		`INSERT INTO route_withdrawal_decisions (route_id, route_revision_id, actor, reason, decided_at)
		 SELECT route_id, route_revision_id, 'editora', 'motivo', now() FROM route_publication_decisions`,
		`UPDATE routes SET current_public_revision_id = rev.id, withdrawn_at = now()
		 FROM route_revisions AS rev WHERE rev.route_id = routes.id AND (rev.revision_number = 2 OR routes.id = ` + quoted(f.manual) + `)`,
		"UPDATE routes SET current_public_revision_id = " + f.revisionOf(f.bare, 1) + " WHERE id = " + quoted(f.bare),
	}
	for _, statement := range statements {
		if _, err := conn.Exec(ctx, statement); err != nil {
			t.Fatalf("seed withdrawal history: %v", err)
		}
	}
}

func assertSyncBlockBackfill(t *testing.T, ctx context.Context, conn *pgx.Conn, routeID uuid.UUID) {
	t.Helper()
	var count, currentActive int
	err := conn.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (
			WHERE block.route_id = $1 AND block.route_revision_id = route.current_public_revision_id
			AND block.lifted_at IS NULL)
		FROM route_sync_blocks AS block JOIN routes AS route ON route.id = block.route_id`, routeID).
		Scan(&count, &currentActive)
	if err != nil || count != 1 || currentActive != 1 {
		t.Fatalf("backfill = %d blocks, %d current active: %v", count, currentActive, err)
	}
}

func assertSyncBlockConstraints(t *testing.T, ctx context.Context, conn *pgx.Conn, f syncedSchemaFixture) {
	t.Helper()
	insert := "INSERT INTO route_sync_blocks (route_revision_id, route_id) VALUES "
	// Lifted rows stay outside the active index, so only the named constraint
	// can reject them.
	insertLifted := "INSERT INTO route_sync_blocks (route_revision_id, route_id, lifted_at, lifted_by, lift_reason, lifted_through_revision) VALUES "
	lifted := ", now(), 'editora', 'motivo', 3)"
	lift := "UPDATE route_sync_blocks SET "
	cases := []struct{ name, query, constraint string }{
		{"second active", insert + "(" + f.revisionOf(f.synced, 1) + ", " + quoted(f.synced) + ")", "route_sync_blocks_active"},
		{"no identity", insert + "(" + f.revisionOf(f.manual, 1) + ", " + quoted(f.manual) + ")", "route_sync_blocks_route_id_fkey"},
		{"no withdrawal", insertLifted + "(" + f.revisionOf(f.synced, 3) + ", " + quoted(f.synced) + lifted, "route_sync_blocks_route_revision_id_fkey"},
		{"another route's revision", insertLifted + "(" + f.revisionOf(f.synced, 1) + ", " + quoted(f.bare) + lifted, "route_sync_blocks_route_revision_id_route_id_fkey"},
		{"second block of a revision", insertLifted + "(" + f.revisionOf(f.synced, 2) + ", " + quoted(f.synced) + lifted, "route_sync_blocks_pkey"},
		{"partial lift", lift + "lifted_at = now()", "route_sync_blocks_lift"},
		{"lift without reason", lift + "lifted_at = now(), lifted_by = 'editora', lifted_through_revision = 2", "route_sync_blocks_lift"},
		{"blank actor", lift + "lifted_at = now(), lifted_by = ' ', lift_reason = 'motivo', lifted_through_revision = 2", "route_sync_blocks_lifted_by_check"},
		{"blank reason", lift + "lifted_at = now(), lifted_by = 'editora', lift_reason = ' ', lifted_through_revision = 2", "route_sync_blocks_lift_reason_check"},
		{"invalid revision", lift + "lifted_at = now(), lifted_by = 'editora', lift_reason = 'motivo', lifted_through_revision = 0", "route_sync_blocks_lifted_through_revision_check"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := conn.Exec(ctx, tc.query)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.ConstraintName != tc.constraint {
				t.Fatalf("got %v, want violation of %s", err, tc.constraint)
			}
		})
	}
}

func assertSyncBlockLift(t *testing.T, ctx context.Context, conn *pgx.Conn, f syncedSchemaFixture) {
	t.Helper()
	if _, err := conn.Exec(ctx, `
		UPDATE route_sync_blocks SET lifted_at = now(), lifted_by = 'editora',
			lift_reason = 'motivo', lifted_through_revision = 3 WHERE route_id = $1`, f.synced); err != nil {
		t.Fatalf("lift the active block: %v", err)
	}
	if _, err := conn.Exec(ctx, `
		INSERT INTO route_sync_blocks (route_revision_id, route_id)
		SELECT id, route_id FROM route_revisions WHERE route_id = $1 AND revision_number = 1`, f.synced); err != nil {
		t.Fatalf("insert a block alongside lifted history: %v", err)
	}
}
