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
// active at pass start has a terminal attempt. It owns no persistence itself;
// every effect goes through its injected dependencies.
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
func (c *SyncCoordinator) Run(ctx context.Context) (passResult SyncPassResult, runErr error) {
	if ctx == nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: context must not be nil")
	}

	startedAt := c.Clock()
	job, err := c.startJob(ctx, startedAt)
	if err != nil {
		return SyncPassResult{}, err
	}
	defer func() { runErr = c.completeJob(ctx, job, startedAt, passResult, runErr) }()

	// Registered after the job's completion so it runs first (defers are
	// LIFO): the summary then persists the same count the caller logs.
	retriesBefore := c.providerRetries()
	defer func() { passResult.Retries = int(c.providerRetries() - retriesBefore) }()

	return c.runPass(ctx, job)
}

// runPass reconciles every active target, opening the pass at the first
// confirmed run identity, and then attempts promotion.
func (c *SyncCoordinator) runPass(ctx context.Context, job operations.SyncJobID) (SyncPassResult, error) {
	targets, err := c.activeTargets(ctx)
	if err != nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: list targets: %w: %w", operations.ErrPersistence, err)
	}
	if len(targets) == 0 {
		return SyncPassResult{}, nil
	}

	pass := newPassState(targets)
	for _, target := range targets {
		if err := c.reconcileTarget(ctx, job, pass, target); err != nil {
			return SyncPassResult{}, err
		}
	}
	if !pass.begun {
		return SyncPassResult{}, fmt.Errorf("sync active targets: %w", ErrNoRunIdentityConfirmed)
	}

	promoted, err := c.Runs.PromotePass(ctx, pass.id)
	if err != nil {
		return SyncPassResult{}, fmt.Errorf("sync active targets: promote pass: %w: %w", operations.ErrPersistence, err)
	}
	return pass.result(promoted), nil
}

// activeTargets returns every currently active target reference,
// deduplicated by revision because several references at an exact coordinate
// can share one revision. It keeps the first reference encountered per
// revision and preserves the registry's own order.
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
