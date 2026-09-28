package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// stagingCloseTimeout bounds closing the dedicated staging connection after
// the caller's context has ended.
const stagingCloseTimeout = 5 * time.Second

// Session-level advisory lock serializing all target staging, cancellation
// and retirement of one revision. The key hashes a namespaced revision id; a
// hash collision only serializes two unrelated revisions, never merges them.
const (
	lockStagingQuery = `SELECT pg_advisory_lock(hashtextextended('routecatalog.target_staging:' || $1::bigint::text, 0))`
	revisionIDQuery  = `SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = $2`
)

// WithRevision implements staging.Store. Its dedicated connection holds the
// advisory lock for the whole of fn without occupying a pool slot needed by
// registry calls. Each session write commits on its own. Closing the connection
// releases the lock, including when the caller's context has ended.
func (s *Store) WithRevision(
	ctx context.Context,
	routeID uuid.UUID,
	revisionNumber int,
	fn func(context.Context, staging.Session) error,
) error {
	conn, err := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig)
	if err != nil {
		return staging.Failure(staging.ErrStorageFailure, fmt.Errorf("connect staging session: %w", err))
	}
	defer closeStagingConn(ctx, conn)

	var revisionID int64
	err = conn.QueryRow(ctx, revisionIDQuery, pgtype.UUID{Bytes: routeID, Valid: true}, int32(revisionNumber)).Scan(&revisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return staging.ErrNotFound
	}
	if err != nil {
		return staging.Failure(staging.ErrStorageFailure, fmt.Errorf("resolve staging revision: %w", err))
	}
	if _, err := conn.Exec(ctx, lockStagingQuery, revisionID); err != nil {
		return staging.Failure(staging.ErrStorageFailure, fmt.Errorf("lock staging revision: %w", err))
	}

	return fn(ctx, &stagingSession{conn: conn, routeID: routeID, revisionID: revisionID})
}

func closeStagingConn(ctx context.Context, conn *pgx.Conn) {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stagingCloseTimeout)
	defer cancel()
	_ = conn.Close(closeCtx)
}
