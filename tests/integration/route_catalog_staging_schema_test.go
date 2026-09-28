//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// errRollback ends a proof transaction that must leave nothing behind.
var errRollback = errors.New("rollback proof transaction")

func TestRouteCatalogStagingMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "17")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer conn.Close(ctx)

	stagingTables := []string{"route_target_stagings", "route_target_references"}
	assertTablesExist(t, ctx, conn, stagingTables, true)
	assertMigrationVersion(t, ctx, conn, 17)

	runGooseCommand(t, dispURL, "down-to", "16")
	assertMigrationVersion(t, ctx, conn, 16)
	assertTablesExist(t, ctx, conn, stagingTables, false)
	assertTablesExist(t, ctx, conn, []string{"route_revision_decisions", "route_revision_points"}, true)

	runGooseCommand(t, dispURL, "up-to", "17")
	assertMigrationVersion(t, ctx, conn, 17)
	assertTablesExist(t, ctx, conn, stagingTables, true)
}

// TestRouteCatalogStagingSchemaConstraints proves the ownership, identity and
// lifecycle invariants PostgreSQL enforces independently of the adapter.
// Each statement runs in its own rolled-back transaction after a valid seed.
func TestRouteCatalogStagingSchemaConstraints(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	track := "SRID=4326;LINESTRING(-7.801 42.301, -7.799 42.303, -7.797 42.305)"
	routeID, revID := insertDraftWithWKT(t, pool, track, "staging-schema", 600)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })
	mustExec(t, pool, `
		INSERT INTO route_revision_points (route_revision_id, ordinal, gpx_index)
		VALUES ($1, 0, 0), ($1, 1, 1), ($1, 2, 2)`, revID)

	seed := func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO route_target_stagings (route_revision_id, route_id, status, created_at)
			VALUES ($1, $2, 'staging', now())`, revID, routeID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO route_target_references (route_revision_id, ordinal, source_reference, latitude, longitude)
			VALUES ($1, 0, 'key-0', 42.301, -7.801)`, revID)
		return err
	}
	rejected := map[string]string{
		"reference without evaluation point": `INSERT INTO route_target_references (route_revision_id, ordinal, source_reference, latitude, longitude) VALUES ($1, 4, 'key-4', 42, -7)`,
		"reused source reference":            `INSERT INTO route_target_references (route_revision_id, ordinal, source_reference, latitude, longitude) VALUES ($1, 1, 'key-0', 42, -7)`,
		"duplicate ordinal":                  `INSERT INTO route_target_references (route_revision_id, ordinal, source_reference, latitude, longitude) VALUES ($1, 0, 'key-x', 42, -7)`,
		"second staging for a revision":      `INSERT INTO route_target_stagings (route_revision_id, route_id, status, created_at) SELECT $1, route_id, 'staging', now() FROM route_revisions WHERE id = $1`,
		"non-positive target revision":       `UPDATE route_target_references SET target_revision_id = 0, confirmed_at = now() WHERE route_revision_id = $1`,
		"target revision without time":       `UPDATE route_target_references SET target_revision_id = 9 WHERE route_revision_id = $1`,
		"ready without ready time":           `UPDATE route_target_stagings SET status = 'ready' WHERE route_revision_id = $1`,
		"closed without closure":             `UPDATE route_target_stagings SET status = 'closed' WHERE route_revision_id = $1`,
		"cancellation without actor":         `UPDATE route_target_stagings SET status = 'closed', closure_kind = 'cancelled', closed_at = now(), closure_recorded_at = now(), retirement_status = 'pending', cancellation_reason = 'x' WHERE route_revision_id = $1`,
		"expiry with an actor":               `UPDATE route_target_stagings SET status = 'closed', closure_kind = 'permission_expired', closed_at = now(), closure_recorded_at = now(), retirement_status = 'pending', cancelled_by = 'a', cancellation_reason = 'x' WHERE route_revision_id = $1`,
		"retired without time":               `UPDATE route_target_stagings SET status = 'closed', closure_kind = 'permission_expired', closed_at = now(), closure_recorded_at = now(), retirement_status = 'retired' WHERE route_revision_id = $1`,
		"retirement outcome without time":    `UPDATE route_target_references SET retirement_outcome = 'deactivated' WHERE route_revision_id = $1`,
		"unknown retirement outcome":         `UPDATE route_target_references SET retirement_outcome = 'deleted', retired_at = now() WHERE route_revision_id = $1`,
	}
	for name, statement := range rejected {
		t.Run(name, func(t *testing.T) {
			assertRejectedAfterSeed(t, pool, seed, statement, revID)
		})
	}
	t.Run("valid cancellation", func(t *testing.T) {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := seed(tx); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE route_target_stagings SET status = 'closed', closure_kind = 'cancelled', closed_at = now(), closure_recorded_at = now(), retirement_status = 'pending', cancelled_by = 'editora', cancellation_reason = 'Permiso retirado' WHERE route_revision_id = $1`, revID); err != nil {
				return err
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatalf("valid cancellation rejected: %v", err)
		}
	})
}

func assertRejectedAfterSeed(t *testing.T, pool *pgxpool.Pool, seed func(pgx.Tx) error, statement string, revID int64) {
	t.Helper()
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := seed(tx); err != nil {
			t.Fatalf("seed staging: %v", err)
		}
		if _, err := tx.Exec(ctx, statement, revID); err != nil {
			return err
		}
		return errRollback
	})
	if errors.Is(err, errRollback) {
		t.Fatal("statement was accepted")
	}
}
