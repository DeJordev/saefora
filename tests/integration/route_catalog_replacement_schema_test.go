//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRouteCatalogReplacementMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "19")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer conn.Close(ctx)

	assertMigrationVersion(t, ctx, conn, 19)
	assertColumnsExist(t, ctx, conn, "routes", []string{"withdrawn_at"}, true)
	assertColumnsExist(t, ctx, conn, "route_publication_decisions", []string{"replaced_revision_id"}, true)

	runGooseCommand(t, dispURL, "down-to", "18")
	assertMigrationVersion(t, ctx, conn, 18)
	assertColumnsExist(t, ctx, conn, "routes", []string{"withdrawn_at"}, false)
	assertColumnsExist(t, ctx, conn, "route_publication_decisions", []string{"replaced_revision_id"}, false)
	assertTablesExist(t, ctx, conn, []string{"routes", "route_target_stagings", "route_publication_decisions"}, true)

	runGooseCommand(t, dispURL, "up-to", "19")
	assertMigrationVersion(t, ctx, conn, 19)
	assertColumnsExist(t, ctx, conn, "routes", []string{"withdrawn_at"}, true)
	assertColumnsExist(t, ctx, conn, "route_publication_decisions", []string{"replaced_revision_id"}, true)
}

// TestRouteCatalogReplacementSchemaConstraints proves the replacement and
// withdrawal invariants PostgreSQL enforces independently of the adapter.
// Each statement runs in its own rolled-back transaction.
func TestRouteCatalogReplacementSchemaConstraints(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	routeID, oldRev := insertDraftWithWKT(t, pool, "SRID=4326;LINESTRING(-7.831 42.331, -7.829 42.333, -7.827 42.335)", "replacement-schema", 600)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })
	otherRoute, otherRev := insertDraftWithWKT(t, pool, "SRID=4326;LINESTRING(-7.841 42.341, -7.839 42.343)", "replacement-schema-other", 300)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, otherRoute) })
	var newRev int64
	err := pool.QueryRow(ctx, `
		INSERT INTO route_revisions (route_id, revision_number, source, raw_gpx, track, distance_m)
		SELECT route_id, 2, source, raw_gpx, track, distance_m FROM route_revisions WHERE id = $1
		RETURNING id`, oldRev).Scan(&newRev)
	if err != nil {
		t.Fatalf("insert revision 2: %v", err)
	}

	// seed publishes the old revision and stages the new and other revisions.
	seed := func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO route_target_stagings (route_revision_id, route_id, status, created_at, ready_at)
			SELECT id, route_id, 'ready', now(), now() FROM route_revisions WHERE id IN ($1, $2, $3)`, oldRev, newRev, otherRev)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at)
			SELECT route_id, id, 'published', 'editora', now() FROM route_revisions WHERE id IN ($1, $2)`, oldRev, otherRev)
		return err
	}
	insert := `INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at, replaced_revision_id)
		SELECT route_id, id, 'published', 'editora', now(), $2 FROM route_revisions WHERE id = $1`
	unpublishOld := func(tx pgx.Tx) error {
		if err := seed(tx); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM route_publication_decisions WHERE route_revision_id = $1`, oldRev)
		return err
	}
	for _, tc := range []struct {
		name      string
		seed      func(pgx.Tx) error
		statement string
		args      []any
	}{
		{"replaces itself", seed, insert, []any{newRev, newRev}},
		{"replaces a never published revision", unpublishOld, insert, []any{newRev, oldRev}},
		{"replaces a revision of another route", seed, insert, []any{newRev, otherRev}},
		{"withdrawn without a public revision", seed,
			`UPDATE routes SET withdrawn_at = now(), current_public_revision_id = NULL WHERE id = (SELECT route_id FROM route_revisions WHERE id = $1)`, []any{oldRev}},
		{"retirement on an open staging", seed,
			`UPDATE route_target_stagings SET status = 'staging', ready_at = NULL, retirement_status = 'pending' WHERE route_revision_id = $1`, []any{oldRev}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := execRolledBack(ctx, pool, tc.seed, tc.args, tc.statement)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || !strings.HasPrefix(pgErr.Code, "23") {
				t.Fatalf("statement = %v, want an integrity constraint violation", err)
			}
		})
	}
	t.Run("valid replacement, withdrawal and released staging", func(t *testing.T) {
		err := execRolledBack(ctx, pool, seed, []any{oldRev, newRev},
			`INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at, replaced_revision_id)
			SELECT route_id, $2, 'published', 'editora', now(), $1 FROM route_revisions WHERE id = $1`,
			`UPDATE routes SET current_public_revision_id = $2, withdrawn_at = now() WHERE id = (SELECT route_id FROM route_revisions WHERE id = $1)`,
			`UPDATE route_target_stagings SET retirement_status = 'pending' WHERE route_revision_id = $1 AND $2::bigint IS NOT NULL`)
		if !errors.Is(err, errRollback) {
			t.Fatalf("valid replacement rejected: %v", err)
		}
	})
}

// execRolledBack runs seed and then each statement with args in one
// transaction that is always rolled back. It returns errRollback when every
// statement succeeded, and the first failure otherwise.
func execRolledBack(ctx context.Context, pool *pgxpool.Pool, seed func(pgx.Tx) error, args []any, statements ...string) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := seed(tx); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
		for _, statement := range statements {
			if _, err := tx.Exec(ctx, statement, args...); err != nil {
				return err
			}
		}
		return errRollback
	})
}
