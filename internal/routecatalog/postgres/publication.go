package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

const (
	// lockPromotionRevisionQuery is the transaction-level form of the staging
	// lock. It conflicts with the session-level lock that staging,
	// cancellation and retirement hold on the same key, and ends with the
	// transaction.
	lockPromotionRevisionQuery = `SELECT pg_advisory_xact_lock(hashtextextended('routecatalog.target_staging:' || $1::bigint::text, 0))`
	lockPromotionRouteQuery    = `SELECT 1 FROM routes WHERE id = $1 FOR UPDATE`
)

// WithPromotion implements publication.Store. It runs fn in one
// read-committed transaction on a dedicated connection that first takes the
// revision's staging lock and then the route row lock, so every read in fn
// sees the latest committed staging and route state. Review and duplicate
// decisions lock the same route row, and no operation takes the staging lock
// while holding a route row lock. The dedicated connection keeps a promotion
// waiting behind a staging from occupying a pool slot that the staging's
// registry calls need.
func (s *Store) WithPromotion(
	ctx context.Context,
	routeID uuid.UUID,
	revisionNumber int,
	fn func(context.Context, publication.Session) error,
) error {
	conn, err := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig)
	if err != nil {
		return publication.Failure(publication.ErrStorageFailure, fmt.Errorf("connect promotion session: %w", err))
	}
	defer closeStagingConn(ctx, conn)

	tx, err := conn.Begin(ctx)
	if err != nil {
		return publication.Failure(publication.ErrStorageFailure, fmt.Errorf("begin promotion: %w", err))
	}
	defer func() { _ = tx.Rollback(ctx) }()

	revisionID, err := lockPromotion(ctx, tx, routeID, revisionNumber)
	if err != nil {
		return err
	}
	if err := fn(ctx, &publicationSession{tx: tx, routeID: routeID, revisionID: revisionID}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return publication.Failure(publication.ErrStorageFailure, fmt.Errorf("commit promotion: %w", err))
	}
	return nil
}

func lockPromotion(ctx context.Context, tx pgx.Tx, routeID uuid.UUID, revisionNumber int) (int64, error) {
	var revisionID int64
	err := tx.QueryRow(ctx, revisionIDQuery, pgtype.UUID{Bytes: routeID, Valid: true}, int32(revisionNumber)).Scan(&revisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, publication.ErrNotFound
	}
	if err != nil {
		return 0, publication.Failure(publication.ErrStorageFailure, fmt.Errorf("resolve promotion revision: %w", err))
	}
	if _, err := tx.Exec(ctx, lockPromotionRevisionQuery, revisionID); err != nil {
		return 0, publication.Failure(publication.ErrStorageFailure, fmt.Errorf("lock promotion revision: %w", err))
	}
	var locked int
	if err := tx.QueryRow(ctx, lockPromotionRouteQuery, pgtype.UUID{Bytes: routeID, Valid: true}).Scan(&locked); err != nil {
		return 0, publication.Failure(publication.ErrStorageFailure, fmt.Errorf("lock promotion route: %w", err))
	}
	return revisionID, nil
}

// publicationSession implements publication.Session inside the promotion
// transaction; nothing it writes is visible unless that transaction commits.
type publicationSession struct {
	tx         pgx.Tx
	routeID    uuid.UUID
	revisionID int64
}

const loadPromotionQuery = `
SELECT r.revision_number, r.editorial_state, r.resolved_into_revision_id IS NOT NULL,
       COALESCE(ro.current_public_revision_id = r.id, false), ro.current_public_revision_id IS NOT NULL,
       r.permission_expires_at, ST_AsBinary(r.track)::bytea, d.id, d.actor, d.decided_at
FROM route_revisions r
JOIN routes ro ON ro.id = r.route_id
LEFT JOIN route_publication_decisions d ON d.route_revision_id = r.id
WHERE r.id = $1`

// Load reads the locked revision, its points, staging and publication decision.
func (s *publicationSession) Load(ctx context.Context) (publication.Candidate, error) {
	c := publication.Candidate{}
	c.ID, c.RouteID = s.revisionID, s.routeID
	var number int32
	var state string
	var expires, decidedAt pgtype.Timestamptz
	var decisionID pgtype.Int8
	var actor pgtype.Text
	var wkb []byte
	err := s.tx.QueryRow(ctx, loadPromotionQuery, s.revisionID).Scan(
		&number, &state, &c.Consumed, &c.Published, &c.RoutePublished, &expires, &wkb, &decisionID, &actor, &decidedAt)
	if err != nil {
		return publication.Candidate{}, fmt.Errorf("read promotion revision: %w", err)
	}
	c.Number, c.State, c.PermissionExpiresAt = int(number), routecatalog.EditorialState(state), pointerFromTimestamptz(expires)
	if decisionID.Valid {
		c.Decision = &publication.Decision{ID: decisionID.Int64, Actor: actor.String, DecidedAt: decidedAt.Time}
	}
	if c.Track, err = WKBToCoordinates(wkb); err != nil {
		return publication.Candidate{}, publication.Failure(publication.ErrCorruptData, fmt.Errorf("decode track geometry: %w", err))
	}
	if c.Points, err = stagingPoints(ctx, s.tx, s.revisionID); err != nil {
		return publication.Candidate{}, err
	}
	if c.Staging, err = loadStaging(ctx, s.tx, s.revisionID); err != nil {
		return publication.Candidate{}, err
	}
	return c, nil
}

const (
	setPublicRevisionQuery = `
UPDATE routes SET current_public_revision_id = $1
WHERE id = $2 AND current_public_revision_id IS NULL`
	insertPublicationDecisionQuery = `
INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at)
VALUES ($1, $2, 'published', $3, $4)
RETURNING id, actor, decided_at`
)

// Publish sets the public pointer only while it is null, then appends the
// decision. The decision carries the stored, microsecond-precision instant.
func (s *publicationSession) Publish(ctx context.Context, revisionID int64, actor string, at time.Time) (publication.Decision, error) {
	routeID := pgtype.UUID{Bytes: s.routeID, Valid: true}
	tag, err := s.tx.Exec(ctx, setPublicRevisionQuery, revisionID, routeID)
	if err != nil {
		return publication.Decision{}, fmt.Errorf("set public revision: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return publication.Decision{}, publication.ErrConflict
	}
	var d publication.Decision
	err = s.tx.QueryRow(ctx, insertPublicationDecisionQuery, routeID, revisionID, actor, at).Scan(&d.ID, &d.Actor, &d.DecidedAt)
	if err != nil {
		return publication.Decision{}, fmt.Errorf("insert publication decision: %w", err)
	}
	return d, nil
}
