package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// RunStore implements forecast.PassCoordinatorStore against the FC-18
// forecast_runs/forecast_observed_runs/forecast_promoted_runs/
// forecast_sync_passes/forecast_sync_pass_targets schema.
type RunStore struct {
	queries *generated.Queries
}

// NewRunStore builds a RunStore over db, which may be a *pgxpool.Pool or any
// other generated.DBTX.
func NewRunStore(db generated.DBTX) *RunStore {
	return &RunStore{queries: generated.New(db)}
}

var _ forecast.PassCoordinatorStore = (*RunStore)(nil)

// ObserveRun implements forecast.RunObserver.
func (s *RunStore) ObserveRun(ctx context.Context, model, grid string, modelRun time.Time) (forecast.RunID, bool, error) {
	if err := forecast.ValidateRunIdentity(model, grid, modelRun); err != nil {
		return 0, false, err
	}

	id, err := s.upsertRun(ctx, model, grid, modelRun)
	if err != nil {
		return 0, false, err
	}

	current, err := s.queries.AdvanceObservedForecastRun(ctx, generated.AdvanceObservedForecastRunParams{
		Model:        model,
		Grid:         grid,
		CurrentRunID: int64(id),
	})
	if err != nil {
		return 0, false, fmt.Errorf("advance observed forecast run: %w", err)
	}
	return id, current == int64(id), nil
}

// BeginPass implements forecast.PassCoordinatorStore.
func (s *RunStore) BeginPass(ctx context.Context, model, grid string, modelRun time.Time, activeRevisions []forecast.TargetRevisionID) (forecast.PassID, forecast.RunID, error) {
	if err := forecast.ValidateRunIdentity(model, grid, modelRun); err != nil {
		return 0, 0, err
	}
	for _, revision := range activeRevisions {
		if err := forecast.ValidateTargetRevisionID(revision); err != nil {
			return 0, 0, err
		}
	}

	runID, err := s.upsertRun(ctx, model, grid, modelRun)
	if err != nil {
		return 0, 0, err
	}

	passID, err := s.queries.BeginForecastSyncPass(ctx, int64(runID))
	if err != nil {
		return 0, 0, fmt.Errorf("begin forecast sync pass: %w", err)
	}

	for _, revision := range activeRevisions {
		if err := s.queries.SnapshotForecastSyncPassTarget(ctx, generated.SnapshotForecastSyncPassTargetParams{
			PassID:           passID,
			TargetRevisionID: int64(revision),
		}); err != nil {
			return 0, 0, fmt.Errorf("snapshot forecast sync pass target: %w", err)
		}
	}

	return forecast.PassID(passID), runID, nil
}

// RecordAttempt implements forecast.PassCoordinatorStore.
func (s *RunStore) RecordAttempt(ctx context.Context, pass forecast.PassID, revision forecast.TargetRevisionID, succeeded bool) error {
	if err := forecast.ValidateTargetRevisionID(revision); err != nil {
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
	id, err := s.queries.UpsertForecastRun(ctx, generated.UpsertForecastRunParams{
		Model:    model,
		Grid:     grid,
		ModelRun: toTimestamptz(modelRun),
	})
	if err != nil {
		return 0, fmt.Errorf("upsert forecast run: %w", err)
	}
	return forecast.RunID(id), nil
}
