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
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

const (
	// lockPromotionRevisionQuery is the transaction-level form of the staging
	// lock. It conflicts with the session-level lock that staging,
	// cancellation and retirement hold on the same key, and ends with the
	// transaction.
	lockPromotionRevisionQuery = `SELECT pg_advisory_xact_lock(hashtextextended('routecatalog.target_staging:' || $1::bigint::text, 0))`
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
	if _, err := generated.New(tx).LockPromotionRoute(ctx, pgtype.UUID{Bytes: routeID, Valid: true}); err != nil {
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

// Load reads the locked revision, its points, staging and publication decision.
func (s *publicationSession) Load(ctx context.Context) (publication.Candidate, error) {
	c := publication.Candidate{}
	c.ID, c.RouteID = s.revisionID, s.routeID
	row, err := generated.New(s.tx).LoadPromotion(ctx, s.revisionID)
	if err != nil {
		return publication.Candidate{}, fmt.Errorf("read promotion revision: %w", err)
	}
	c.Number = int(row.RevisionNumber)
	c.State = routecatalog.EditorialState(row.EditorialState)
	c.Consumed = row.ResolvedIntoRevisionID.Valid
	c.Published = row.CurrentPublicRevisionID.Valid && row.CurrentPublicRevisionID.Int64 == s.revisionID
	c.RoutePublished = row.CurrentPublicRevisionID.Valid
	c.PermissionExpiresAt = pointerFromTimestamptz(row.PermissionExpiresAt)
	if row.DecisionID.Valid {
		c.Decision = &publication.Decision{ID: row.DecisionID.Int64, Actor: row.Actor.String, DecidedAt: row.DecidedAt.Time}
	}
	if c.Track, err = WKBToCoordinates(row.TrackWkb); err != nil {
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

// Publish sets the public pointer only while it is null, then appends the
// decision. The decision carries the stored, microsecond-precision instant.
func (s *publicationSession) Publish(ctx context.Context, revisionID int64, actor string, at time.Time) (publication.Decision, error) {
	routeID := pgtype.UUID{Bytes: s.routeID, Valid: true}
	q := generated.New(s.tx)
	rows, err := q.SetFirstPublicRevision(ctx, generated.SetFirstPublicRevisionParams{
		CurrentPublicRevisionID: pgtype.Int8{Int64: revisionID, Valid: true},
		ID:                      routeID,
	})
	if err != nil {
		return publication.Decision{}, fmt.Errorf("set public revision: %w", err)
	}
	if rows != 1 {
		return publication.Decision{}, publication.ErrConflict
	}
	d, err := q.InsertPublicationDecision(ctx, generated.InsertPublicationDecisionParams{
		RouteID:         routeID,
		RouteRevisionID: revisionID,
		Actor:           actor,
		DecidedAt:       pgtype.Timestamptz{Time: at, Valid: true},
	})
	if err != nil {
		return publication.Decision{}, fmt.Errorf("insert publication decision: %w", err)
	}
	return publication.Decision{ID: d.ID, Actor: d.Actor, DecidedAt: d.DecidedAt.Time}, nil
}
