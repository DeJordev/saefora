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
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

const (
	// lockPromotionRevisionQuery is the transaction-level form of the staging
	// lock. It conflicts with the session-level lock that staging,
	// cancellation and retirement hold on the same key, and ends with the
	// transaction.
	lockPromotionRevisionQuery = `SELECT pg_advisory_xact_lock(hashtextextended('routecatalog.target_staging:' || $1::bigint::text, 0))`
	// The revision's origin and its route's provider are immutable.
	promotionRevisionQuery = `
SELECT r.id, r.origin, COALESCE('sync:' || i.provider, '')
FROM route_revisions r
LEFT JOIN route_source_identities i ON i.route_id = r.route_id
WHERE r.route_id = $1 AND r.revision_number = $2`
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
	revision, err := lockPromotion(ctx, tx, routeID, revisionNumber)
	if err != nil {
		return err
	}
	if err := fn(ctx, &publicationSession{tx: tx, routeID: routeID, revision: revision}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return publication.Failure(publication.ErrStorageFailure, fmt.Errorf("commit promotion: %w", err))
	}
	return nil
}

type promotionRevision struct {
	id        int64
	origin    routecatalog.Origin
	syncActor string
}

func lockPromotion(ctx context.Context, tx pgx.Tx, routeID uuid.UUID, revisionNumber int) (promotionRevision, error) {
	var revision promotionRevision
	var origin string
	routeUUID := pgtype.UUID{Bytes: routeID, Valid: true}
	err := tx.QueryRow(ctx, promotionRevisionQuery, routeUUID, int32(revisionNumber)).Scan(&revision.id, &origin, &revision.syncActor)
	if errors.Is(err, pgx.ErrNoRows) {
		return promotionRevision{}, publication.ErrNotFound
	}
	if err != nil {
		return promotionRevision{}, publication.Failure(publication.ErrStorageFailure, fmt.Errorf("resolve promotion revision: %w", err))
	}
	if revision.origin, err = routecatalog.ParseOrigin(origin); err != nil {
		return promotionRevision{}, publication.Failure(publication.ErrCorruptData, err)
	}
	if _, err := tx.Exec(ctx, lockPromotionRevisionQuery, revision.id); err != nil {
		return promotionRevision{}, publication.Failure(publication.ErrStorageFailure, fmt.Errorf("lock promotion revision: %w", err))
	}
	if _, err := generated.New(tx).LockPromotionRoute(ctx, routeUUID); err != nil {
		return promotionRevision{}, publication.Failure(publication.ErrStorageFailure, fmt.Errorf("lock promotion route: %w", err))
	}
	return revision, nil
}

// publicationSession implements publication.Session inside the promotion
// transaction; nothing it writes is visible unless that transaction commits.
type publicationSession struct {
	tx       pgx.Tx
	routeID  uuid.UUID
	revision promotionRevision
}

// Load reads the locked revision, its points, staging and publication
// decision, and the route's current public revision.
func (s *publicationSession) Load(ctx context.Context) (publication.Candidate, error) {
	c := publication.Candidate{}
	c.ID, c.RouteID = s.revision.id, s.routeID
	c.Origin, c.SyncActor = s.revision.origin, s.revision.syncActor
	row, err := generated.New(s.tx).LoadPromotion(ctx, c.ID)
	if err != nil {
		return publication.Candidate{}, fmt.Errorf("read promotion revision: %w", err)
	}
	c.Number = int(row.RevisionNumber)
	c.State = routecatalog.EditorialState(row.EditorialState)
	c.Consumed = row.ResolvedIntoRevisionID.Valid
	c.Published = row.CurrentPublicRevisionID.Valid && row.CurrentPublicRevisionID.Int64 == c.ID
	c.Withdrawn = row.WithdrawnAt.Valid
	c.Current = publicRevision(row.CurrentPublicRevisionID, row.CurrentRevisionNumber, row.CurrentRetirement)
	c.PermissionExpiresAt = pointerFromTimestamptz(row.PermissionExpiresAt)
	if row.DecisionID.Valid {
		c.Decision = &publication.Decision{ID: row.DecisionID.Int64, Actor: row.Actor.String, DecidedAt: row.DecidedAt.Time}
		c.Replaced = publicRevision(row.ReplacedRevisionID, row.ReplacedRevisionNumber, row.ReplacedRetirement)
	}
	if row.WithdrawalID.Valid {
		c.Withdrawal = &publication.Decision{ID: row.WithdrawalID.Int64, Actor: row.WithdrawalActor.String, DecidedAt: row.WithdrawalDecidedAt.Time}
	}
	if row.ExpiryID.Valid {
		c.Expiry = &publication.Expiry{ID: row.ExpiryID.Int64, EffectiveAt: row.ExpiryEffectiveAt.Time, RecordedAt: row.ExpiryRecordedAt.Time}
	}
	if c.Track, err = WKBToCoordinates(row.TrackWkb); err != nil {
		return publication.Candidate{}, publication.Failure(publication.ErrCorruptData, fmt.Errorf("decode track geometry: %w", err))
	}
	if c.Points, err = stagingPoints(ctx, s.tx, c.ID); err != nil {
		return publication.Candidate{}, err
	}
	if c.Staging, err = loadStaging(ctx, s.tx, c.ID); err != nil {
		return publication.Candidate{}, err
	}
	return c, nil
}

func publicRevision(id pgtype.Int8, number pgtype.Int4, retirement pgtype.Text) *publication.PublicRevision {
	if !id.Valid {
		return nil
	}
	return &publication.PublicRevision{ID: id.Int64, Number: int(number.Int32), Retirement: staging.RetirementStatus(retirement.String)}
}

// Publish switches the public pointer only while it still names replacing,
// clearing any withdrawal, appends the decision and releases the replaced
// revision's staging for retirement. The decision carries the stored,
// microsecond-precision instant. Nothing is visible unless the promotion
// transaction commits.
func (s *publicationSession) Publish(ctx context.Context, revisionID, replacing int64, actor string, at time.Time) (publication.Decision, error) {
	routeID := pgtype.UUID{Bytes: s.routeID, Valid: true}
	replaced := pgtype.Int8{Int64: replacing, Valid: replacing != 0}
	q := generated.New(s.tx)
	rows, err := q.SwitchPublicRevision(ctx, generated.SwitchPublicRevisionParams{
		RevisionID:          pgtype.Int8{Int64: revisionID, Valid: true},
		RouteID:             routeID,
		ReplacingRevisionID: replaced,
	})
	if err != nil {
		return publication.Decision{}, fmt.Errorf("switch public revision: %w", err)
	}
	if rows != 1 {
		return publication.Decision{}, publication.ErrConflict
	}
	d, err := q.InsertPublicationDecision(ctx, generated.InsertPublicationDecisionParams{
		RouteID:            routeID,
		RouteRevisionID:    revisionID,
		Actor:              actor,
		DecidedAt:          pgtype.Timestamptz{Time: at, Valid: true},
		ReplacedRevisionID: replaced,
	})
	if err != nil {
		return publication.Decision{}, fmt.Errorf("insert publication decision: %w", err)
	}
	if replaced.Valid {
		if err := releaseStaging(ctx, q, replacing); err != nil {
			return publication.Decision{}, err
		}
	}
	return publication.Decision{ID: d.ID, Actor: d.Actor, DecidedAt: d.DecidedAt.Time}, nil
}

// Withdraw hides the route only while it is still visibly public at
// revisionID, appends the withdrawal decision with its administrative reason
// and releases the revision's staging for retirement. The decision carries the
// stored, microsecond-precision instant. Nothing is visible unless the
// transaction commits.
func (s *publicationSession) Withdraw(ctx context.Context, revisionID int64, actor, reason string, at time.Time) (publication.Decision, error) {
	routeID := pgtype.UUID{Bytes: s.routeID, Valid: true}
	decidedAt := pgtype.Timestamptz{Time: at, Valid: true}
	q := generated.New(s.tx)
	rows, err := q.WithdrawPublicRevision(ctx, generated.WithdrawPublicRevisionParams{
		WithdrawnAt: decidedAt,
		RouteID:     routeID,
		RevisionID:  pgtype.Int8{Int64: revisionID, Valid: true},
	})
	if err != nil {
		return publication.Decision{}, fmt.Errorf("withdraw public revision: %w", err)
	}
	if rows != 1 {
		return publication.Decision{}, publication.ErrConflict
	}
	d, err := q.InsertWithdrawalDecision(ctx, generated.InsertWithdrawalDecisionParams{
		RouteID:         routeID,
		RouteRevisionID: revisionID,
		Actor:           actor,
		Reason:          reason,
		DecidedAt:       decidedAt,
	})
	if err != nil {
		return publication.Decision{}, fmt.Errorf("insert withdrawal decision: %w", err)
	}
	if err := releaseStaging(ctx, q, revisionID); err != nil {
		return publication.Decision{}, err
	}
	return publication.Decision{ID: d.ID, Actor: d.Actor, DecidedAt: d.DecidedAt.Time}, nil
}

// Expire appends the automatic expiry record of the visible public revision
// and releases its staging for retirement, leaving the public pointer and any
// withdrawal untouched. It refuses, as a conflict, a route that is no longer
// visibly public at revisionID or an expiry that is already recorded. The
// record carries the stored, microsecond-precision instants. Nothing is
// visible unless the transaction commits.
func (s *publicationSession) Expire(ctx context.Context, revisionID int64, effectiveAt, recordedAt time.Time) (publication.Expiry, error) {
	q := generated.New(s.tx)
	visible, err := q.IsVisiblePublicRevision(ctx, generated.IsVisiblePublicRevisionParams{
		RouteID:    pgtype.UUID{Bytes: s.routeID, Valid: true},
		RevisionID: pgtype.Int8{Int64: revisionID, Valid: true},
	})
	if err != nil {
		return publication.Expiry{}, fmt.Errorf("check visible public revision: %w", err)
	}
	if !visible {
		return publication.Expiry{}, publication.ErrConflict
	}
	e, err := q.InsertPermissionExpiry(ctx, generated.InsertPermissionExpiryParams{
		RouteID:         pgtype.UUID{Bytes: s.routeID, Valid: true},
		RouteRevisionID: revisionID,
		EffectiveAt:     pgtype.Timestamptz{Time: effectiveAt, Valid: true},
		RecordedAt:      pgtype.Timestamptz{Time: recordedAt, Valid: true},
	})
	if err != nil {
		return publication.Expiry{}, fmt.Errorf("insert permission expiry: %w", err)
	}
	if err := releaseStaging(ctx, q, revisionID); err != nil {
		return publication.Expiry{}, err
	}
	return publication.Expiry{ID: e.ID, EffectiveAt: e.EffectiveAt.Time, RecordedAt: e.RecordedAt.Time}, nil
}

// releaseStaging makes a released revision's reference retirement pending,
// keeping any status and outcomes already recorded.
func releaseStaging(ctx context.Context, q *generated.Queries, revisionID int64) error {
	rows, err := q.ReleasePublicStaging(ctx, revisionID)
	if err != nil {
		return fmt.Errorf("release replaced staging: %w", err)
	}
	if rows != 1 {
		return publication.Failure(publication.ErrCorruptData, errors.New("released public revision has no ready staging"))
	}
	return nil
}

// ObserveRoute implements publication.Store.
func (s *Store) ObserveRoute(ctx context.Context, routeID uuid.UUID) (publication.RouteState, error) {
	row, err := generated.New(s.pool).ObserveRoute(ctx, pgtype.UUID{Bytes: routeID, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return publication.RouteState{}, publication.ErrNotFound
	}
	if err != nil {
		return publication.RouteState{}, publication.Failure(publication.ErrStorageFailure, fmt.Errorf("observe route: %w", err))
	}
	return publication.RouteState{PublicRevision: int(row.PublicRevisionNumber.Int32), Withdrawn: row.WithdrawnAt.Valid}, nil
}

// ListDueExpiries implements publication.Store.
func (s *Store) ListDueExpiries(ctx context.Context, at time.Time, limit int) ([]staging.RevisionKey, error) {
	rows, err := generated.New(s.pool).ListDueExpiries(ctx, generated.ListDueExpiriesParams{
		At:       pgtype.Timestamptz{Time: at, Valid: true},
		RowLimit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list due expiries: %w", err)
	}
	keys := make([]staging.RevisionKey, len(rows))
	for i, row := range rows {
		keys[i] = staging.RevisionKey{RouteID: uuid.UUID(row.RouteID.Bytes), RevisionNumber: int(row.RevisionNumber)}
	}
	return keys, nil
}
