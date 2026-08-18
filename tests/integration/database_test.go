//go:build integration

package integration_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDevelopmentDatabaseHasExpectedPlatform(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL is required for integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()

	var serverVersion int
	if err := pool.QueryRow(ctx, "SELECT current_setting('server_version_num')::integer").Scan(&serverVersion); err != nil {
		t.Fatalf("query PostgreSQL version: %v", err)
	}
	if serverVersion < 180000 || serverVersion >= 190000 {
		t.Fatalf("expected PostgreSQL 18.x, got server_version_num %d", serverVersion)
	}

	var postGISVersion string
	if err := pool.QueryRow(ctx, "SELECT postgis_lib_version()").Scan(&postGISVersion); err != nil {
		t.Fatalf("query PostGIS version: %v", err)
	}
	if !strings.HasPrefix(postGISVersion, "3.6.") {
		t.Fatalf("expected PostGIS 3.6.x, got %q", postGISVersion)
	}

	var migrationVersion int64
	var applied bool
	if err := pool.QueryRow(ctx, `
		SELECT version_id, is_applied
		FROM goose_db_version
		ORDER BY id DESC
		LIMIT 1
	`).Scan(&migrationVersion, &applied); err != nil {
		t.Fatalf("query Goose schema version: %v", err)
	}
	if migrationVersion != 1 || !applied {
		t.Fatalf("expected applied schema version 1, got version=%d applied=%t", migrationVersion, applied)
	}
}
