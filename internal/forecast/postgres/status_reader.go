package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// StatusReader implements operations.StatusReader over the FC-20
// operational archive and the run pointers.
type StatusReader struct {
	pool *pgxpool.Pool
}

// NewStatusReader builds a StatusReader over pool.
func NewStatusReader(pool *pgxpool.Pool) *StatusReader {
	return &StatusReader{pool: pool}
}

var _ operations.StatusReader = (*StatusReader)(nil)

const statusRollbackTimeout = time.Second

// ReadStatus implements operations.StatusReader. Every part is read in one
// read-only repeatable-read transaction, so run pointers, jobs and gaps
// describe the same moment even while a sync is writing.
func (r *StatusReader) ReadStatus(ctx context.Context) (operations.OperationalStatus, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return operations.OperationalStatus{}, fmt.Errorf("begin forecast status read: %w", err)
	}
	// A read-only transaction has nothing to commit; rollback only releases it.
	defer func() { _ = rollbackStatusTransaction(ctx, statusRollbackTimeout, tx.Rollback) }()

	status, err := readStatus(ctx, generated.New(tx))
	if err != nil {
		return operations.OperationalStatus{}, fmt.Errorf("read forecast status: %w", err)
	}
	return status, nil
}

func rollbackStatusTransaction(ctx context.Context, timeout time.Duration, rollback func(context.Context) error) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	return rollback(cleanupCtx)
}

func readStatus(ctx context.Context, queries *generated.Queries) (operations.OperationalStatus, error) {
	var status operations.OperationalStatus
	runs, err := queries.ListForecastRunStates(ctx)
	if err != nil {
		return status, fmt.Errorf("list run states: %w", err)
	}
	for _, row := range runs {
		status.Runs = append(status.Runs, operations.RunState{
			Model:    row.Model,
			Grid:     row.Grid,
			Observed: runPointer(row.ObservedRunID, row.ObservedModelRun),
			Promoted: runPointer(row.PromotedRunID, row.PromotedModelRun),
		})
	}

	if status.LastCompleted, err = optionalRow(completedJob)(queries.GetLatestFinishedForecastSyncJob(ctx)); err != nil {
		return status, fmt.Errorf("latest finished job: %w", err)
	}
	if status.LastSuccessful, err = optionalRow(completedJob)(queries.GetLatestSuccessfulForecastSyncJob(ctx)); err != nil {
		return status, fmt.Errorf("latest successful job: %w", err)
	}
	if status.Unfinished, err = optionalRow(unfinishedJob)(queries.GetLatestUnfinishedForecastSyncJob(ctx)); err != nil {
		return status, fmt.Errorf("latest unfinished job: %w", err)
	}

	gapCount, err := queries.CountForecastArchiveGaps(ctx)
	if err != nil {
		return status, fmt.Errorf("count archive gaps: %w", err)
	}
	status.GapCount = int(gapCount)
	if status.LatestGap, err = optionalRow(archiveGap)(queries.GetLatestForecastArchiveGap(ctx)); err != nil {
		return status, fmt.Errorf("latest archive gap: %w", err)
	}
	return status, nil
}

func runPointer(id pgtype.Int8, modelRun pgtype.Timestamptz) *operations.RunPointer {
	if !id.Valid {
		return nil
	}
	return &operations.RunPointer{ID: forecast.RunID(id.Int64), ModelRun: modelRun.Time.UTC()}
}

func optionalRunID(id pgtype.Int8) *forecast.RunID {
	if !id.Valid {
		return nil
	}
	run := forecast.RunID(id.Int64)
	return &run
}

// optionalRow adapts a single-row query result: no row maps to nil, any
// other error passes through, and a row is converted by convert.
func optionalRow[Row, Value any](convert func(Row) Value) func(Row, error) (*Value, error) {
	return func(row Row, err error) (*Value, error) {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		value := convert(row)
		return &value, nil
	}
}

func completedJob(row generated.ForecastSyncJob) operations.CompletedSyncJob {
	var category *operations.FailureCategory
	if row.FailureCategory.Valid {
		value := operations.FailureCategory(row.FailureCategory.String)
		category = &value
	}
	return operations.CompletedSyncJob{
		ID: operations.SyncJobID(row.ID),
		Summary: operations.SyncJobSummary{
			RunID:           optionalRunID(row.RunID),
			StartedAt:       row.StartedAt.Time.UTC(),
			FinishedAt:      row.FinishedAt.Time.UTC(),
			Outcome:         operations.SyncOutcome(row.Outcome.String),
			FailureCategory: category,
			Targets:         int(row.TargetCount),
			Succeeded:       int(row.SucceededTargetCount),
			Failed:          int(row.FailedTargetCount),
			Values:          int(row.ValueCount),
			Absences:        int(row.AbsenceCount),
			Rejected:        int(row.RejectedCount),
			Corrections:     int(row.CorrectionCount),
			Gaps:            int(row.GapCount),
			Retries:         int(row.RetryCount),
		},
	}
}

func unfinishedJob(row generated.GetLatestUnfinishedForecastSyncJobRow) operations.UnfinishedSyncJob {
	return operations.UnfinishedSyncJob{
		ID:        operations.SyncJobID(row.ID),
		StartedAt: row.StartedAt.Time.UTC(),
		RunID:     optionalRunID(row.RunID),
	}
}

func archiveGap(row generated.GetLatestForecastArchiveGapRow) operations.ArchiveGap {
	return operations.ArchiveGap{
		Model:    row.Model,
		Grid:     row.Grid,
		StartsAt: row.StartsAt.Time.UTC(),
		EndsAt:   row.EndsAt.Time.UTC(),
	}
}
