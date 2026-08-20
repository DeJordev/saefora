//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/db/migrations"
)

// latestAppliedVersionQuery deliberately mirrors latestAppliedGooseVersionQuery in
// internal/platform/database: for each version the most recent row wins, and only
// then is is_applied considered. A plain MAX(version_id) WHERE is_applied would
// report a version the API considers rolled back, letting the suite start against
// a database the API would refuse — the exact failure this guard exists to catch.
// The only intentional difference is COALESCE, so an empty table yields -1 instead
// of no rows.
const latestAppliedVersionQuery = `
	WITH current_migrations AS (
		SELECT DISTINCT ON (version_id) version_id, is_applied
		FROM goose_db_version
		ORDER BY version_id, id DESC
	)
	SELECT COALESCE(MAX(version_id), -1)
	FROM current_migrations
	WHERE is_applied
`

const rowsAboveVersionQuery = `SELECT COUNT(*) FROM goose_db_version WHERE version_id > $1`

const guardTimeout = 10 * time.Second

// TestMain aborts the whole suite when the local development database is not at
// the baseline every test assumes. The suite is local-only by design; the recovery
// sequence names the local Compose stack.
func TestMain(m *testing.M) {
	if err := verifyBaseline(); err != nil {
		fmt.Fprintf(os.Stderr,
			"integration suite precondition failed: %v\n"+
				"recover with:\n"+
				"  docker compose -f deploy/dev/compose.yaml down -v\n"+
				"  make dev-db\n"+
				"  make migrate\n",
			err,
		)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

func verifyBaseline() error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}

	expected, err := migrations.ExpectedVersion()
	if err != nil {
		return fmt.Errorf("resolve expected migration version: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), guardTimeout)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("configure database pool: %w", err)
	}
	defer pool.Close()

	var applied int64
	if err := pool.QueryRow(ctx, latestAppliedVersionQuery).Scan(&applied); err != nil {
		return fmt.Errorf("read applied migration version: %w", err)
	}
	if applied != expected {
		return fmt.Errorf("database is at migration version %d, expected %d", applied, expected)
	}

	var above int64
	if err := pool.QueryRow(ctx, rowsAboveVersionQuery, expected).Scan(&above); err != nil {
		return fmt.Errorf("count migration rows above version %d: %w", expected, err)
	}
	if above != 0 {
		return fmt.Errorf("found %d migration row(s) above version %d", above, expected)
	}

	return nil
}
