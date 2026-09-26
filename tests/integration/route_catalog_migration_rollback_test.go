//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func runGooseCommand(t *testing.T, dbURL string, command ...string) {
	t.Helper()
	args := append([]string{"tool", "goose", "-dir", "db/migrations", "postgres", dbURL}, command...)
	cmd := exec.Command("go", args...)
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("goose %s failed: %v\n%s", command, err, out)
	}
}

func parseDatabaseURL(t *testing.T) (maintURL, dispURL, dbName string) {
	t.Helper()
	rawURL := os.Getenv("DATABASE_URL")
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}

	maintenance := *parsed
	maintenance.Path = "/postgres"
	dbName = fmt.Sprintf("saefora_test_rc03_%d", time.Now().UnixNano())
	disposable := *parsed
	disposable.Path = "/" + dbName
	return maintenance.String(), disposable.String(), dbName
}

func tableExists(ctx context.Context, conn *pgx.Conn, tableName string) (bool, error) {
	var exists bool
	err := conn.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = $1
		)
	`, tableName).Scan(&exists)
	return exists, err
}

func indexExists(ctx context.Context, conn *pgx.Conn, indexName string) (bool, error) {
	var exists bool
	err := conn.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = $1
		)
	`, indexName).Scan(&exists)
	return exists, err
}

func assertTablesExist(t *testing.T, ctx context.Context, conn *pgx.Conn, tables []string, wantExist bool) {
	t.Helper()
	for _, tbl := range tables {
		exists, err := tableExists(ctx, conn, tbl)
		if err != nil {
			t.Fatalf("check table %s existence: %v", tbl, err)
		}
		if exists != wantExist {
			t.Fatalf("expected table %q exists=%v, got %v", tbl, wantExist, exists)
		}
	}
}

func assertIndexExists(t *testing.T, ctx context.Context, conn *pgx.Conn, indexName string, wantExist bool) {
	t.Helper()
	exists, err := indexExists(ctx, conn, indexName)
	if err != nil {
		t.Fatalf("check index %s existence: %v", indexName, err)
	}
	if exists != wantExist {
		t.Fatalf("expected index %q exists=%v, got %v", indexName, wantExist, exists)
	}
}

func assertMigrationVersion(t *testing.T, ctx context.Context, conn *pgx.Conn, want int64) {
	t.Helper()
	var got int64
	if err := conn.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version`).Scan(&got); err != nil {
		t.Fatalf("read migration version: %v", err)
	}
	if got != want {
		t.Fatalf("expected migration version %d, got %d", want, got)
	}
}

func createDisposableDatabase(t *testing.T, maintURL, dbName string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	maintConn, err := pgx.Connect(ctx, maintURL)
	if err != nil {
		t.Fatalf("connect to maintenance database: %v", err)
	}
	defer maintConn.Close(ctx)

	if _, err := maintConn.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", dbName)); err != nil {
		t.Fatalf("create disposable database %s: %v", dbName, err)
	}
	t.Cleanup(func() { dropDisposableDatabase(t, maintURL, dbName) })
}

// dropDisposableDatabase opens its own connection because it runs as a test
// cleanup, after the connection that created the database has been closed.
func dropDisposableDatabase(t *testing.T, maintURL, dbName string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, maintURL)
	if err != nil {
		t.Errorf("connect to maintenance database: %v", err)
		return
	}
	defer conn.Close(ctx)

	if _, err := conn.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName)); err != nil {
		t.Errorf("drop disposable database %s: %v", dbName, err)
	}
}

// assertDatabaseDropped fails the test when the disposable database outlives
// its cleanup. Register it before createDisposableDatabase so that, as
// cleanups run in reverse order, it observes the state after the drop.
func assertDatabaseDropped(t *testing.T, maintURL, dbName string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, maintURL)
	if err != nil {
		t.Errorf("connect to maintenance database: %v", err)
		return
	}
	defer conn.Close(ctx)

	var exists bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, dbName).Scan(&exists); err != nil {
		t.Errorf("check disposable database %s: %v", dbName, err)
		return
	}
	if exists {
		t.Errorf("disposable database %s still exists after cleanup", dbName)
	}
}

func columnExists(ctx context.Context, conn *pgx.Conn, tableName, columnName string) (bool, error) {
	var exists bool
	err := conn.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2
		)
	`, tableName, columnName).Scan(&exists)
	return exists, err
}

func assertColumnsExist(t *testing.T, ctx context.Context, conn *pgx.Conn, table string, columns []string, wantExist bool) {
	t.Helper()
	for _, col := range columns {
		exists, err := columnExists(ctx, conn, table, col)
		if err != nil {
			t.Fatalf("check column %s.%s existence: %v", table, col, err)
		}
		if exists != wantExist {
			t.Fatalf("expected column %s.%s exists=%v, got %v", table, col, wantExist, exists)
		}
	}
}

func TestRouteCatalogMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)

	// 1. Run migrations Up on disposable database.
	runGooseCommand(t, dispURL, "up")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dispConn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer dispConn.Close(ctx)

	routeTables := []string{"routes", "route_revisions"}
	assertTablesExist(t, ctx, dispConn, routeTables, true)
	assertIndexExists(t, ctx, dispConn, "route_revisions_track_idx", true)

	// 2. Roll back to the version before migration 12, whatever migrations
	// follow it.
	runGooseCommand(t, dispURL, "down-to", "11")
	assertMigrationVersion(t, ctx, dispConn, 11)

	assertTablesExist(t, ctx, dispConn, routeTables, false)
	assertIndexExists(t, ctx, dispConn, "route_revisions_track_idx", false)
	assertTablesExist(t, ctx, dispConn, []string{"forecast_prune_jobs"}, true)

	// 3. Reapply goose Up.
	runGooseCommand(t, dispURL, "up")
	assertTablesExist(t, ctx, dispConn, routeTables, true)
}

func TestRouteCatalogEditorialMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)

	// 1. Run all migrations up to date.
	runGooseCommand(t, dispURL, "up")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dispConn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer dispConn.Close(ctx)

	editorialCols := []string{
		"name_gl", "short_description_gl",
		"name_es", "short_description_es", "spanish_review_status",
		"author", "rights_basis", "rights_description",
		"public_attribution", "permission_evidence_reference",
		"rights_reviewed_at", "rights_review_status",
		"access_reviewed_at", "access_review_status",
		"permission_expires_at", "intended_duration_minutes",
		"editorial_ascent_m", "editorial_ascent_source",
	}

	assertTablesExist(t, ctx, dispConn, []string{"route_revision_points"}, true)
	assertIndexExists(t, ctx, dispConn, "route_revision_points_rev_idx", true)
	assertColumnsExist(t, ctx, dispConn, "route_revisions", editorialCols, true)

	// 2. Roll back only migration 13 (down to 12).
	runGooseCommand(t, dispURL, "down-to", "12")
	assertMigrationVersion(t, ctx, dispConn, 12)

	assertTablesExist(t, ctx, dispConn, []string{"route_revision_points"}, false)
	assertIndexExists(t, ctx, dispConn, "route_revision_points_rev_idx", false)
	assertColumnsExist(t, ctx, dispConn, "route_revisions", editorialCols, false)

	// Migration 12 base tables must remain intact.
	assertTablesExist(t, ctx, dispConn, []string{"routes", "route_revisions"}, true)
	assertIndexExists(t, ctx, dispConn, "route_revisions_track_idx", true)

	// 3. Reapply goose Up.
	runGooseCommand(t, dispURL, "up")
	assertTablesExist(t, ctx, dispConn, []string{"route_revision_points"}, true)
	assertIndexExists(t, ctx, dispConn, "route_revision_points_rev_idx", true)
	assertColumnsExist(t, ctx, dispConn, "route_revisions", editorialCols, true)
}
