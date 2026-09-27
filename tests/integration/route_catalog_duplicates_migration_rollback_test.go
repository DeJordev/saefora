//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestRouteCatalogDuplicatesMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)

	// 1. Run migrations up to version 15.
	runGooseCommand(t, dispURL, "up-to", "15")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dispConn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer dispConn.Close(ctx)

	dupCols := []string{
		"resolved_into_revision_id",
		"derived_from_revision_id",
		"duplicate_resolution_id",
	}

	assertTablesExist(t, ctx, dispConn, []string{"route_duplicate_resolutions"}, true)
	assertIndexExists(t, ctx, dispConn, "route_duplicate_resolutions_source_idx", true)
	assertColumnsExist(t, ctx, dispConn, "route_revisions", dupCols, true)
	assertMigrationVersion(t, ctx, dispConn, 15)

	// 2. Roll back only migration 15 (down to 14).
	runGooseCommand(t, dispURL, "down-to", "14")
	assertMigrationVersion(t, ctx, dispConn, 14)

	assertTablesExist(t, ctx, dispConn, []string{"route_duplicate_resolutions"}, false)
	assertIndexExists(t, ctx, dispConn, "route_duplicate_resolutions_source_idx", false)
	assertColumnsExist(t, ctx, dispConn, "route_revisions", dupCols, false)

	// Migration 14 and earlier tables and columns must remain intact.
	assertTablesExist(t, ctx, dispConn, []string{"routes", "route_revisions", "route_revision_points"}, true)
	assertIndexExists(t, ctx, dispConn, "route_revisions_track_idx", true)
	assertIndexExists(t, ctx, dispConn, "route_revision_points_rev_idx", true)

	// 3. Reapply migrations up to 15.
	runGooseCommand(t, dispURL, "up-to", "15")
	assertMigrationVersion(t, ctx, dispConn, 15)
	assertTablesExist(t, ctx, dispConn, []string{"route_duplicate_resolutions"}, true)
	assertIndexExists(t, ctx, dispConn, "route_duplicate_resolutions_source_idx", true)
	assertColumnsExist(t, ctx, dispConn, "route_revisions", dupCols, true)
}
