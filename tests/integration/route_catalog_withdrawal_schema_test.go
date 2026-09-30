//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRouteCatalogWithdrawalMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "20")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer conn.Close(ctx)

	assertMigrationVersion(t, ctx, conn, 20)
	assertTablesExist(t, ctx, conn, []string{"route_withdrawal_decisions"}, true)

	runGooseCommand(t, dispURL, "down-to", "19")
	assertMigrationVersion(t, ctx, conn, 19)
	assertTablesExist(t, ctx, conn, []string{"route_withdrawal_decisions"}, false)
	assertTablesExist(t, ctx, conn, []string{"routes", "route_publication_decisions"}, true)

	runGooseCommand(t, dispURL, "up-to", "20")
	assertMigrationVersion(t, ctx, conn, 20)
	assertTablesExist(t, ctx, conn, []string{"route_withdrawal_decisions"}, true)
}

// TestRouteCatalogWithdrawalSchemaConstraints proves the withdrawal audit
// invariants PostgreSQL enforces independently of the adapter. Each statement
// runs in its own rolled-back transaction.
func TestRouteCatalogWithdrawalSchemaConstraints(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	routeID, rev := insertDraftWithWKT(t, pool, "SRID=4326;LINESTRING(-7.731 42.231, -7.729 42.233, -7.727 42.235)", "withdrawal-schema", 600)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })
	otherRoute, otherRev := insertDraftWithWKT(t, pool, "SRID=4326;LINESTRING(-7.741 42.241, -7.739 42.243)", "withdrawal-schema-other", 300)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, otherRoute) })

	// seed stages both revisions and publishes only the first.
	seed := func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO route_target_stagings (route_revision_id, route_id, status, created_at, ready_at)
			SELECT id, route_id, 'ready', now(), now() FROM route_revisions WHERE id IN ($1, $2)`, rev, otherRev); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at)
			SELECT route_id, id, 'published', 'editora', now() FROM route_revisions WHERE id = $1`, rev)
		return err
	}
	insert := `INSERT INTO route_withdrawal_decisions (route_id, route_revision_id, actor, reason, decided_at)
		SELECT $2::uuid, id, $3, $4, now() FROM route_revisions WHERE id = $1`
	twice := func(tx pgx.Tx) error {
		if err := seed(tx); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, insert, rev, routeID, "editora", "motivo")
		return err
	}
	for _, tc := range []struct {
		name string
		seed func(pgx.Tx) error
		args []any
	}{
		{"second withdrawal of a revision", twice, []any{rev, routeID, "revisor", "otro motivo"}},
		{"revision never published", seed, []any{otherRev, otherRoute, "editora", "motivo"}},
		{"revision of another route", seed, []any{rev, otherRoute, "editora", "motivo"}},
		{"blank actor", seed, []any{rev, routeID, " ", "motivo"}},
		{"blank reason", seed, []any{rev, routeID, "editora", "  "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := execRolledBack(ctx, pool, tc.seed, tc.args, insert)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || !strings.HasPrefix(pgErr.Code, "23") {
				t.Fatalf("statement = %v, want an integrity constraint violation", err)
			}
		})
	}
	t.Run("valid withdrawal of a published revision", func(t *testing.T) {
		err := execRolledBack(ctx, pool, seed, []any{rev, routeID, "editora", "motivo"}, insert)
		if !errors.Is(err, errRollback) {
			t.Fatalf("valid withdrawal rejected: %v", err)
		}
	})
}
