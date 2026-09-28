package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// stagingUnlockTimeout bounds releasing a staging lock after the caller's
// context has ended.
const stagingUnlockTimeout = 5 * time.Second

// Session-level advisory lock serializing all target staging, cancellation
// and retirement of one revision. The key hashes a namespaced revision id; a
// hash collision only serializes two unrelated revisions, never merges them.
const (
	lockStagingQuery   = `SELECT pg_advisory_lock(hashtextextended('routecatalog.target_staging:' || $1::bigint::text, 0))`
	unlockStagingQuery = `SELECT pg_advisory_unlock(hashtextextended('routecatalog.target_staging:' || $1::bigint::text, 0))`
	revisionIDQuery    = `SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = $2`
)

// WithRevision implements staging.Store. It holds one pooled connection and
// the revision's advisory lock for the whole of fn, including its registry
// calls, while each session write commits on its own. No route or revision
// row lock is held, so a public-revision switch is never blocked by registry
// latency. A connection whose lock state is uncertain is closed rather than
// returned to the pool, which also releases the lock.
func (s *Store) WithRevision(
	ctx context.Context,
	routeID uuid.UUID,
	revisionNumber int,
	fn func(context.Context, staging.Session) error,
) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return staging.Failure(staging.ErrStorageFailure, fmt.Errorf("acquire staging connection: %w", err))
	}
	defer conn.Release()

	var revisionID int64
	err = conn.QueryRow(ctx, revisionIDQuery, pgtype.UUID{Bytes: routeID, Valid: true}, int32(revisionNumber)).Scan(&revisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return staging.ErrNotFound
	}
	if err != nil {
		return staging.Failure(staging.ErrStorageFailure, fmt.Errorf("resolve staging revision: %w", err))
	}
	if _, err := conn.Exec(ctx, lockStagingQuery, revisionID); err != nil {
		closeConn(ctx, conn)
		return staging.Failure(staging.ErrStorageFailure, fmt.Errorf("lock staging revision: %w", err))
	}
	defer unlockStaging(ctx, conn, revisionID)

	return fn(ctx, &stagingSession{conn: conn, routeID: routeID, revisionID: revisionID})
}

func unlockStaging(ctx context.Context, conn *pgxpool.Conn, revisionID int64) {
	unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stagingUnlockTimeout)
	defer cancel()
	var released bool
	if err := conn.QueryRow(unlockCtx, unlockStagingQuery, revisionID).Scan(&released); err != nil || !released {
		closeConn(unlockCtx, conn)
	}
}

// closeConn ends a connection whose session lock state is unknown; pgxpool
// discards a closed connection on release.
func closeConn(ctx context.Context, conn *pgxpool.Conn) {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stagingUnlockTimeout)
	defer cancel()
	_ = conn.Conn().Close(closeCtx)
}
