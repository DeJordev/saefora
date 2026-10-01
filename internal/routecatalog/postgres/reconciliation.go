package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/reconcile"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var _ reconcile.Store = (*Store)(nil)

// ListReconciliationCandidates selects one deterministic queue across all
// categories, with never-attempted revisions before the oldest attempt order.
func (s *Store) ListReconciliationCandidates(ctx context.Context, at time.Time, limit int) ([]reconcile.Candidate, error) {
	rows, err := generated.New(s.pool).ListReconciliationCandidates(ctx, generated.ListReconciliationCandidatesParams{At: pgtype.Timestamptz{Time: at, Valid: true}, RowLimit: int32(limit)})
	if err != nil {
		return nil, fmt.Errorf("list reconciliation candidates: %w", err)
	}
	candidates := make([]reconcile.Candidate, len(rows))
	for i, r := range rows {
		candidates[i] = reconcile.Candidate{RevisionID: r.RevisionID, Key: staging.RevisionKey{RouteID: uuid.UUID(r.RouteID.Bytes), RevisionNumber: int(r.RevisionNumber)}, Category: reconcile.Category(r.Category)}
	}
	return candidates, nil
}

// RecordReconciliationAttempt autocommits selection metadata independently of
// expiry/closure transactions. Equal clock instants are ordered by a sequence.
func (s *Store) RecordReconciliationAttempt(ctx context.Context, revisionID int64, at time.Time) error {
	if err := generated.New(s.pool).RecordReconciliationAttempt(ctx, generated.RecordReconciliationAttemptParams{RouteRevisionID: revisionID, AttemptedAt: pgtype.Timestamptz{Time: at, Valid: true}}); err != nil {
		return fmt.Errorf("record reconciliation attempt: %w", err)
	}
	return nil
}
