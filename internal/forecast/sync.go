package forecast

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// SyncCoordinator reconciles every currently active target revision against
// one WRF 1 km run and promotes it atomically only after every revision
// active at pass start has a terminal attempt (SPEC.md "Model runs and
// promotion"; ADR 0037). It owns no persistence itself — every effect goes
// through its injected dependencies, each already proven in isolation by
// FC-09/15/16/17/18.
type SyncCoordinator struct {
	Targets    TargetRegistry
	Provider   NumericProvider
	Solar      SolarProvider
	RawStore   RawResponseStore
	Values     ValueStore
	Runs       PassCoordinatorStore
	Operations OperationalStore
	Clock      Clock
}

// SyncTargetAttempt reports one target revision's outcome within a pass.
// Err is already a safe, contextual error from IngestTarget — never a raw
// provider/transport cause.
type SyncTargetAttempt struct {
	Revision TargetRevisionID
	Result   IngestTargetResult
	Err      error
}

// SyncPassResult reports what one coordinated pass did.
type SyncPassResult struct {
	Model    string
	Grid     string
	ModelRun time.Time
	RunID    RunID
	PassID   PassID
	Attempts []SyncTargetAttempt
	Promoted bool
	Gaps     int
}

// Succeeded returns the count of attempts that completed without error.
func (r SyncPassResult) Succeeded() int {
	n := 0
	for _, attempt := range r.Attempts {
		if attempt.Err == nil {
			n++
		}
	}
	return n
}

// Failed returns the count of attempts that returned a localized error.
func (r SyncPassResult) Failed() int {
	return len(r.Attempts) - r.Succeeded()
}

// ErrNoRunIdentityConfirmed is returned when every active target failed or
// confirmed no run instant, so no pass could be opened. The prior promoted
// run remains current.
var ErrNoRunIdentityConfirmed = errors.New("forecast: no active target confirmed a run identity")

var errRunIdentityMismatch = errors.New("forecast: target confirmed a different run identity")

// Run executes one coordinated pass over every currently active target
// revision. A nil error with Promoted == false is not a failure: it means
// the pass completed but its run was not newer than the already-promoted
// one (an idempotent replay). A non-nil error means a global failure or
// cancellation — Run stops immediately, never promotes an incomplete pass,
// and the prior promoted run remains current.
func (c *SyncCoordinator) Run(ctx context.Context) (passResult SyncPassResult, runErr error) {
	if ctx == nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: context must not be nil")
	}

	var job SyncJobID
	startedAt := c.Clock()
	if c.Operations != nil {
		job, runErr = c.Operations.StartJob(ctx, startedAt)
		if runErr != nil {
			return SyncPassResult{}, fmt.Errorf("sync active targets: start job: %w", runErr)
		}
		defer func() { c.finishJob(ctx, job, startedAt, passResult, runErr) }()
	}

	targets, err := c.activeTargets(ctx)
	if err != nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: list targets: %w", err)
	}
	if len(targets) == 0 {
		return SyncPassResult{}, nil
	}

	revisionIDs := make([]TargetRevisionID, len(targets))
	for i, target := range targets {
		revisionIDs[i] = target.Revision
	}

	var (
		attempts []SyncTargetAttempt
		passID   PassID
		runID    RunID
		identity NumericForecast
		begun    bool
		gaps     int
	)

	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return SyncPassResult{}, fmt.Errorf("sync active targets: %w", err)
		}

		result, ingestErr := IngestTarget(ctx, target, c.Provider, c.Solar, c.RawStore, c.Values, c.Clock)
		if begun && ingestErr == nil && !result.ModelRun.IsZero() &&
			(result.Model != identity.Model || result.Grid != identity.Grid || !result.ModelRun.Equal(identity.ModelRun)) {
			ingestErr = errRunIdentityMismatch
		}
		attempt := SyncTargetAttempt{Revision: target.Revision, Result: result, Err: ingestErr}
		attempts = append(attempts, attempt)

		if begun {
			if err := c.Runs.RecordAttempt(ctx, passID, target.Revision, ingestErr == nil); err != nil {
				return SyncPassResult{}, fmt.Errorf("sync active targets: record attempt: %w", err)
			}
			if ingestErr != nil && c.Operations != nil {
				if err := c.Operations.RecordAttemptFailure(ctx, passID, target.Revision, syncFailureCategory(ingestErr)); err != nil {
					return SyncPassResult{}, fmt.Errorf("sync active targets: record attempt failure: %w", err)
				}
			}
			continue
		}

		if ingestErr != nil || result.ModelRun.IsZero() {
			continue
		}

		identity = NumericForecast{Model: result.Model, Grid: result.Grid, ModelRun: result.ModelRun}
		if c.Operations != nil {
			if _, recordedGap, err := c.Operations.ObserveRunAndRecordGap(ctx, identity.Model, identity.Grid, identity.ModelRun); err != nil {
				return SyncPassResult{}, fmt.Errorf("sync active targets: observe run: %w", err)
			} else if recordedGap {
				gaps = 1
			}
		}
		passID, runID, err = c.Runs.BeginPass(ctx, identity.Model, identity.Grid, identity.ModelRun, revisionIDs)
		if err != nil {
			return SyncPassResult{}, fmt.Errorf("sync active targets: begin pass: %w", err)
		}
		if c.Operations != nil {
			if err := c.Operations.AttachJobRun(ctx, job, runID); err != nil {
				return SyncPassResult{}, fmt.Errorf("sync active targets: attach job run: %w", err)
			}
		}
		begun = true

		for _, buffered := range attempts {
			if err := c.Runs.RecordAttempt(ctx, passID, buffered.Revision, buffered.Err == nil); err != nil {
				return SyncPassResult{}, fmt.Errorf("sync active targets: record attempt: %w", err)
			}
			if buffered.Err != nil && c.Operations != nil {
				if err := c.Operations.RecordAttemptFailure(ctx, passID, buffered.Revision, syncFailureCategory(buffered.Err)); err != nil {
					return SyncPassResult{}, fmt.Errorf("sync active targets: record attempt failure: %w", err)
				}
			}
		}
	}

	if !begun {
		return SyncPassResult{}, fmt.Errorf("sync active targets: %w", ErrNoRunIdentityConfirmed)
	}

	promoted, err := c.Runs.PromotePass(ctx, passID)
	if err != nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: promote pass: %w", err)
	}

	return SyncPassResult{
		Model:    identity.Model,
		Grid:     identity.Grid,
		ModelRun: identity.ModelRun,
		RunID:    runID,
		PassID:   passID,
		Attempts: attempts,
		Promoted: promoted,
		Gaps:     gaps,
	}, nil
}

func (c *SyncCoordinator) finishJob(ctx context.Context, job SyncJobID, startedAt time.Time, result SyncPassResult, runErr error) {
	finishedAt := c.Clock()
	summary := SyncJobSummary{StartedAt: startedAt, FinishedAt: finishedAt}
	if runErr != nil {
		category := syncFailureCategory(runErr)
		summary.Outcome = SyncOutcomeFailed
		summary.FailureCategory = &category
		if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
			summary.Outcome = SyncOutcomeCanceled
			category = FailureCanceled
			summary.FailureCategory = &category
			canceledContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			_ = c.Operations.FinishJob(canceledContext, job, summary)
			return
		}
		_ = c.Operations.FinishJob(ctx, job, summary)
		return
	}
	if len(result.Attempts) == 0 {
		summary.Outcome = SyncOutcomeNoTargets
		_ = c.Operations.FinishJob(ctx, job, summary)
		return
	}
	runID := result.RunID
	summary.RunID = &runID
	summary.Targets = len(result.Attempts)
	summary.Succeeded = result.Succeeded()
	summary.Failed = result.Failed()
	for _, attempt := range result.Attempts {
		summary.Values += attempt.Result.NumericValues + attempt.Result.SkyConditions
		summary.Absences += attempt.Result.Absences
		summary.Corrections += attempt.Result.Corrections
	}
	summary.Gaps = result.Gaps
	if summary.Failed > 0 || summary.Absences > 0 {
		summary.Outcome = SyncOutcomePartial
	} else {
		summary.Outcome = SyncOutcomeComplete
	}
	_ = c.Operations.FinishJob(ctx, job, summary)
}

func syncFailureCategory(err error) FailureCategory {
	if errors.Is(err, ErrNoRunIdentityConfirmed) || errors.Is(err, errRunIdentityMismatch) {
		return FailureRunIdentity
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return FailureCanceled
	}
	return FailureProvider
}

// activeTargets returns every currently active target reference,
// deduplicated by revision (exact-coordinate sharing means several
// references can carry the same revision — SPEC.md; ADR 0029/0035), keeping
// the first reference encountered per revision and preserving the
// registry's own order.
func (c *SyncCoordinator) activeTargets(ctx context.Context) ([]TargetReference, error) {
	all, err := c.Targets.List(ctx, false)
	if err != nil {
		return nil, err
	}

	seen := make(map[TargetRevisionID]bool, len(all))
	deduped := make([]TargetReference, 0, len(all))
	for _, ref := range all {
		if seen[ref.Revision] {
			continue
		}
		seen[ref.Revision] = true
		deduped = append(deduped, ref)
	}
	return deduped, nil
}
