package sync

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/operations"
)

// startJob opens the operational job record. Without an operational store
// there is no job, and it returns the zero SyncJobID.
func (c *SyncCoordinator) startJob(ctx context.Context, startedAt time.Time) (operations.SyncJobID, error) {
	if c.Operations == nil {
		return 0, nil
	}
	job, err := c.Operations.StartJob(ctx, startedAt)
	if err != nil {
		return 0, fmt.Errorf("sync active targets: start job: %w: %w", operations.ErrPersistence, err)
	}
	return job, nil
}

// completeJob persists the job's terminal summary and returns the error Run
// reports. Without an operational store it returns runErr unchanged.
func (c *SyncCoordinator) completeJob(ctx context.Context, job operations.SyncJobID, startedAt time.Time, result SyncPassResult, runErr error) error {
	if c.Operations == nil {
		return runErr
	}
	if runErr != nil && ctx.Err() != nil && !errors.Is(runErr, ctx.Err()) {
		// A store may surface an interrupted call as its own error; the pass
		// was still canceled, and both the summary and the caller must
		// classify it that way.
		runErr = errors.Join(runErr, ctx.Err())
	}
	if err := c.finishJob(ctx, job, startedAt, result, runErr); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("sync active targets: finish job: %w: %w", operations.ErrPersistence, err))
	}
	return runErr
}

func (c *SyncCoordinator) finishJob(ctx context.Context, job operations.SyncJobID, startedAt time.Time, result SyncPassResult, runErr error) error {
	finishedAt := c.Clock()
	summary := operations.SyncJobSummary{StartedAt: startedAt, FinishedAt: finishedAt, Retries: result.Retries}
	if runErr != nil {
		category := ClassifyFailure(runErr)
		summary.FailureCategory = &category
		if category == operations.FailureCanceled {
			summary.Outcome = operations.SyncOutcomeCanceled
			canceledContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			return c.Operations.FinishJob(canceledContext, job, summary)
		}
		summary.Outcome = operations.SyncOutcomeFailed
		return c.Operations.FinishJob(ctx, job, summary)
	}
	if len(result.Attempts) == 0 {
		summary.Outcome = operations.SyncOutcomeNoTargets
		return c.Operations.FinishJob(ctx, job, summary)
	}
	runID := result.RunID
	summary.RunID = &runID
	summary.Targets = len(result.Attempts)
	summary.Succeeded = result.Succeeded()
	summary.Failed = result.Failed()
	for _, attempt := range result.Attempts {
		summary.Values += attempt.Result.NumericValues + attempt.Result.SkyConditions
		summary.Absences += attempt.Result.Absences
		summary.Rejected += attempt.Result.Rejected
		summary.Corrections += attempt.Result.Corrections
	}
	summary.Gaps = result.Gaps
	if summary.Failed > 0 || summary.Absences > 0 {
		summary.Outcome = operations.SyncOutcomePartial
	} else {
		summary.Outcome = operations.SyncOutcomeComplete
	}
	return c.Operations.FinishJob(ctx, job, summary)
}
