// Package sync coordinates a complete monitored forecast pass and promotion.
package sync

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	"github.com/DeJordev/saefora/internal/forecast/targets"
)

// SyncCoordinator reconciles every currently active target revision against
// one WRF 1 km run and promotes it atomically only after every revision
// active at pass start has a terminal attempt (SPEC.md "Model runs and
// promotion"; ADR 0037). It owns no persistence itself — every effect goes
// through its injected dependencies, each already proven in isolation by
// FC-09/15/16/17/18.
type SyncCoordinator struct {
	Targets    targets.TargetRegistry
	Provider   forecast.NumericProvider
	Solar      forecast.SolarProvider
	RawStore   ingestion.RawResponseStore
	Values     ingestion.ValueStore
	Runs       forecast.PassCoordinatorStore
	Operations operations.OperationalStore
	Clock      forecast.Clock
	// Retries reads the provider client's retry counter. It is optional; a
	// nil counter reports zero retries. One counter must not serve concurrent
	// jobs, since each job reports the counter's change while it ran.
	Retries RetryCounter
}

// RetryCounter reports how many provider attempts have been retried so far.
// The value only grows; the coordinator reports the difference between the
// start and the end of a job.
type RetryCounter interface {
	Retries() int64
}

// SyncTargetAttempt reports one target revision's outcome within a pass.
// Err is already a safe, contextual error from IngestTarget — never a raw
// provider/transport cause.
type SyncTargetAttempt struct {
	Revision forecast.TargetRevisionID
	Result   forecast.IngestTargetResult
	Err      error
}

// SyncPassResult reports what one coordinated pass did.
type SyncPassResult struct {
	Model    string
	Grid     string
	ModelRun time.Time
	RunID    forecast.RunID
	// ObservedRunID is the globally observed run returned by the operational
	// store; an older replay can differ from RunID.
	ObservedRunID forecast.RunID
	PassID        forecast.PassID
	Attempts      []SyncTargetAttempt
	Promoted      bool
	Gaps          int
	// Retries counts the provider attempts retried during the job. Unlike the
	// other fields it is also set when Run returns an error.
	Retries int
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
// one (an idempotent replay). A global failure or cancellation stops the
// pass without promoting an incomplete run. A summary-finalization error
// can accompany an already completed and promoted pass; callers report the
// error without undoing that promotion.
//
// Run stays over AGENTS.md's 40-logical-line guideline (job bootstrap,
// pass-opening via beginPass, and result assembly are already extracted):
// the per-target loop is one state machine tracking begun/attempts/passID
// across iterations, and splitting "process one target" out would only
// relocate that shared mutable state across a function boundary rather
// than remove it, trading one long function for a longer parameter list.
func (c *SyncCoordinator) Run(ctx context.Context) (passResult SyncPassResult, runErr error) {
	if ctx == nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: context must not be nil")
	}

	var job operations.SyncJobID
	startedAt := c.Clock()
	if c.Operations != nil {
		job, runErr = c.Operations.StartJob(ctx, startedAt)
		if runErr != nil {
			return SyncPassResult{}, fmt.Errorf("sync active targets: start job: %w: %w", operations.ErrPersistence, runErr)
		}
		defer func() {
			if runErr != nil && ctx.Err() != nil && !errors.Is(runErr, ctx.Err()) {
				// A store may surface an interrupted call as its own error;
				// the pass was still canceled, and both the summary and the
				// caller must classify it that way.
				runErr = errors.Join(runErr, ctx.Err())
			}
			if err := c.finishJob(ctx, job, startedAt, passResult, runErr); err != nil {
				runErr = errors.Join(runErr, fmt.Errorf("sync active targets: finish job: %w: %w", operations.ErrPersistence, err))
			}
		}()
	}

	// Registered after the job's finalization so it runs first (defers are
	// LIFO): the summary then persists the same count the caller logs.
	retriesBefore := c.providerRetries()
	defer func() { passResult.Retries = int(c.providerRetries() - retriesBefore) }()

	targets, err := c.activeTargets(ctx)
	if err != nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: list targets: %w: %w", operations.ErrPersistence, err)
	}
	if len(targets) == 0 {
		return SyncPassResult{}, nil
	}

	revisionIDs := make([]forecast.TargetRevisionID, len(targets))
	for i, target := range targets {
		revisionIDs[i] = target.Revision
	}

	var (
		attempts      []SyncTargetAttempt
		passID        forecast.PassID
		runID         forecast.RunID
		observedRunID forecast.RunID
		identity      forecast.NumericForecast
		begun         bool
		gaps          int
	)

	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return SyncPassResult{}, fmt.Errorf("sync active targets: %w", err)
		}

		result, ingestErr := ingestion.IngestTarget(ctx, target, c.Provider, c.Solar, c.RawStore, c.Values, c.Clock)
		if err := ctx.Err(); err != nil {
			return SyncPassResult{}, fmt.Errorf("sync active targets: %w", err)
		}
		if begun && ingestErr == nil && !result.ModelRun.IsZero() &&
			(result.Model != identity.Model || result.Grid != identity.Grid || !result.ModelRun.Equal(identity.ModelRun)) {
			ingestErr = errRunIdentityMismatch
		}
		attempt := SyncTargetAttempt{Revision: target.Revision, Result: result, Err: ingestErr}
		attempts = append(attempts, attempt)

		if begun {
			if err := c.recordAttempt(ctx, passID, target.Revision, ingestErr); err != nil {
				return SyncPassResult{}, err
			}
			continue
		}

		if ingestErr != nil || result.ModelRun.IsZero() {
			continue
		}

		identity = forecast.NumericForecast{Model: result.Model, Grid: result.Grid, ModelRun: result.ModelRun}
		passID, runID, observedRunID, gaps, err = c.beginPass(ctx, job, identity, revisionIDs, attempts)
		if err != nil {
			return SyncPassResult{}, err
		}
		begun = true
	}

	if !begun {
		return SyncPassResult{}, fmt.Errorf("sync active targets: %w", ErrNoRunIdentityConfirmed)
	}

	promoted, err := c.Runs.PromotePass(ctx, passID)
	if err != nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: promote pass: %w: %w", operations.ErrPersistence, err)
	}

	return SyncPassResult{
		Model:         identity.Model,
		Grid:          identity.Grid,
		ModelRun:      identity.ModelRun,
		RunID:         runID,
		ObservedRunID: observedRunID,
		PassID:        passID,
		Attempts:      attempts,
		Promoted:      promoted,
		Gaps:          gaps,
	}, nil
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

func (c *SyncCoordinator) providerRetries() int64 {
	if c.Retries == nil {
		return 0
	}
	return c.Retries.Retries()
}

// beginPass opens the pass once the first target has confirmed a run
// identity: it observes the run (recording a gap if the cadence jumped),
// begins the pass, attaches it to the operational job, and replays every
// attempt buffered before the identity was known.
func (c *SyncCoordinator) beginPass(ctx context.Context, job operations.SyncJobID, identity forecast.NumericForecast, revisionIDs []forecast.TargetRevisionID, buffered []SyncTargetAttempt) (passID forecast.PassID, runID forecast.RunID, observedRunID forecast.RunID, gaps int, err error) {
	if c.Operations != nil {
		var recordedGap bool
		if observedRunID, recordedGap, err = c.Operations.ObserveRunAndRecordGap(ctx, identity.Model, identity.Grid, identity.ModelRun); err != nil {
			return 0, 0, 0, 0, fmt.Errorf("sync active targets: observe run: %w: %w", operations.ErrPersistence, err)
		}
		if recordedGap {
			gaps = 1
		}
	}
	passID, runID, err = c.Runs.BeginPass(ctx, identity.Model, identity.Grid, identity.ModelRun, revisionIDs)
	if err != nil {
		return 0, 0, 0, gaps, fmt.Errorf("sync active targets: begin pass: %w: %w", operations.ErrPersistence, err)
	}
	if c.Operations != nil {
		if err := c.Operations.AttachJobRun(ctx, job, runID); err != nil {
			return 0, 0, 0, gaps, fmt.Errorf("sync active targets: attach job run: %w: %w", operations.ErrPersistence, err)
		}
	}
	for _, attempt := range buffered {
		if err := c.recordAttempt(ctx, passID, attempt.Revision, attempt.Err); err != nil {
			return 0, 0, 0, gaps, err
		}
	}
	return passID, runID, observedRunID, gaps, nil
}

// recordAttempt records one target revision's terminal attempt on the open
// pass and, on a localized failure, its safe failure category.
func (c *SyncCoordinator) recordAttempt(ctx context.Context, passID forecast.PassID, revision forecast.TargetRevisionID, attemptErr error) error {
	if err := c.Runs.RecordAttempt(ctx, passID, revision, attemptErr == nil); err != nil {
		return fmt.Errorf("sync active targets: record attempt: %w: %w", operations.ErrPersistence, err)
	}
	if attemptErr != nil && c.Operations != nil {
		if err := c.Operations.RecordAttemptFailure(ctx, passID, revision, ClassifyFailure(attemptErr)); err != nil {
			return fmt.Errorf("sync active targets: record attempt failure: %w: %w", operations.ErrPersistence, err)
		}
	}
	return nil
}

// activeTargets returns every currently active target reference,
// deduplicated by revision (exact-coordinate sharing means several
// references can carry the same revision — SPEC.md; ADR 0029/0035), keeping
// the first reference encountered per revision and preserving the
// registry's own order.
func (c *SyncCoordinator) activeTargets(ctx context.Context) ([]forecast.TargetReference, error) {
	all, err := c.Targets.List(ctx, false)
	if err != nil {
		return nil, err
	}

	seen := make(map[forecast.TargetRevisionID]bool, len(all))
	deduped := make([]forecast.TargetReference, 0, len(all))
	for _, ref := range all {
		if seen[ref.Revision] {
			continue
		}
		seen[ref.Revision] = true
		deduped = append(deduped, ref)
	}
	return deduped, nil
}
