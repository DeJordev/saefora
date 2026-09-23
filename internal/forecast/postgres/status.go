package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// OperationalStore implements operations.OperationalStore with the FC-20
// operational archive tables and shared observed-run invalidation.
type OperationalStore struct {
	db      generated.DBTX
	queries *generated.Queries
}

// NewOperationalStore builds an OperationalStore over a transaction-capable
// database pool or transaction.
func NewOperationalStore(db generated.DBTX) *OperationalStore {
	return &OperationalStore{db: db, queries: generated.New(db)}
}

var _ operations.OperationalStore = (*OperationalStore)(nil)

// StartJob implements operations.OperationalStore.
func (s *OperationalStore) StartJob(ctx context.Context, startedAt time.Time) (operations.SyncJobID, error) {
	if startedAt.IsZero() {
		return 0, fmt.Errorf("start forecast sync job: started at must not be zero")
	}
	id, err := s.queries.StartForecastSyncJob(ctx, toTimestamptz(startedAt))
	if err != nil {
		return 0, fmt.Errorf("start forecast sync job: %w", err)
	}
	return operations.SyncJobID(id), nil
}

// AttachJobRun implements operations.OperationalStore.
func (s *OperationalStore) AttachJobRun(ctx context.Context, job operations.SyncJobID, run forecast.RunID) error {
	if job <= 0 || run <= 0 {
		return fmt.Errorf("attach forecast sync job run: ids must be positive")
	}
	rows, err := s.queries.AttachForecastSyncJobRun(ctx, generated.AttachForecastSyncJobRunParams{
		RunID: pgtype.Int8{Int64: int64(run), Valid: true},
		ID:    int64(job),
	})
	if err != nil {
		return fmt.Errorf("attach forecast sync job run: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("attach forecast sync job run: job is terminal or already attached")
	}
	return nil
}

// FinishJob implements operations.OperationalStore.
func (s *OperationalStore) FinishJob(ctx context.Context, job operations.SyncJobID, summary operations.SyncJobSummary) error {
	if job <= 0 {
		return fmt.Errorf("finish forecast sync job: id must be positive")
	}
	if err := operations.ValidateSyncJobSummary(summary); err != nil {
		return err
	}
	category := pgtype.Text{}
	if summary.FailureCategory != nil {
		category = pgtype.Text{String: string(*summary.FailureCategory), Valid: true}
	}
	rows, err := s.queries.FinishForecastSyncJob(ctx, generated.FinishForecastSyncJobParams{
		FinishedAt:           toTimestamptz(summary.FinishedAt),
		Outcome:              pgtype.Text{String: string(summary.Outcome), Valid: true},
		FailureCategory:      category,
		TargetCount:          int32(summary.Targets),
		SucceededTargetCount: int32(summary.Succeeded),
		FailedTargetCount:    int32(summary.Failed),
		ValueCount:           int32(summary.Values),
		AbsenceCount:         int32(summary.Absences),
		RejectedCount:        int32(summary.Rejected),
		CorrectionCount:      int32(summary.Corrections),
		GapCount:             int32(summary.Gaps),
		RetryCount:           int32(summary.Retries),
		ID:                   int64(job),
	})
	if err != nil {
		return fmt.Errorf("finish forecast sync job: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("finish forecast sync job: job is already terminal or missing")
	}
	return nil
}

// ObserveRunAndRecordGap implements operations.OperationalStore.
func (s *OperationalStore) ObserveRunAndRecordGap(ctx context.Context, model, grid string, modelRun time.Time) (forecast.RunID, bool, error) {
	observation, err := s.ObservePointRunAndRecordGap(ctx, model, grid, modelRun)
	if err != nil {
		return 0, false, err
	}
	return observation.ObservedRunID, observation.GapRecorded, nil
}

// ObservePointRunAndRecordGap exposes the candidate and resulting observed
// identities to the ephemeral point-query use case without changing the
// monitored sync boundary.
func (s *OperationalStore) ObservePointRunAndRecordGap(ctx context.Context, model, grid string, modelRun time.Time) (forecast.PointRunObservation, error) {
	if err := forecast.ValidateRunIdentity(model, grid, modelRun); err != nil {
		return forecast.PointRunObservation{}, err
	}
	tx, err := beginForecastTx(ctx, s.db)
	if err != nil {
		return forecast.PointRunObservation{}, err
	}
	defer tx.Rollback(ctx)
	queries := generated.New(tx)
	runID, err := upsertForecastRun(ctx, queries, model, grid, modelRun)
	if err != nil {
		return forecast.PointRunObservation{}, fmt.Errorf("upsert observed forecast run: %w", err)
	}
	result, err := queries.AdvanceObservedForecastRunAndRecordGap(ctx, generated.AdvanceObservedForecastRunAndRecordGapParams{Model: model, Grid: grid, CandidateRunID: int64(runID)})
	if err != nil {
		return forecast.PointRunObservation{}, fmt.Errorf("advance observed forecast run and record gap: %w", err)
	}
	if result.Advanced {
		if _, err := queries.DeleteObsoleteForecastPointGenerations(ctx, result.CurrentRunID); err != nil {
			return forecast.PointRunObservation{}, fmt.Errorf("delete obsolete point generations: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return forecast.PointRunObservation{}, fmt.Errorf("commit observed forecast run and gap: %w", err)
	}
	return forecast.PointRunObservation{
		CandidateRunID: runID,
		ObservedRunID:  forecast.RunID(result.CurrentRunID),
		Advanced:       result.Advanced,
		GapRecorded:    result.GapRecorded,
	}, nil
}

// RecordAttemptFailure implements operations.OperationalStore.
func (s *OperationalStore) RecordAttemptFailure(ctx context.Context, pass forecast.PassID, revision forecast.TargetRevisionID, category operations.FailureCategory) error {
	if pass <= 0 || revision <= 0 || !category.Valid() {
		return fmt.Errorf("record forecast sync pass attempt failure: invalid input")
	}
	rows, err := s.queries.RecordForecastSyncPassAttemptFailure(ctx, generated.RecordForecastSyncPassAttemptFailureParams{
		FailureCategory:  pgtype.Text{String: string(category), Valid: true},
		PassID:           int64(pass),
		TargetRevisionID: int64(revision),
	})
	if err != nil {
		return fmt.Errorf("record forecast sync pass attempt failure: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("record forecast sync pass attempt failure: attempt is not a pending failed target")
	}
	return nil
}
