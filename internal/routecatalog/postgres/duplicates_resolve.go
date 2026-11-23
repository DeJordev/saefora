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
	id                 int64
	routeID            pgtype.UUID
	resolvedIntoRevID  pgtype.Int8
	currentPublicRevID pgtype.Int8
}

// ResolveDuplicate applies an editor's resolution to a duplicate track match atomically.
func (s *Store) ResolveDuplicate(ctx context.Context, input duplicates.ResolutionInput) (duplicates.ResolutionResult, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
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
	candRevIDs, err := verifyCandidates(ctx, tx, input.SourceRouteID, input.SourceRevisionNumber, input.CandidateRouteIDs, input.CandidateRevisionIDs)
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
		if err := requireManualDuplicateTarget(ctx, tx, *input.TargetRouteID); err != nil {
			return duplicates.ResolutionResult{}, err
		}
		return s.resolveExistingRoute(ctx, tx, input, src, candRevIDs)
	case duplicates.DecisionKindDistinctIdentity:
		return s.resolveDistinctIdentity(ctx, tx, input, src, candRevIDs)
	default:
		return duplicates.ResolutionResult{}, duplicates.ErrInvalidInput
	}
}

// A source identity is assigned when its route is created and persists through
// withdrawals. Checking it in the same snapshot avoids crossing origins.
func requireManualDuplicateTarget(ctx context.Context, tx pgx.Tx, routeID uuid.UUID) error {
	var synced bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM route_source_identities WHERE route_id = $1)`,
		pgtype.UUID{Bytes: routeID, Valid: true}).Scan(&synced)
	if err != nil {
		return fmt.Errorf("%w: check target route origin: %w", duplicates.ErrStorageFailure, err)
	}
	if synced {
		return duplicates.ErrInvalidInput
	}
	return nil
}

func (s *Store) lockSourceRevision(ctx context.Context, tx pgx.Tx, routeID uuid.UUID, revNum int) (sourceRevisionRow, error) {
	query := `
		SELECT r.id, r.route_id, r.resolved_into_revision_id, ro.current_public_revision_id, r.origin = 'manual'
		FROM route_revisions r
		JOIN routes ro ON r.route_id = ro.id
		WHERE r.route_id = $1 AND r.revision_number = $2
		FOR UPDATE OF ro, r;`

	var row sourceRevisionRow
	var manual bool
	err := tx.QueryRow(ctx, query, pgtype.UUID{Bytes: routeID, Valid: true}, int32(revNum)).Scan(
		&row.id, &row.routeID, &row.resolvedIntoRevID, &row.currentPublicRevID, &manual,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sourceRevisionRow{}, duplicates.ErrNotFound
		}
		return sourceRevisionRow{}, fmt.Errorf("%w: query source revision: %w", duplicates.ErrStorageFailure, err)
	}
	if !manual {
		return sourceRevisionRow{}, duplicates.ErrInvalidInput
	}
	return row, nil
}

func verifyCandidates(ctx context.Context, tx pgx.Tx, routeID uuid.UUID, revNum int, candidateRouteIDs []uuid.UUID, candidateRevisionIDs []int64) ([]int64, error) {
	currentCandidates, err := findCandidatesInTx(ctx, tx, routeID, revNum)
	if err != nil {
		return nil, err
	}
	return matchingCandidateRevisions(currentCandidates, candidateRouteIDs, candidateRevisionIDs)
}

func matchingCandidateRevisions(currentCandidates []duplicates.Candidate, candidateRouteIDs []uuid.UUID, candidateRevisionIDs []int64) ([]int64, error) {
	candMap := make(map[uuid.UUID][]int64, len(currentCandidates))
	for _, c := range currentCandidates {
		candMap[c.RouteID] = c.MatchedRevisionIDs
	}
	if len(candidateRouteIDs) != len(candMap) {
		return nil, duplicates.ErrStaleCandidates
	}

	var allRevIDs []int64
	seen := make(map[uuid.UUID]struct{}, len(candidateRouteIDs))
	for _, expectedID := range candidateRouteIDs {
		if _, duplicate := seen[expectedID]; duplicate {
			return nil, duplicates.ErrInvalidInput
		}
		seen[expectedID] = struct{}{}
		revIDs, ok := candMap[expectedID]
		if !ok {
			return nil, duplicates.ErrStaleCandidates
		}
		allRevIDs = append(allRevIDs, revIDs...)
	}
	if !sameInt64Set(allRevIDs, candidateRevisionIDs) {
		return nil, duplicates.ErrStaleCandidates
	}
	return allRevIDs, nil
}

func toUUIDArray(ids []uuid.UUID) []pgtype.UUID {
	arr := make([]pgtype.UUID, len(ids))
	for i, id := range ids {
		arr[i] = pgtype.UUID{Bytes: id, Valid: true}
	}
	return arr
}

func (s *Store) resolveDistinctIdentity(ctx context.Context, tx pgx.Tx, input duplicates.ResolutionInput, src sourceRevisionRow, candRevIDs []int64) (duplicates.ResolutionResult, error) {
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
		toUUIDArray(input.CandidateRouteIDs), candRevIDs, *input.Reason,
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
