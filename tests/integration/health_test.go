//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReadinessTracksTheEmbeddedMigrationVersion(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	expected := expectedVersion(t)

	tests := map[string]struct {
		version int64
		assert  func(t *testing.T, response *httptest.ResponseRecorder)
	}{
		"ready when the schema matches the binary": {
			version: expected,
			assert: func(t *testing.T, response *httptest.ResponseRecorder) {
				assertHealthResponse(t, response, http.StatusOK, readyBody)
			},
		},
		"unavailable when the schema is behind the binary": {
			version: expected + 1,
			assert:  assertUnavailable,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			test.assert(t, serve(t, newHealthHandler(t, databaseURL, test.version), readyPath))
		})
	}
}

func TestReadinessRejectsASchemaAheadOfTheBinary(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	expected := expectedVersion(t)
	ahead := expected + 1

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	// Registered before the DELETE cleanup on purpose: t.Cleanup runs LIFO, so the
	// row is removed while the pool is still open. A deferred pool.Close() would
	// run first and leave the row behind.
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx,
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES ($1, true)`, ahead,
	); err != nil {
		t.Fatalf("insert migration version ahead of the binary: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelCleanup()

		if _, err := pool.Exec(cleanupCtx,
			`DELETE FROM goose_db_version WHERE version_id = $1`, ahead,
		); err != nil {
			t.Fatalf("remove migration version ahead of the binary: %v", err)
		}
	})

	assertUnavailable(t, serve(t, newHealthHandler(t, databaseURL, expected), readyPath))
}

func TestUnavailableWhenPostgreSQLIsUnreachable(t *testing.T) {
	handler := newHealthHandler(t, unreachableDatabaseURL(t), expectedVersion(t))

	assertUnavailable(t, serve(t, handler, readyPath))
}

// Liveness answers without dependency I/O, so an unreachable PostgreSQL must not
// affect it. Proving both probes against the same handler keeps the distinction
// from resting on separate, possibly divergent setups.
func TestLivenessSucceedsWhilePostgreSQLIsUnreachable(t *testing.T) {
	handler := newHealthHandler(t, unreachableDatabaseURL(t), expectedVersion(t))

	assertHealthResponse(t, serve(t, handler, livePath), http.StatusOK, liveBody)
}
