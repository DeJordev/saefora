package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

// reviewTx implements review.Transaction on the decision's own connection, so
// readiness, geography and duplicate checks share its snapshot and locks.
type reviewTx struct {
	tx      pgx.Tx
	queries *generated.Queries
}

func (t *reviewTx) GetRevisionSnapshot(ctx context.Context, routeID uuid.UUID, revisionNumber int) (readiness.RevisionSnapshot, error) {
	return revisionSnapshot(ctx, t.queries, routeID, revisionNumber)
}

func (t *reviewTx) Evaluate(ctx context.Context, track gpx.Track, pointIndices []int, manual *geography.ManualFinding) (geography.Result, error) {
	return geography.Evaluate(ctx, t.tx, track, pointIndices, manual)
}

func (t *reviewTx) FindCandidates(ctx context.Context, routeID uuid.UUID, revisionNumber int) ([]duplicates.Candidate, error) {
	return findCandidatesInTx(ctx, t.tx, routeID, revisionNumber)
}

const insertDecisionQuery = `
INSERT INTO route_revision_decisions (
	route_id, route_revision_id, decision_kind, actor, decided_at, previous_state,
	resulting_state, reasons, content_digest, boundary_edition, track_identity,
	geographic_status, geographic_reason
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING id`

const insertFindingQuery = `
INSERT INTO route_boundary_findings (
	decision_id, decision_kind, boundary_edition, track_identity, affected,
	reviewer, reviewed_at, evidence, rationale, whole_route_in_galicia
) VALUES ($1, 'validate', $2, $3, $4, $5, $6, $7, $8, $9)`

// RecordDecision moves the revision from its expected previous state and
// appends the decision and any accepted finding in the same transaction.
func (t *reviewTx) RecordDecision(ctx context.Context, d review.NewDecision) (int64, error) {
	tag, err := t.tx.Exec(ctx, `UPDATE route_revisions SET editorial_state = $1 WHERE id = $2 AND editorial_state = $3`,
		string(d.Resulting), d.RevisionID, string(d.Previous))
	if err != nil {
		return 0, review.Failure(review.ErrStorageFailure, fmt.Errorf("update editorial state: %w", err))
	}
	if tag.RowsAffected() != 1 {
		return 0, review.ErrConflict
	}
	var geo geography.Result
	if d.Geography != nil {
		geo = *d.Geography
	}
	var id int64
	err = t.tx.QueryRow(ctx, insertDecisionQuery,
		pgtype.UUID{Bytes: d.RouteID, Valid: true}, d.RevisionID, string(d.Kind), d.Actor, d.DecidedAt,
		string(d.Previous), string(d.Resulting), d.Reasons, d.ContentDigest, nullText(geo.BoundaryEdition),
		nullText(geo.TrackIdentity), nullText(string(geo.Status)), nullText(string(geo.Reason)),
	).Scan(&id)
	if err != nil {
		return 0, review.Failure(review.ErrStorageFailure, fmt.Errorf("insert review decision: %w", err))
	}
	if d.Finding != nil {
		f := d.Finding
		_, err = t.tx.Exec(ctx, insertFindingQuery, id, f.BoundaryEdition, f.TrackIdentity, f.Affected,
			f.Reviewer, f.ReviewedAt, f.Evidence, f.Rationale, f.WholeRouteInGalicia)
		if err != nil {
			return 0, review.Failure(review.ErrStorageFailure, fmt.Errorf("insert boundary finding: %w", err))
		}
	}
	return id, nil
}

func nullText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

// storedFinding scans the nullable columns of an optional boundary finding.
type storedFinding struct {
	boundaryEdition, trackIdentity, affected pgtype.Text
	reviewer, evidence, rationale            pgtype.Text
	reviewedAt                               pgtype.Timestamptz
	whole                                    pgtype.Bool
}

func (f storedFinding) manualFinding() *geography.ManualFinding {
	if !f.boundaryEdition.Valid {
		return nil
	}
	return &geography.ManualFinding{
		BoundaryEdition: f.boundaryEdition.String, TrackIdentity: f.trackIdentity.String,
		Affected: f.affected.String, Reviewer: f.reviewer.String, ReviewedAt: f.reviewedAt.Time,
		Evidence: f.evidence.String, Rationale: f.rationale.String, WholeRouteInGalicia: f.whole.Bool,
	}
}

const loadDuplicateResolutionQuery = `
SELECT d.decision_kind, d.source_route_id, d.source_revision_id, d.target_route_id,
       d.candidate_route_ids,
       COALESCE(array_agg(r.route_id ORDER BY r.id) FILTER (WHERE r.id IS NOT NULL), '{}'),
       COALESCE(array_agg(r.id ORDER BY r.id) FILTER (WHERE r.id IS NOT NULL), '{}')
FROM route_duplicate_resolutions d
LEFT JOIN route_revisions r ON r.id = ANY(d.candidate_revision_ids)
WHERE d.id = $1
GROUP BY d.id`

func loadDuplicateResolution(ctx context.Context, tx pgx.Tx, id int64) (*review.DuplicateResolution, error) {
	var kind string
	var source pgtype.UUID
	var target pgtype.UUID
	var res review.DuplicateResolution
	var candidateRoutes, revisionRoutes []pgtype.UUID
	var revisionIDs []int64
	err := tx.QueryRow(ctx, loadDuplicateResolutionQuery, id).Scan(&kind, &source, &res.SourceRevisionID,
		&target, &candidateRoutes, &revisionRoutes, &revisionIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, review.ErrCorruptData
	}
	if err != nil {
		return nil, review.Failure(review.ErrStorageFailure, fmt.Errorf("load duplicate resolution: %w", err))
	}
	res.Kind, res.SourceRouteID = duplicates.DecisionKind(kind), source.Bytes
	if target.Valid {
		targetID := uuid.UUID(target.Bytes)
		res.TargetRouteID = &targetID
	}
	for _, route := range candidateRoutes {
		res.CandidateRouteIDs = append(res.CandidateRouteIDs, route.Bytes)
	}
	for i, revisionID := range revisionIDs {
		res.CandidateRevisions = append(res.CandidateRevisions, review.CandidateRevision{RouteID: revisionRoutes[i].Bytes, RevisionID: revisionID})
	}
	return &res, nil
}

func (t *reviewTx) DeriveDraft(ctx context.Context, sourceRevisionID int64) (int, error) {
	_, number, err := deriveRevision(ctx, t.tx, sourceRevisionID)
	return number, err
}
