package forecast

import (
	"context"
	"errors"
	"time"
)

// RunID identifies a row in the forecast_runs registry: one (Model, Grid,
// ModelRun) identity forecast-core has learned of, whether through monitored
// sync or an arbitrary point query.
type RunID int64

// ObservedRunIdentity identifies the globally observed run for one model and
// grid at the time it was read.
type ObservedRunIdentity struct {
	ID       RunID
	ModelRun time.Time
}

// PointRunObservation records both the candidate point-query run and the
// globally observed run after an atomic observation attempt.
type PointRunObservation struct {
	CandidateRunID RunID
	ObservedRunID  RunID
	Advanced       bool
	GapRecorded    bool
}

// PassID identifies one sync pass: an attempt to reconcile every target
// revision active at the moment the pass began, against one candidate run.
type PassID int64

// RunObserver records that a caller has learned of a run and advances the
// globally observed pointer when it is newer (SPEC.md "Model runs and
// promotion"). It never demotes an already-observed run and is shared by
// monitored sync (FC-19) and point-query observation (FC-28).
type RunObserver interface {
	// ObserveRun get-or-creates the (model, grid, modelRun) run row and
	// advances the observed pointer for (model, grid) if modelRun is newer
	// than the currently observed one. advanced reports whether the pointer
	// moved.
	ObserveRun(ctx context.Context, model, grid string, modelRun time.Time) (id RunID, advanced bool, err error)
}

// PassCoordinatorStore is the persistence boundary a future multi-target
// coordinator (FC-19) uses to snapshot active targets, record each one's
// terminal attempt and promote atomically. FC-18 implements this store; it
// does not implement the coordinator that calls it.
type PassCoordinatorStore interface {
	RunObserver

	// BeginPass get-or-creates the run row for (model, grid, modelRun),
	// opens a new pass against it, and snapshots every revision in
	// activeRevisions as a pending attempt. activeRevisions must be the
	// caller's own just-read active-revision list — this store does not
	// query target state itself, keeping the snapshot's source of truth at
	// the call site.
	BeginPass(ctx context.Context, model, grid string, modelRun time.Time, activeRevisions []TargetRevisionID) (PassID, RunID, error)

	// RecordAttempt marks one snapshot revision's terminal outcome. It
	// returns an error wrapping ErrPassAttemptNotPending when revision is
	// not part of the pass's own snapshot, or was already recorded.
	RecordAttempt(ctx context.Context, pass PassID, revision TargetRevisionID, succeeded bool) error

	// PromotePass atomically advances the promoted pointer for the pass's
	// (model, grid) to its run, but only when every snapshotted revision has
	// a terminal attempt and the pass's run is newer than the currently
	// promoted one. promoted reports whether the pointer moved; false with a
	// nil error means the pass is not yet complete or not newer — not an
	// error condition. The coordinator decides whether to retry or report
	// incomplete.
	PromotePass(ctx context.Context, pass PassID) (promoted bool, err error)
}

// RunValidationError reports run/pass input rejected before any database
// I/O.
type RunValidationError struct{ Reason string }

// Error implements error.
func (e RunValidationError) Error() string { return "invalid forecast run: " + e.Reason }

// ErrPassAttemptNotPending is returned by RecordAttempt when revision is not
// part of the pass's own snapshot, or its attempt was already recorded.
var ErrPassAttemptNotPending = errors.New("forecast: target revision is not a pending attempt for this pass")

// ValidateRunIdentity rejects a blank model/grid or zero model run before
// any database I/O.
func ValidateRunIdentity(model, grid string, modelRun time.Time) error {
	if model == "" {
		return RunValidationError{Reason: "model must not be blank"}
	}
	if grid == "" {
		return RunValidationError{Reason: "grid must not be blank"}
	}
	if modelRun.IsZero() {
		return RunValidationError{Reason: "model run must not be zero"}
	}
	return nil
}
