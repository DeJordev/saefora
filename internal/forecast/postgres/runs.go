package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// RunStore implements forecast.PassCoordinatorStore against the run and pass
// tables. Observing a newer run also invalidates older point-cache generations.
type RunStore struct {
	db      generated.DBTX
	queries *generated.Queries
}

// NewRunStore builds a RunStore over a transaction-capable generated.DBTX,
// such as a *pgxpool.Pool or pgx.Tx.
func NewRunStore(db generated.DBTX) *RunStore {
	return &RunStore{db: db, queries: generated.New(db)}
}

var _ forecast.PassCoordinatorStore = (*RunStore)(nil)

// ObserveRun implements forecast.RunObserver.
func (s *RunStore) ObserveRun(ctx context.Context, model, grid string, modelRun time.Time) (forecast.RunID, bool, error) {
	if err := forecast.ValidateRunIdentity(model, grid, modelRun); err != nil {
		return 0, false, err
	}

	tx, err := beginForecastTx(ctx, s.db)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback(ctx)
	queries := generated.New(tx)
	id, err := upsertForecastRun(ctx, queries, model, grid, modelRun)
	if err != nil {
		return 0, false, err
	}

	result, err := queries.AdvanceObservedForecastRun(ctx, generated.AdvanceObservedForecastRunParams{
		Model:        model,
		Grid:         grid,
		CurrentRunID: int64(id),
	})
	if err != nil {
		return 0, false, fmt.Errorf("advance observed forecast run: %w", err)
	}
	if result.Advanced {
		if _, err := queries.DeleteObsoleteForecastPointGenerations(ctx, int64(id)); err != nil {
			return 0, false, fmt.Errorf("delete obsolete point generations: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, fmt.Errorf("commit observed forecast run: %w", err)
	}
	return id, result.Advanced, nil
}

// BeginPass implements forecast.PassCoordinatorStore.
func (s *RunStore) BeginPass(ctx context.Context, model, grid string, modelRun time.Time, activeRevisions []forecast.TargetRevisionID) (forecast.PassID, forecast.RunID, error) {
	if err := forecast.ValidateRunIdentity(model, grid, modelRun); err != nil {
		return 0, 0, err
	}
	for _, revision := range activeRevisions {
		if err := ingestion.ValidateTargetRevisionID(revision); err != nil {
			return 0, 0, err
		}
	}
	revisionIDs := make([]int64, len(activeRevisions))
	for i, revision := range activeRevisions {
		revisionIDs[i] = int64(revision)
	}

	runID, err := s.upsertRun(ctx, model, grid, modelRun)
	if err != nil {
		return 0, 0, err
	}

	passID, err := s.queries.BeginForecastSyncPass(ctx, generated.BeginForecastSyncPassParams{
		RunID:             int64(runID),
		TargetRevisionIds: revisionIDs,
	})
	if err != nil {
		return 0, 0, fmt.Errorf("begin forecast sync pass: %w", err)
	}

	return forecast.PassID(passID), runID, nil
}

// RecordAttempt implements forecast.PassCoordinatorStore.
func (s *RunStore) RecordAttempt(ctx context.Context, pass forecast.PassID, revision forecast.TargetRevisionID, succeeded bool) error {
	if err := ingestion.ValidateTargetRevisionID(revision); err != nil {
		return err
	}

	rows, err := s.queries.RecordForecastSyncPassAttempt(ctx, generated.RecordForecastSyncPassAttemptParams{
		PassID:           int64(pass),
		TargetRevisionID: int64(revision),
		Succeeded:        succeeded,
	})
	if err != nil {
		return fmt.Errorf("record forecast sync pass attempt: %w", err)
	}
	if rows == 0 {
		return forecast.ErrPassAttemptNotPending
	}
	return nil
}

// PromotePass implements forecast.PassCoordinatorStore.
func (s *RunStore) PromotePass(ctx context.Context, pass forecast.PassID) (bool, error) {
	promoted, err := s.queries.PromoteForecastSyncPass(ctx, int64(pass))
	if err != nil {
		return false, fmt.Errorf("promote forecast sync pass: %w", err)
	}
	return promoted, nil
}

// upsertRun get-or-creates the (model, grid, modelRun) run row.
func (s *RunStore) upsertRun(ctx context.Context, model, grid string, modelRun time.Time) (forecast.RunID, error) {
	return upsertForecastRun(ctx, s.queries, model, grid, modelRun)
}

func upsertForecastRun(ctx context.Context, queries *generated.Queries, model, grid string, modelRun time.Time) (forecast.RunID, error) {
	id, err := queries.UpsertForecastRun(ctx, generated.UpsertForecastRunParams{
		Model:    model,
		Grid:     grid,
		ModelRun: toTimestamptz(modelRun),
	})
	if err != nil {
		return 0, fmt.Errorf("upsert forecast run: %w", err)
	}
	return forecast.RunID(id), nil
}
