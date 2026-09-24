package sync

import (
	"context"
	"fmt"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/operations"
)

// passState is what one pass accumulates across its targets. Until a target
// confirms the run identity, attempts are only buffered; once the pass is
// begun, each attempt is also recorded on it as it completes.
type passState struct {
	revisions     []forecast.TargetRevisionID
	attempts      []SyncTargetAttempt
	identity      forecast.NumericForecast
	id            forecast.PassID
	runID         forecast.RunID
	observedRunID forecast.RunID
	gaps          int
	begun         bool
}

func newPassState(targets []forecast.TargetReference) *passState {
	revisions := make([]forecast.TargetRevisionID, len(targets))
	for i, target := range targets {
		revisions[i] = target.Revision
	}
	return &passState{revisions: revisions}
}

// confirmsOtherRun reports whether result confirmed a run other than the
// begun pass's own. Before the pass begins there is no identity to differ.
func (p *passState) confirmsOtherRun(result forecast.IngestTargetResult) bool {
	return p.begun && !result.ModelRun.IsZero() &&
		(result.Model != p.identity.Model || result.Grid != p.identity.Grid || !result.ModelRun.Equal(p.identity.ModelRun))
}

func (p *passState) result(promoted bool) SyncPassResult {
	return SyncPassResult{
		Model:         p.identity.Model,
		Grid:          p.identity.Grid,
		ModelRun:      p.identity.ModelRun,
		RunID:         p.runID,
		ObservedRunID: p.observedRunID,
		PassID:        p.id,
		Attempts:      p.attempts,
		Promoted:      promoted,
		Gaps:          p.gaps,
	}
}

// reconcileTarget ingests one target and adds its attempt to the pass,
// beginning the pass when this is the first target to confirm a run. A
// target's own failure is part of its attempt; only cancellation or a store
// failure is returned.
func (c *SyncCoordinator) reconcileTarget(ctx context.Context, job operations.SyncJobID, pass *passState, target forecast.TargetReference) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("sync active targets: %w", err)
	}
	result, ingestErr := ingestion.IngestTarget(ctx, target, c.Provider, c.Solar, c.RawStore, c.Values, c.Clock)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("sync active targets: %w", err)
	}
	if ingestErr == nil && pass.confirmsOtherRun(result) {
		ingestErr = errRunIdentityMismatch
	}
	pass.attempts = append(pass.attempts, SyncTargetAttempt{Revision: target.Revision, Result: result, Err: ingestErr})

	if pass.begun {
		return c.recordAttempt(ctx, pass.id, target.Revision, ingestErr)
	}
	if ingestErr != nil || result.ModelRun.IsZero() {
		return nil
	}
	return c.beginPass(ctx, job, pass, forecast.NumericForecast{Model: result.Model, Grid: result.Grid, ModelRun: result.ModelRun})
}

// beginPass opens the pass once the first target has confirmed a run
// identity: it observes the run (recording a gap if the cadence jumped),
// begins the pass, attaches it to the operational job, and replays every
// attempt buffered before the identity was known.
func (c *SyncCoordinator) beginPass(ctx context.Context, job operations.SyncJobID, pass *passState, identity forecast.NumericForecast) error {
	if c.Operations != nil {
		observedRunID, recordedGap, err := c.Operations.ObserveRunAndRecordGap(ctx, identity.Model, identity.Grid, identity.ModelRun)
		if err != nil {
			return fmt.Errorf("sync active targets: observe run: %w: %w", operations.ErrPersistence, err)
		}
		pass.observedRunID = observedRunID
		if recordedGap {
			pass.gaps = 1
		}
	}
	passID, runID, err := c.Runs.BeginPass(ctx, identity.Model, identity.Grid, identity.ModelRun, pass.revisions)
	if err != nil {
		return fmt.Errorf("sync active targets: begin pass: %w: %w", operations.ErrPersistence, err)
	}
	if c.Operations != nil {
		if err := c.Operations.AttachJobRun(ctx, job, runID); err != nil {
			return fmt.Errorf("sync active targets: attach job run: %w: %w", operations.ErrPersistence, err)
		}
	}
	for _, attempt := range pass.attempts {
		if err := c.recordAttempt(ctx, passID, attempt.Revision, attempt.Err); err != nil {
			return err
		}
	}
	pass.identity, pass.id, pass.runID, pass.begun = identity, passID, runID, true
	return nil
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
