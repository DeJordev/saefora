//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func runGooseCommand(t *testing.T, dbURL string, command string) {
	t.Helper()
	cmd := exec.Command("go", "tool", "goose", "-dir", "db/migrations", "postgres", dbURL, command)
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("goose %s failed: %v\n%s", command, err, out)
	}
}

func parseDatabaseURL(t *testing.T) (*url.URL, string, string) {
	t.Helper()
	rawURL := os.Getenv("DATABASE_URL")
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}

	maintenance := *parsed
	maintenance.Path = "/postgres"
	dbName := fmt.Sprintf("saefora_test_rc03_%d", time.Now().UnixNano())
	disposable := *parsed
	disposable.Path = "/" + dbName
	return parsed, maintenance.String(), disposable.String()
}

func extractDatabaseName(dispURL string) string {
	dbName := dispURL[strings.LastIndex(dispURL, "/")+1:]
	if idx := strings.Index(dbName, "?"); idx != -1 {
		return dbName[:idx]
	}
	return dbName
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
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = maintConn.Exec(cleanupCtx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
	})
}

func TestRouteCatalogMigrationRollbackAndReapply(t *testing.T) {
	_, maintURL, dispURL := parseDatabaseURL(t)
	dbName := extractDatabaseName(dispURL)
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

	// 2. Run goose Down (rolls back migration 12).
	runGooseCommand(t, dispURL, "down")

	assertTablesExist(t, ctx, dispConn, routeTables, false)
	assertIndexExists(t, ctx, dispConn, "route_revisions_track_idx", false)
	assertTablesExist(t, ctx, dispConn, []string{"forecast_prune_jobs"}, true)

	// 3. Reapply goose Up.
	runGooseCommand(t, dispURL, "up")
	assertTablesExist(t, ctx, dispConn, routeTables, true)
}
