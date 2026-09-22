package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// txBeginner opens the transaction a StatusReader reads through; a pool
// satisfies it.
type txBeginner interface {
	BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error)
}

// StatusReader implements operations.StatusReader over the FC-20
// operational archive and the run pointers.
type StatusReader struct {
	db txBeginner
}

// NewStatusReader builds a StatusReader over db.
func NewStatusReader(db txBeginner) *StatusReader {
	return &StatusReader{db: db}
}

var _ operations.StatusReader = (*StatusReader)(nil)

// ReadStatus implements operations.StatusReader. Every part is read in one
// read-only repeatable-read transaction, so run pointers, jobs and gaps
// describe the same moment even while a sync is writing.
func (r *StatusReader) ReadStatus(ctx context.Context) (operations.OperationalStatus, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return operations.OperationalStatus{}, fmt.Errorf("begin forecast status read: %w", err)
	}
	// A read-only transaction has nothing to commit; rollback only releases it.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	status, err := readStatus(ctx, generated.New(tx))
	if err != nil {
		return operations.OperationalStatus{}, fmt.Errorf("read forecast status: %w", err)
	}
	return status, nil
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

	if status.LastCompleted, err = optionalJob(queries.GetLatestFinishedForecastSyncJob(ctx)); err != nil {
		return status, fmt.Errorf("latest finished job: %w", err)
	}
	if status.LastSuccessful, err = optionalJob(queries.GetLatestSuccessfulForecastSyncJob(ctx)); err != nil {
		return status, fmt.Errorf("latest successful job: %w", err)
	}
	if status.Unfinished, err = unfinishedJob(queries.GetLatestUnfinishedForecastSyncJob(ctx)); err != nil {
		return status, fmt.Errorf("latest unfinished job: %w", err)
	}

	gapCount, err := queries.CountForecastArchiveGaps(ctx)
	if err != nil {
		return status, fmt.Errorf("count archive gaps: %w", err)
	}
	status.GapCount = int(gapCount)
	if status.LatestGap, err = latestGap(queries.GetLatestForecastArchiveGap(ctx)); err != nil {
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

func optionalJob(row generated.ForecastSyncJob, err error) (*operations.CompletedSyncJob, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var category *operations.FailureCategory
	if row.FailureCategory.Valid {
		value := operations.FailureCategory(row.FailureCategory.String)
		category = &value
	}
	return &operations.CompletedSyncJob{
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
		},
	}, nil
}

func unfinishedJob(row generated.GetLatestUnfinishedForecastSyncJobRow, err error) (*operations.UnfinishedSyncJob, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &operations.UnfinishedSyncJob{
		ID:        operations.SyncJobID(row.ID),
		StartedAt: row.StartedAt.Time.UTC(),
		RunID:     optionalRunID(row.RunID),
	}, nil
}

func latestGap(row generated.GetLatestForecastArchiveGapRow, err error) (*operations.ArchiveGap, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &operations.ArchiveGap{
		Model:    row.Model,
		Grid:     row.Grid,
		StartsAt: row.StartsAt.Time.UTC(),
		EndsAt:   row.EndsAt.Time.UTC(),
	}, nil
}
