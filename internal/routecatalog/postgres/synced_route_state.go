package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

const findSyncedRouteQuery = `
SELECT i.route_id, ro.withdrawn_at IS NOT NULL,
       COALESCE(pub.revision_number, 0), COALESCE(pubs.content_sha256, ''),
       latest.revision_number, latest.content_sha256, latest.closed,
       COALESCE(w.source_withdrawn_through_revision, 0),
       GREATEST(w.source_withdrawn_through_revision, b.lifted_through_revision, 0),
       b.route_id IS NOT NULL AND b.lifted_at IS NULL
FROM route_source_identities i
JOIN routes ro ON ro.id = i.route_id
LEFT JOIN route_revisions pub ON pub.id = ro.current_public_revision_id
LEFT JOIN route_revision_sources pubs ON pubs.route_revision_id = pub.id
LEFT JOIN route_withdrawal_decisions w ON w.route_revision_id = ro.current_public_revision_id AND ro.withdrawn_at IS NOT NULL
LEFT JOIN route_sync_blocks b ON b.route_revision_id = w.route_revision_id
CROSS JOIN LATERAL (
	SELECT r.revision_number, s.content_sha256, COALESCE(st.status = 'closed', false) AS closed
	FROM route_revisions r
	JOIN route_revision_sources s ON s.route_revision_id = r.id
	LEFT JOIN route_target_stagings st ON st.route_revision_id = r.id
	WHERE r.route_id = i.route_id
	ORDER BY r.revision_number DESC
	LIMIT 1
) latest
WHERE i.provider = $1 AND i.source_key = $2`

// FindRoute implements syncedroute.Store. One statement reads one coherent
// state of the route.
func (s *Store) FindRoute(ctx context.Context, id syncedroute.Identity) (*syncedroute.KnownRoute, error) {
	var known syncedroute.KnownRoute
	var routeID pgtype.UUID
	err := s.pool.QueryRow(ctx, findSyncedRouteQuery, string(id.Provider), id.Key).Scan(
		&routeID, &known.Withdrawn,
		&known.Public.Number, &known.Public.ContentSHA256,
		&known.Latest.Number, &known.Latest.ContentSHA256, &known.LatestClosed,
		&known.SourceWithdrawnThrough, &known.RestoreAfter, &known.SyncBlocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find synced route: %w", err)
	}
	known.RouteID = routeID.Bytes
	return &known, nil
}

// checkSourceWithdrawal serializes admissions with withdrawals, so a record
// read before a source withdrawal cannot become the first restoration.
func checkSourceWithdrawal(ctx context.Context, tx pgx.Tx, q *generated.Queries, rev syncedroute.NewRevision) error {
	routeID := pgtype.UUID{Bytes: rev.RouteID, Valid: true}
	if _, err := q.LockPromotionRoute(ctx, routeID); err != nil {
		return fmt.Errorf("lock route for synced admission: %w", err)
	}
	var through int
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(w.source_withdrawn_through_revision, 0)
		FROM routes ro LEFT JOIN route_withdrawal_decisions w
		ON w.route_revision_id = ro.current_public_revision_id AND ro.withdrawn_at IS NOT NULL
		WHERE ro.id = $1`, routeID).Scan(&through)
	if err != nil {
		return fmt.Errorf("read source withdrawal for admission: %w", err)
	}
	if through != rev.SourceWithdrawnThrough {
		return publication.ErrConflict
	}
	return nil
}

// ListIdentities returns the source identities of every synced route of
// provider, whatever its state, in source key order.
func (s *Store) ListIdentities(ctx context.Context, provider syncedroute.Provider) ([]syncedroute.Identity, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT source_key FROM route_source_identities WHERE provider = $1 ORDER BY source_key`, string(provider))
	if err != nil {
		return nil, fmt.Errorf("list synced routes: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list synced routes: %w", err)
	}
	ids := make([]syncedroute.Identity, len(keys))
	for i, key := range keys {
		ids[i] = syncedroute.Identity{Provider: provider, Key: key}
	}
	return ids, nil
}
