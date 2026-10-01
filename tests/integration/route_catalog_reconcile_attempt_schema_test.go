//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRouteCatalogReconcileAttemptMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "22")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer conn.Close(ctx)

	assertMigrationVersion(t, ctx, conn, 22)
	assertTablesExist(t, ctx, conn, []string{"route_reconciliation_attempts"}, true)

	runGooseCommand(t, dispURL, "down-to", "21")
	assertMigrationVersion(t, ctx, conn, 21)
	assertTablesExist(t, ctx, conn, []string{"route_reconciliation_attempts"}, false)
	assertTablesExist(t, ctx, conn, []string{"routes", "route_withdrawal_decisions"}, true)

	runGooseCommand(t, dispURL, "up-to", "22")
	assertMigrationVersion(t, ctx, conn, 22)
	assertTablesExist(t, ctx, conn, []string{"route_reconciliation_attempts"}, true)
}

func TestRouteCatalogReconcileAttempt_EqualInstantsAdvanceAndRejectUnknownRevision(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	routeID, revisionID := insertDraftWithWKT(t, pool, "SRID=4326;LINESTRING(-7.701 42.201,-7.702 42.202)", "reconcile-attempt", 300)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })
	store := postgres.NewStore(pool)
	at := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	var previous int64
	for range 3 {
		if err := store.RecordReconciliationAttempt(ctx, revisionID, at); err != nil {
			t.Fatalf("record attempt: %v", err)
		}
		var order int64
		var recorded time.Time
		if err := pool.QueryRow(ctx, `SELECT attempt_order,attempted_at FROM route_reconciliation_attempts WHERE route_revision_id=$1`, revisionID).Scan(&order, &recorded); err != nil {
			t.Fatal(err)
		}
		if order <= previous || !recorded.Equal(at) {
			t.Fatalf("order=%d previous=%d at=%v; want increasing order at the same instant", order, previous, recorded)
		}
		previous = order
	}
	err := store.RecordReconciliationAttempt(ctx, -1, at)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("unknown revision: %v; want foreign-key violation", err)
	}
}
