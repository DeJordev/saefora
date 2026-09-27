package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

func (s *Store) handleExistingResolution(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, src sourceRevisionRow) (duplicates.ResolutionResult, bool, error) {
	var decision storedDuplicateResolution
	query := `
		SELECT id, decision_kind, actor, decided_at, candidate_route_ids,
		       candidate_revision_ids, target_route_id, created_revision_id, distinct_reason
		FROM route_duplicate_resolutions
		WHERE source_route_id = $1 AND source_revision_id = $2
		ORDER BY created_at DESC, id DESC LIMIT 1;`
	err := tx.QueryRow(ctx, query, src.routeID, src.id).Scan(
		&decision.id, &decision.kind, &decision.actor, &decision.decidedAt,
		&decision.candidateRouteIDs, &decision.candidateRevisionIDs,
		&decision.targetRouteID, &decision.createdRevisionID, &decision.reason,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if src.resolvedIntoRevID.Valid {
				return duplicates.ResolutionResult{}, true, duplicates.ErrSourceAlreadyConsumed
			}
			return duplicates.ResolutionResult{}, false, nil
		}
		return duplicates.ResolutionResult{}, false, fmt.Errorf("%w: query existing resolution: %w", duplicates.ErrStorageFailure, err)
	}
	if !decision.matches(input) {
		return duplicates.ResolutionResult{}, true, duplicates.ErrConflict
	}
	if decision.kind == string(duplicates.DecisionKindDistinctIdentity) {
		return duplicates.ResolutionResult{
			DecisionID:           decision.id,
			DecisionKind:         duplicates.DecisionKindDistinctIdentity,
			SourceRouteID:        input.SourceRouteID,
			SourceRevisionNumber: input.SourceRevisionNumber,
		}, true, nil
	}
	return replayExistingRouteResolution(ctx, tx, input, decision)
}

func replayExistingRouteResolution(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, decision storedDuplicateResolution) (duplicates.ResolutionResult, bool, error) {
	var newRevNum int32
	if err := tx.QueryRow(ctx, `SELECT revision_number FROM route_revisions WHERE id = $1`, decision.createdRevisionID.Int64).Scan(&newRevNum); err != nil {
		return duplicates.ResolutionResult{}, true, fmt.Errorf("%w: query created revision number: %w", duplicates.ErrStorageFailure, err)
	}
	revNumInt := int(newRevNum)
	createdID := decision.createdRevisionID.Int64
	return duplicates.ResolutionResult{
		DecisionID: decision.id, DecisionKind: duplicates.DecisionKindExistingRoute,
		SourceRouteID: input.SourceRouteID, SourceRevisionNumber: input.SourceRevisionNumber,
		NewRouteID: input.TargetRouteID, NewRevisionNumber: &revNumInt, NewRevisionID: &createdID,
	}, true, nil
}

type storedDuplicateResolution struct {
	id                   int64
	kind                 string
	actor                string
	decidedAt            time.Time
	candidateRouteIDs    []pgtype.UUID
	candidateRevisionIDs []int64
	targetRouteID        pgtype.UUID
	createdRevisionID    pgtype.Int8
	reason               pgtype.Text
}

func (d storedDuplicateResolution) matches(input duplicates.ResolutionInput) bool {
	if d.kind != string(input.DecisionKind) || d.actor != input.Actor || !d.decidedAt.Equal(input.DecidedAt.Truncate(time.Microsecond)) {
		return false
	}
	if !sameUUIDSet(d.candidateRouteIDs, input.CandidateRouteIDs) || !sameInt64Set(d.candidateRevisionIDs, input.CandidateRevisionIDs) {
		return false
	}
	if input.DecisionKind == duplicates.DecisionKindExistingRoute {
		return d.matchesExistingRoute(input)
	}
	return d.matchesDistinctIdentity(input)
}

func (d storedDuplicateResolution) matchesExistingRoute(input duplicates.ResolutionInput) bool {
	return input.TargetRouteID != nil && d.targetRouteID.Valid && d.targetRouteID.Bytes == *input.TargetRouteID && input.Reason == nil
}

func (d storedDuplicateResolution) matchesDistinctIdentity(input duplicates.ResolutionInput) bool {
	return input.TargetRouteID == nil && input.Reason != nil && d.reason.Valid && d.reason.String == *input.Reason
}

func sameUUIDSet(stored []pgtype.UUID, supplied []uuid.UUID) bool {
	if len(stored) != len(supplied) {
		return false
	}
	remaining := make(map[uuid.UUID]struct{}, len(stored))
	for _, id := range stored {
		remaining[id.Bytes] = struct{}{}
	}
	for _, id := range supplied {
		if _, ok := remaining[id]; !ok {
			return false
		}
		delete(remaining, id)
	}
	return len(remaining) == 0
}

func sameInt64Set(stored, supplied []int64) bool {
	if len(stored) != len(supplied) {
		return false
	}
	remaining := make(map[int64]struct{}, len(stored))
	for _, id := range stored {
		remaining[id] = struct{}{}
	}
	for _, id := range supplied {
		if _, ok := remaining[id]; !ok {
			return false
		}
		delete(remaining, id)
	}
	return len(remaining) == 0
}

func (s *Store) resolveExistingRoute(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, src sourceRevisionRow, candRevIDs []int64) (duplicates.ResolutionResult, error) {
	targetUUID, nextRevNum, err := s.prepareTargetRoute(ctx, tx, *input.TargetRouteID)
	if err != nil {
		return duplicates.ResolutionResult{}, err
	}
	newRevID, err := s.insertTargetRevision(ctx, tx, targetUUID, nextRevNum, src.id)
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
	var locked int
	err := tx.QueryRow(ctx, `SELECT 1 FROM routes WHERE id = $1 FOR UPDATE;`, targetUUID).Scan(&locked)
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

func (s *Store) insertTargetRevision(ctx context.Context, tx pgx.Tx, targetUUID pgtype.UUID, nextRevNum int32, srcRevID int64) (int64, error) {
	query := `
		INSERT INTO route_revisions (
			route_id, revision_number, source, raw_gpx, track, distance_m, calculated_ascent_m,
			name_gl, short_description_gl, name_es, short_description_es, spanish_review_status,
			author, rights_basis, rights_description, public_attribution,
			permission_evidence_reference, rights_reviewed_at, rights_review_status,
			access_reviewed_at, access_review_status, permission_expires_at,
			intended_duration_minutes, editorial_ascent_m, editorial_ascent_source,
			derived_from_revision_id
		)
		SELECT
			$1, $2, source, raw_gpx, track, distance_m, calculated_ascent_m,
			name_gl, short_description_gl, name_es, short_description_es, spanish_review_status,
			author, rights_basis, rights_description, public_attribution,
			permission_evidence_reference, rights_reviewed_at, rights_review_status,
			access_reviewed_at, access_review_status, permission_expires_at,
			intended_duration_minutes, editorial_ascent_m, editorial_ascent_source,
			id
		FROM route_revisions
		WHERE id = $3
		RETURNING id;`

	var newRevID int64
	err := tx.QueryRow(ctx, query, targetUUID, nextRevNum, srcRevID).Scan(&newRevID)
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
		toUUIDArray(input.CandidateRouteIDs), candRevIDs, targetUUID, newRevID,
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
