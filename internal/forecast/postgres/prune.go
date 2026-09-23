package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
	"github.com/DeJordev/saefora/internal/forecast/prune"
)

// PruneStore implements prune.Store using durable job summaries and one
// transaction for both retention deletes.
type PruneStore struct {
	pool *pgxpool.Pool
}

// NewPruneStore builds a PruneStore over pool.
func NewPruneStore(pool *pgxpool.Pool) *PruneStore { return &PruneStore{pool: pool} }

var _ prune.Store = (*PruneStore)(nil)

// Start implements prune.Store.
func (s *PruneStore) Start(ctx context.Context, startedAt time.Time) (prune.JobID, error) {
	if startedAt.IsZero() {
		return 0, fmt.Errorf("start forecast prune job: started at must not be zero")
	}
	id, err := generated.New(s.pool).StartForecastPruneJob(ctx, toTimestamptz(startedAt))
	if err != nil {
		return 0, fmt.Errorf("start forecast prune job: %w", err)
	}
	return prune.JobID(id), nil
}

// DeleteExpired implements prune.Store. Both deletes share one transaction,
// so a failure leaves neither applied.
func (s *PruneStore) DeleteExpired(ctx context.Context, cutoff time.Time) (int64, int64, error) {
	tx, err := beginForecastTx(ctx, s.pool)
	if err != nil {
		return 0, 0, fmt.Errorf("begin forecast prune deletes: %w", err)
	}
	defer tx.Rollback(ctx)
	queries := generated.New(tx)
	raw, err := queries.DeleteForecastRawResponsesOlderThan(ctx, toTimestamptz(cutoff))
	if err != nil {
		return 0, 0, fmt.Errorf("delete expired forecast raw responses: %w", err)
	}
	point, err := queries.DeleteForecastPointGenerationsNotCurrent(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("delete obsolete forecast point generations: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, fmt.Errorf("commit forecast prune deletes: %w", err)
	}
	return raw, point, nil
}

// Finish implements prune.Store. It refuses to overwrite a terminal job.
func (s *PruneStore) Finish(ctx context.Context, id prune.JobID, summary prune.Summary) error {
	if id <= 0 {
		return fmt.Errorf("finish forecast prune job: id must be positive")
	}
	if err := prune.ValidateSummary(summary); err != nil {
		return err
	}
	category := pgtype.Text{}
	if summary.FailureCategory != "" {
		category = pgtype.Text{String: string(summary.FailureCategory), Valid: true}
	}
	rows, err := generated.New(s.pool).FinishForecastPruneJob(ctx, generated.FinishForecastPruneJobParams{
		FinishedAt: toTimestamptz(summary.FinishedAt), Outcome: pgtype.Text{String: string(summary.Outcome), Valid: true},
		FailureCategory: category, RawResponseCount: summary.RawResponses,
		PointGenerationCount: summary.PointGenerations, ID: int64(id),
	})
	if err != nil {
		return fmt.Errorf("finish forecast prune job: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("finish forecast prune job: job is already terminal or missing")
	}
	return nil
}
