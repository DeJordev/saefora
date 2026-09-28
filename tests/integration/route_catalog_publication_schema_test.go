//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestRouteCatalogPublicationMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "18")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer conn.Close(ctx)

	decisions := []string{"route_publication_decisions"}
	assertTablesExist(t, ctx, conn, decisions, true)
	assertMigrationVersion(t, ctx, conn, 18)

	runGooseCommand(t, dispURL, "down-to", "17")
	assertMigrationVersion(t, ctx, conn, 17)
	assertTablesExist(t, ctx, conn, decisions, false)
	assertTablesExist(t, ctx, conn, []string{"routes", "route_target_stagings", "route_target_references"}, true)

	runGooseCommand(t, dispURL, "up-to", "18")
	assertMigrationVersion(t, ctx, conn, 18)
	assertTablesExist(t, ctx, conn, decisions, true)
}

// TestRouteCatalogPublicationSchemaConstraints proves the ownership and
// uniqueness PostgreSQL enforces on publication decisions independently of
// the adapter. Each statement runs in its own rolled-back transaction.
func TestRouteCatalogPublicationSchemaConstraints(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	track := "SRID=4326;LINESTRING(-7.811 42.311, -7.809 42.313, -7.807 42.315)"
	routeID, revID := insertDraftWithWKT(t, pool, track, "publication-schema", 600)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })
	unstagedRoute, unstagedRev := insertDraftWithWKT(t, pool, "SRID=4326;LINESTRING(-7.821 42.321, -7.819 42.323)", "publication-schema-unstaged", 300)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, unstagedRoute) })

	seed := func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO route_target_stagings (route_revision_id, route_id, status, created_at, ready_at)
			VALUES ($1, $2, 'ready', now(), now())`, revID, routeID)
		return err
	}
	insert := `INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at) `
	rejected := map[string]string{
		"second decision for a revision": insert + `SELECT route_id, $1, 'published', 'editora', now() FROM route_revisions WHERE id = $1 UNION ALL SELECT route_id, $1, 'published', 'revisor', now() FROM route_revisions WHERE id = $1`,
		"revision of another route":      insert + `VALUES (gen_random_uuid(), $1, 'published', 'editora', now())`,
		"unknown outcome":                insert + `SELECT route_id, $1, 'failed', 'editora', now() FROM route_revisions WHERE id = $1`,
		"blank actor":                    insert + `SELECT route_id, $1, 'published', ' ', now() FROM route_revisions WHERE id = $1`,
		"missing decision time":          insert + `SELECT route_id, $1, 'published', 'editora', NULL FROM route_revisions WHERE id = $1`,
	}
	for name, statement := range rejected {
		t.Run(name, func(t *testing.T) {
			assertRejectedAfterSeed(t, pool, seed, statement, revID)
		})
	}
	t.Run("revision without staging", func(t *testing.T) {
		statement := insert + `SELECT route_id, $1, 'published', 'editora', now() FROM route_revisions WHERE id = $1`
		assertRejectedAfterSeed(t, pool, func(pgx.Tx) error { return nil }, statement, unstagedRev)
	})
	t.Run("valid decision", func(t *testing.T) {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := seed(tx); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, insert+`VALUES ($1, $2, 'published', 'editora', now())`, routeID, revID); err != nil {
				return err
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatalf("valid decision rejected: %v", err)
		}
	})
}
