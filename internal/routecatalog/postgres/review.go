package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

// Decide implements review.Store. It locks the route and revision in one
// repeatable-read transaction and commits only when decide succeeds. A
// serialization failure is retried once so that an identical concurrent
// retry replays the committed outcome; a second failure is a conflict.
func (s *Store) Decide(
	ctx context.Context,
	routeID uuid.UUID,
	revisionNumber int,
	decide func(context.Context, review.Revision, review.Transaction) (review.Result, error),
) (review.Result, error) {
	result, err := s.decideOnce(ctx, routeID, revisionNumber, decide)
	if isSerializationFailure(err) {
		result, err = s.decideOnce(ctx, routeID, revisionNumber, decide)
	}
	if isSerializationFailure(err) {
		return review.Result{}, review.Failure(review.ErrConflict, err)
	}
	return result, err
}

func (s *Store) decideOnce(
	ctx context.Context,
	routeID uuid.UUID,
	revisionNumber int,
	decide func(context.Context, review.Revision, review.Transaction) (review.Result, error),
) (review.Result, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return review.Result{}, review.Failure(review.ErrStorageFailure, fmt.Errorf("begin review transaction: %w", err))
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rev, err := lockReviewRevision(ctx, tx, routeID, revisionNumber)
	if err != nil {
		return review.Result{}, err
	}
	result, err := decide(ctx, rev, &reviewTx{tx: tx, queries: s.queries.WithTx(tx)})
	if err != nil {
		return review.Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return review.Result{}, review.Failure(review.ErrStorageFailure, fmt.Errorf("commit review decision: %w", err))
	}
	return result, nil
}

func isSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01")
}

const lockReviewRevisionQuery = `
SELECT r.id, r.origin, r.editorial_state, r.resolved_into_revision_id IS NOT NULL,
       COALESCE(ro.current_public_revision_id = r.id, false), r.duplicate_resolution_id
FROM route_revisions r
JOIN routes ro ON ro.id = r.route_id
WHERE r.route_id = $1 AND r.revision_number = $2
FOR UPDATE OF ro, r`

func lockReviewRevision(ctx context.Context, tx pgx.Tx, routeID uuid.UUID, revisionNumber int) (review.Revision, error) {
	rev := review.Revision{RouteID: routeID, Number: revisionNumber}
	var origin, state string
	var resolutionID pgtype.Int8
	err := tx.QueryRow(ctx, lockReviewRevisionQuery, pgtype.UUID{Bytes: routeID, Valid: true}, int32(revisionNumber)).
		Scan(&rev.ID, &origin, &state, &rev.Consumed, &rev.Published, &resolutionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return review.Revision{}, review.ErrNotFound
	}
	if err != nil {
		return review.Revision{}, review.Failure(review.ErrStorageFailure, fmt.Errorf("lock review revision: %w", err))
	}
	parsed, err := routecatalog.ParseOrigin(origin)
	if err != nil {
		return review.Revision{}, review.Failure(review.ErrCorruptData, err)
	}
	if parsed != routecatalog.OriginManual {
		return review.Revision{}, review.ErrWrongState
	}
	rev.State = routecatalog.EditorialState(state)
	if rev.Decisions, err = loadDecisions(ctx, tx, rev.ID); err != nil {
		return review.Revision{}, err
	}
	if resolutionID.Valid {
		if rev.DuplicateResolution, err = loadDuplicateResolution(ctx, tx, resolutionID.Int64); err != nil {
			return review.Revision{}, err
		}
	}
	return rev, nil
}

const loadDecisionsQuery = `
SELECT d.id, d.decision_kind, d.actor, d.decided_at, d.resulting_state, d.reasons, d.content_digest,
       f.boundary_edition, f.track_identity, f.affected, f.reviewer, f.reviewed_at,
       f.evidence, f.rationale, f.whole_route_in_galicia
FROM route_revision_decisions d
LEFT JOIN route_boundary_findings f ON f.decision_id = d.id
WHERE d.route_revision_id = $1
ORDER BY d.id`

func loadDecisions(ctx context.Context, tx pgx.Tx, revisionID int64) ([]review.StoredDecision, error) {
	rows, err := tx.Query(ctx, loadDecisionsQuery, revisionID)
	if err != nil {
		return nil, review.Failure(review.ErrStorageFailure, fmt.Errorf("query review decisions: %w", err))
	}
	defer rows.Close()
	var decisions []review.StoredDecision
	for rows.Next() {
		decision, err := scanDecision(rows)
		if err != nil {
			return nil, review.Failure(review.ErrStorageFailure, fmt.Errorf("scan review decision: %w", err))
		}
		decisions = append(decisions, decision)
	}
	if err := rows.Err(); err != nil {
		return nil, review.Failure(review.ErrStorageFailure, fmt.Errorf("iterate review decisions: %w", err))
	}
	return decisions, nil
}

func scanDecision(rows pgx.Rows) (review.StoredDecision, error) {
	var d review.StoredDecision
	var kind, resulting string
	var finding storedFinding
	err := rows.Scan(&d.ID, &kind, &d.Actor, &d.DecidedAt, &resulting, &d.Reasons, &d.ContentDigest,
		&finding.boundaryEdition, &finding.trackIdentity, &finding.affected, &finding.reviewer,
		&finding.reviewedAt, &finding.evidence, &finding.rationale, &finding.whole)
	if err != nil {
		return review.StoredDecision{}, err
	}
	d.Kind, d.Resulting = review.DecisionKind(kind), routecatalog.EditorialState(resulting)
	d.Finding = finding.manualFinding()
	return d, nil
}
