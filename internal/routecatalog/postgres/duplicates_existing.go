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

func (s *Store) handleExistingResolution(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, src sourceRevisionRow) (duplicates.ResolutionResult, bool, error) {
	if src.resolvedIntoRevID.Valid {
		return s.handleConsumedResolution(ctx, tx, input, src)
	}
	var (
		decID  int64
		kind   string
		reason pgtype.Text
	)
	query := `
		SELECT id, decision_kind, distinct_reason
		FROM route_duplicate_resolutions
		WHERE source_route_id = $1 AND source_revision_id = $2
		ORDER BY created_at DESC, id DESC LIMIT 1;`
	err := tx.QueryRow(ctx, query, src.routeID, src.id).Scan(&decID, &kind, &reason)
	if err == nil {
		if input.DecisionKind == duplicates.DecisionKindDistinctIdentity && input.Reason != nil && reason.Valid && reason.String == *input.Reason {
			return duplicates.ResolutionResult{
				DecisionID:           decID,
				DecisionKind:         duplicates.DecisionKindDistinctIdentity,
				SourceRouteID:        input.SourceRouteID,
				SourceRevisionNumber: input.SourceRevisionNumber,
			}, true, nil
		}
		return duplicates.ResolutionResult{}, true, duplicates.ErrConflict
	}
	return duplicates.ResolutionResult{}, false, nil
}

func (s *Store) handleConsumedResolution(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, src sourceRevisionRow) (duplicates.ResolutionResult, bool, error) {
	var (
		decID     int64
		kind      string
		targetID  pgtype.UUID
		createdID int64
	)
	query := `
		SELECT id, decision_kind, target_route_id, created_revision_id
		FROM route_duplicate_resolutions
		WHERE source_route_id = $1 AND source_revision_id = $2
		ORDER BY created_at DESC, id DESC LIMIT 1;`
	err := tx.QueryRow(ctx, query, src.routeID, src.id).Scan(&decID, &kind, &targetID, &createdID)
	if err != nil {
		return duplicates.ResolutionResult{}, true, duplicates.ErrSourceAlreadyConsumed
	}
	if input.DecisionKind == duplicates.DecisionKindExistingRoute && input.TargetRouteID != nil && targetID.Bytes == *input.TargetRouteID {
		var newRevNum int32
		_ = tx.QueryRow(ctx, `SELECT revision_number FROM route_revisions WHERE id = $1`, createdID).Scan(&newRevNum)
		revNumInt := int(newRevNum)
		return duplicates.ResolutionResult{
			DecisionID:           decID,
			DecisionKind:         duplicates.DecisionKindExistingRoute,
			SourceRouteID:        input.SourceRouteID,
			SourceRevisionNumber: input.SourceRevisionNumber,
			NewRouteID:           input.TargetRouteID,
			NewRevisionNumber:    &revNumInt,
			NewRevisionID:        &createdID,
		}, true, nil
	}
	return duplicates.ResolutionResult{}, true, duplicates.ErrConflict
}

func (s *Store) resolveExistingRoute(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, src sourceRevisionRow, candRevIDs []int64) (duplicates.ResolutionResult, error) {
	targetUUID, nextRevNum, err := s.prepareTargetRoute(ctx, tx, *input.TargetRouteID)
	if err != nil {
		return duplicates.ResolutionResult{}, err
	}
	newRevID, err := s.insertTargetRevision(ctx, tx, targetUUID, nextRevNum, src)
	if err != nil {
		return duplicates.ResolutionResult{}, err
	}
	if err := s.copyPointsToTarget(ctx, tx, newRevID, src.id); err != nil {
		return duplicates.ResolutionResult{}, err
	}
	decisionID, err := s.insertExistingRouteResolution(ctx, tx, src, input, candRevIDs, targetUUID, newRevID)
	if err != nil {
		return duplicates.ResolutionResult{}, err
	}
	if err := s.linkTargetAndSource(ctx, tx, newRevID, decisionID, src.id); err != nil {
		return duplicates.ResolutionResult{}, err
	}

	revNumInt := int(nextRevNum)
	return duplicates.ResolutionResult{
		DecisionID:           decisionID,
		DecisionKind:         duplicates.DecisionKindExistingRoute,
		SourceRouteID:        input.SourceRouteID,
		SourceRevisionNumber: input.SourceRevisionNumber,
		NewRouteID:           input.TargetRouteID,
		NewRevisionNumber:    &revNumInt,
		NewRevisionID:        &newRevID,
	}, nil
}

func (s *Store) prepareTargetRoute(ctx context.Context, tx pgx.Tx, targetID uuid.UUID) (pgtype.UUID, int32, error) {
	targetUUID := pgtype.UUID{Bytes: targetID, Valid: true}
	var targetPubRevID pgtype.Int8
	err := tx.QueryRow(ctx, `SELECT current_public_revision_id FROM routes WHERE id = $1 FOR UPDATE;`, targetUUID).Scan(&targetPubRevID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return pgtype.UUID{}, 0, duplicates.ErrInvalidTargetRoute
		}
		return pgtype.UUID{}, 0, fmt.Errorf("%w: lock target route: %w", duplicates.ErrStorageFailure, err)
	}

	var nextRevNum int32
	err = tx.QueryRow(ctx, `SELECT COALESCE(MAX(revision_number), 0) + 1 FROM route_revisions WHERE route_id = $1;`, targetUUID).Scan(&nextRevNum)
	if err != nil {
		return pgtype.UUID{}, 0, fmt.Errorf("%w: query next revision number: %w", duplicates.ErrStorageFailure, err)
	}
	return targetUUID, nextRevNum, nil
}

func (s *Store) insertTargetRevision(ctx context.Context, tx pgx.Tx, targetUUID pgtype.UUID, nextRevNum int32, src sourceRevisionRow) (int64, error) {
	query := `
		INSERT INTO route_revisions (
			route_id, revision_number, source, raw_gpx, track, distance_m, calculated_ascent_m,
			name_gl, short_description_gl, name_es, short_description_es, spanish_review_status,
			author, rights_basis, rights_description, public_attribution,
			permission_evidence_reference, rights_reviewed_at, rights_review_status,
			access_reviewed_at, access_review_status, permission_expires_at,
			intended_duration_minutes, editorial_ascent_m, editorial_ascent_source,
			derived_from_revision_id
		) VALUES (
			$1, $2, $3, $4, ST_SetSRID(ST_GeomFromWKB($5::bytea), 4326), $6, $7,
			$8, $9, $10, $11, $12,
			$13, $14, $15, $16,
			$17, $18, $19,
			$20, $21, $22,
			$23, $24, $25,
			$26
		) RETURNING id;`

	var newRevID int64
	err := tx.QueryRow(ctx, query,
		targetUUID, nextRevNum, src.source, src.rawGPX, src.track, src.distanceM, src.calculatedAscentM,
		src.nameGL, src.shortDescriptionGL, src.nameES, src.shortDescriptionES, src.spanishReviewStatus,
		src.author, src.rightsBasis, src.rightsDescription, src.publicAttribution,
		src.permissionEvidenceRef, src.rightsReviewedAt, src.rightsReviewStatus,
		src.accessReviewedAt, src.accessReviewStatus, src.permissionExpiresAt,
		src.intendedDurationMinutes, src.editorialAscentM, src.editorialAscentSource,
		src.id,
	).Scan(&newRevID)
	if err != nil {
		return 0, fmt.Errorf("%w: insert target revision: %w", duplicates.ErrStorageFailure, err)
	}
	return newRevID, nil
}

func (s *Store) copyPointsToTarget(ctx context.Context, tx pgx.Tx, newRevID, srcRevID int64) error {
	query := `
		INSERT INTO route_revision_points (
			route_revision_id, ordinal, gpx_index, gpx_elevation_m,
			editorial_altitude_m, editorial_altitude_source
		)
		SELECT $1, ordinal, gpx_index, gpx_elevation_m,
		       editorial_altitude_m, editorial_altitude_source
		FROM route_revision_points
		WHERE route_revision_id = $2;`
	if _, err := tx.Exec(ctx, query, newRevID, srcRevID); err != nil {
		return fmt.Errorf("%w: copy revision points: %w", duplicates.ErrStorageFailure, err)
	}
	return nil
}

func (s *Store) insertExistingRouteResolution(ctx context.Context, tx pgx.Tx, src sourceRevisionRow, input duplicates.ResolutionInput, candRevIDs []int64, targetUUID pgtype.UUID, newRevID int64) (int64, error) {
	candRouteUUIDs := make([]pgtype.UUID, len(input.CandidateRouteIDs))
	for i, id := range input.CandidateRouteIDs {
		candRouteUUIDs[i] = pgtype.UUID{Bytes: id, Valid: true}
	}
	var decisionID int64
	query := `
		INSERT INTO route_duplicate_resolutions (
			source_route_id, source_revision_id, decision_kind,
			actor, decided_at, candidate_route_ids, candidate_revision_ids,
			target_route_id, created_revision_id
		) VALUES ($1, $2, 'existing_route', $3, $4, $5, $6, $7, $8)
		RETURNING id;`
	err := tx.QueryRow(ctx, query,
		src.routeID, src.id, input.Actor, input.DecidedAt,
		candRouteUUIDs, candRevIDs, targetUUID, newRevID,
	).Scan(&decisionID)
	if err != nil {
		return 0, fmt.Errorf("%w: insert duplicate resolution: %w", duplicates.ErrStorageFailure, err)
	}
	return decisionID, nil
}

func (s *Store) linkTargetAndSource(ctx context.Context, tx pgx.Tx, newRevID, decisionID, srcRevID int64) error {
	if _, err := tx.Exec(ctx, `UPDATE route_revisions SET duplicate_resolution_id = $1 WHERE id = $2;`, decisionID, newRevID); err != nil {
		return fmt.Errorf("%w: update target revision link: %w", duplicates.ErrStorageFailure, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE route_revisions SET resolved_into_revision_id = $1, duplicate_resolution_id = $2 WHERE id = $3;`, newRevID, decisionID, srcRevID); err != nil {
		return fmt.Errorf("%w: update source revision link: %w", duplicates.ErrStorageFailure, err)
	}
	return nil
}
