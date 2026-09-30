package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

var _ staging.Store = (*Store)(nil)

// listExpiredStagingsQuery finds open stagings of revisions that are not the
// route's public revision, were never released from publication and whose
// permission ended at or before $1.
const listExpiredStagingsQuery = `
SELECT r.route_id, r.revision_number
FROM route_target_stagings s
JOIN route_revisions r ON r.id = s.route_revision_id
JOIN routes ro ON ro.id = r.route_id
WHERE s.status IN ('staging', 'ready') AND s.retirement_status IS NULL
  AND r.permission_expires_at <= $1
  AND ro.current_public_revision_id IS DISTINCT FROM r.id
ORDER BY r.permission_expires_at, r.id
LIMIT $2`

// ListExpiredStagings implements staging.Store.
func (s *Store) ListExpiredStagings(ctx context.Context, at time.Time, limit int) ([]staging.RevisionKey, error) {
	return s.listRevisionKeys(ctx, listExpiredStagingsQuery, at, limit)
}

// listPendingRetirementsQuery finds closed stagings and ready stagings
// released from publication whose retirement is pending. It orders
// never-retried work first, then the least recently attempted, so that one
// persistently failing revision cannot starve the others.
const listPendingRetirementsQuery = `
SELECT r.route_id, r.revision_number
FROM route_target_stagings s
JOIN route_revisions r ON r.id = s.route_revision_id
WHERE s.status IN ('closed', 'ready') AND s.retirement_status = 'pending'
ORDER BY s.last_retirement_attempt_at NULLS FIRST, s.route_revision_id
LIMIT $1`

// ListPendingRetirements implements staging.Store.
func (s *Store) ListPendingRetirements(ctx context.Context, limit int) ([]staging.RevisionKey, error) {
	return s.listRevisionKeys(ctx, listPendingRetirementsQuery, limit)
}

func (s *Store) listRevisionKeys(ctx context.Context, query string, args ...any) ([]staging.RevisionKey, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query staging scan: %w", err)
	}
	keys, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (staging.RevisionKey, error) {
		var routeID pgtype.UUID
		var number int32
		err := row.Scan(&routeID, &number)
		return staging.RevisionKey{RouteID: uuid.UUID(routeID.Bytes), RevisionNumber: int(number)}, err
	})
	if err != nil {
		return nil, fmt.Errorf("read staging scan: %w", err)
	}
	return keys, nil
}
