// Package database provides PostgreSQL-backed runtime dependencies.
package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const latestAppliedGooseVersionQuery = `
	WITH current_migrations AS (
		SELECT DISTINCT ON (version_id) version_id, is_applied
		FROM goose_db_version
		ORDER BY version_id, id DESC
	)
	SELECT version_id
	FROM current_migrations
	WHERE is_applied
	ORDER BY version_id DESC
	LIMIT 1
`

type queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Checker reports whether PostgreSQL has the migration version embedded in the API.
type Checker struct {
	pool            queryer
	close           func()
	expectedVersion int64
}

// New creates a Checker without connecting to PostgreSQL.
func New(ctx context.Context, databaseURL string, expectedVersion int64) (*Checker, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse PostgreSQL pool configuration: %w", err)
	}
	config.MinConns = 0
	config.MinIdleConns = 0

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL pool: %w", err)
	}

	checker := newChecker(pool, expectedVersion)
	checker.close = pool.Close
	return checker, nil
}

func newChecker(pool queryer, expectedVersion int64) *Checker {
	return &Checker{
		pool:            pool,
		expectedVersion: expectedVersion,
	}
}

// Close releases the checker database resources.
func (c *Checker) Close() {
	if c.close != nil {
		c.close()
	}
}

// Ready reports whether PostgreSQL's current Goose version matches the API build.
func (c *Checker) Ready(ctx context.Context) error {
	var actualVersion int64
	if err := c.pool.QueryRow(ctx, latestAppliedGooseVersionQuery).Scan(&actualVersion); err != nil {
		return fmt.Errorf("read PostgreSQL Goose version: %w", err)
	}
	if actualVersion != c.expectedVersion {
		return fmt.Errorf("PostgreSQL Goose version %d does not match expected version %d", actualVersion, c.expectedVersion)
	}

	return nil
}
