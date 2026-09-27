package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

type sourceRevisionRow struct {
	id                      int64
	routeID                 pgtype.UUID
	revisionNumber          int32
	source                  string
	rawGPX                  []byte
	track                   []byte
	distanceM               float64
	calculatedAscentM       pgtype.Float8
	nameGL                  pgtype.Text
	shortDescriptionGL      pgtype.Text
	nameES                  pgtype.Text
	shortDescriptionES      pgtype.Text
	spanishReviewStatus     pgtype.Text
	author                  pgtype.Text
	rightsBasis             pgtype.Text
	rightsDescription       pgtype.Text
	publicAttribution       pgtype.Text
	permissionEvidenceRef   pgtype.Text
	rightsReviewedAt        pgtype.Timestamptz
	rightsReviewStatus      pgtype.Text
	accessReviewedAt        pgtype.Timestamptz
	accessReviewStatus      pgtype.Text
	permissionExpiresAt     pgtype.Timestamptz
	intendedDurationMinutes pgtype.Int4
	editorialAscentM        pgtype.Float8
	editorialAscentSource   pgtype.Text
	resolvedIntoRevID       pgtype.Int8
	currentPublicRevID      pgtype.Int8
}

// ResolveDuplicate applies an editor's resolution to a duplicate track match atomically.
func (s *Store) ResolveDuplicate(ctx context.Context, input duplicates.ResolutionInput) (duplicates.ResolutionResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return duplicates.ResolutionResult{}, fmt.Errorf("%w: begin transaction: %w", duplicates.ErrStorageFailure, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	src, err := s.lockSourceRevision(ctx, tx, input.SourceRouteID, input.SourceRevisionNumber)
	if err != nil {
		return duplicates.ResolutionResult{}, err
	}
	if src.currentPublicRevID.Valid && src.currentPublicRevID.Int64 == src.id {
		return duplicates.ResolutionResult{}, duplicates.ErrSourceAlreadyPublished
	}
	if result, handled, err := s.handleExistingResolution(ctx, tx, input, src); handled || err != nil {
		return result, err
	}
	candRevIDs, err := s.verifyCandidates(ctx, input.SourceRouteID, input.SourceRevisionNumber, input.CandidateRouteIDs)
	if err != nil {
		return duplicates.ResolutionResult{}, err
	}

	result, err := s.applyResolution(ctx, tx, input, src, candRevIDs)
	if err != nil {
		return duplicates.ResolutionResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return duplicates.ResolutionResult{}, fmt.Errorf("%w: commit resolution: %w", duplicates.ErrStorageFailure, err)
	}
	return result, nil
}

func (s *Store) applyResolution(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, src sourceRevisionRow, candRevIDs []int64) (duplicates.ResolutionResult, error) {
	switch input.DecisionKind {
	case duplicates.DecisionKindExistingRoute:
		return s.resolveExistingRoute(ctx, tx, input, src, candRevIDs)
	case duplicates.DecisionKindDistinctIdentity:
		return s.resolveDistinctIdentity(ctx, tx, input, src, candRevIDs)
	default:
		return duplicates.ResolutionResult{}, duplicates.ErrInvalidInput
	}
}

func (s *Store) lockSourceRevision(ctx context.Context, tx pgx.Tx, routeID uuid.UUID, revNum int) (sourceRevisionRow, error) {
	query := `
		SELECT r.id, r.route_id, r.revision_number, r.source, r.raw_gpx, ST_AsBinary(r.track),
		       r.distance_m, r.calculated_ascent_m, r.name_gl, r.short_description_gl,
		       r.name_es, r.short_description_es, r.spanish_review_status, r.author,
		       r.rights_basis, r.rights_description, r.public_attribution,
		       r.permission_evidence_reference, r.rights_reviewed_at, r.rights_review_status,
		       r.access_reviewed_at, r.access_review_status, r.permission_expires_at,
		       r.intended_duration_minutes, r.editorial_ascent_m, r.editorial_ascent_source,
		       r.resolved_into_revision_id, ro.current_public_revision_id
		FROM route_revisions r
		JOIN routes ro ON r.route_id = ro.id
		WHERE r.route_id = $1 AND r.revision_number = $2
		FOR UPDATE OF ro, r;`

	var row sourceRevisionRow
	err := tx.QueryRow(ctx, query, pgtype.UUID{Bytes: routeID, Valid: true}, int32(revNum)).Scan(
		&row.id, &row.routeID, &row.revisionNumber, &row.source, &row.rawGPX, &row.track,
		&row.distanceM, &row.calculatedAscentM, &row.nameGL, &row.shortDescriptionGL,
		&row.nameES, &row.shortDescriptionES, &row.spanishReviewStatus, &row.author,
		&row.rightsBasis, &row.rightsDescription, &row.publicAttribution,
		&row.permissionEvidenceRef, &row.rightsReviewedAt, &row.rightsReviewStatus,
		&row.accessReviewedAt, &row.accessReviewStatus, &row.permissionExpiresAt,
		&row.intendedDurationMinutes, &row.editorialAscentM, &row.editorialAscentSource,
		&row.resolvedIntoRevID, &row.currentPublicRevID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sourceRevisionRow{}, duplicates.ErrNotFound
		}
		return sourceRevisionRow{}, fmt.Errorf("%w: query source revision: %w", duplicates.ErrStorageFailure, err)
	}
	return row, nil
}

func (s *Store) verifyCandidates(ctx context.Context, routeID uuid.UUID, revNum int, candidateRouteIDs []uuid.UUID) ([]int64, error) {
	currentCandidates, err := s.FindCandidates(ctx, routeID, revNum)
	if err != nil {
		return nil, err
	}
	candMap := make(map[uuid.UUID][]int64, len(currentCandidates))
	for _, c := range currentCandidates {
		candMap[c.RouteID] = c.MatchedRevisionIDs
	}

	var allRevIDs []int64
	for _, expectedID := range candidateRouteIDs {
		revIDs, ok := candMap[expectedID]
		if !ok {
			return nil, duplicates.ErrStaleCandidates
		}
		allRevIDs = append(allRevIDs, revIDs...)
	}
	return allRevIDs, nil
}

func (s *Store) resolveDistinctIdentity(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, src sourceRevisionRow, candRevIDs []int64) (duplicates.ResolutionResult, error) {
	candRouteUUIDs := make([]pgtype.UUID, len(input.CandidateRouteIDs))
	for i, id := range input.CandidateRouteIDs {
		candRouteUUIDs[i] = pgtype.UUID{Bytes: id, Valid: true}
	}
	var decisionID int64
	query := `
		INSERT INTO route_duplicate_resolutions (
			source_route_id, source_revision_id, decision_kind,
			actor, decided_at, candidate_route_ids, candidate_revision_ids,
			distinct_reason
		) VALUES ($1, $2, 'distinct_identity', $3, $4, $5, $6, $7)
		RETURNING id;`
	err := tx.QueryRow(ctx, query,
		src.routeID, src.id, input.Actor, input.DecidedAt,
		candRouteUUIDs, candRevIDs, *input.Reason,
	).Scan(&decisionID)
	if err != nil {
		return duplicates.ResolutionResult{}, fmt.Errorf("%w: insert duplicate resolution: %w", duplicates.ErrStorageFailure, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE route_revisions SET duplicate_resolution_id = $1 WHERE id = $2;`, decisionID, src.id); err != nil {
		return duplicates.ResolutionResult{}, fmt.Errorf("%w: update source revision link: %w", duplicates.ErrStorageFailure, err)
	}
	return duplicates.ResolutionResult{
		DecisionID:           decisionID,
		DecisionKind:         duplicates.DecisionKindDistinctIdentity,
		SourceRouteID:        input.SourceRouteID,
		SourceRevisionNumber: input.SourceRevisionNumber,
	}, nil
}
