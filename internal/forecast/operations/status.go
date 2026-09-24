// Package operations owns durable, privacy-safe evidence for monitored syncs.
package operations

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// SyncJobID identifies one durable monitored-sync invocation summary.
type SyncJobID int64

// SyncOutcome is a closed terminal result for a coordinated sync.
type SyncOutcome string

const (
	SyncOutcomeComplete  SyncOutcome = "complete"
	SyncOutcomePartial   SyncOutcome = "partial"
	SyncOutcomeFailed    SyncOutcome = "failed"
	SyncOutcomeCanceled  SyncOutcome = "canceled"
	SyncOutcomeNoTargets SyncOutcome = "no_targets"
)

// FailureCategory is a safe, closed classification that never contains
// provider, transport, credential or coordinate detail.
type FailureCategory string

const (
	FailureProvider    FailureCategory = "provider"
	FailurePersistence FailureCategory = "persistence"
	FailureRunIdentity FailureCategory = "run_identity"
	FailureCanceled    FailureCategory = "canceled"
	FailureUnknown     FailureCategory = "unknown"
)

// ErrPersistence marks a failure of a forecast store or its database
// connection. Callers wrap it alongside the underlying cause so the pass can
// record FailurePersistence without inspecting adapter-specific errors.
var ErrPersistence = errors.New("forecast persistence failed")

// SyncJobSummary is the permanent, privacy-safe outcome of one monitored
// sync. Its closed shape intentionally cannot carry arbitrary detail.
type SyncJobSummary struct {
	RunID           *forecast.RunID
	StartedAt       time.Time
	FinishedAt      time.Time
	Outcome         SyncOutcome
	FailureCategory *FailureCategory
	Targets         int
	Succeeded       int
	Failed          int
	Values          int
	Absences        int
	Rejected        int
	Corrections     int
	Gaps            int
	// Retries counts the provider attempts the job retried, including those
	// of a failed or canceled job whose other counts stay zero.
	Retries int
}

// OperationalStore owns the permanent, safe operational records used by a
// monitored sync and later status reporting.
type OperationalStore interface {
	StartJob(ctx context.Context, startedAt time.Time) (SyncJobID, error)
	AttachJobRun(ctx context.Context, job SyncJobID, run forecast.RunID) error
	FinishJob(ctx context.Context, job SyncJobID, summary SyncJobSummary) error
	ObserveRunAndRecordGap(ctx context.Context, model, grid string, modelRun time.Time) (forecast.RunID, bool, error)
	RecordAttemptFailure(ctx context.Context, pass forecast.PassID, revision forecast.TargetRevisionID, category FailureCategory) error
}

// ValidateSyncJobSummary rejects a terminal state that cannot be represented
// safely and unambiguously in the operational archive.
func ValidateSyncJobSummary(summary SyncJobSummary) error {
	if err := validateSyncJobTimes(summary); err != nil {
		return err
	}
	if slices.ContainsFunc(summary.counts(), func(count int) bool { return count < 0 }) {
		return fmt.Errorf("invalid sync job summary: counts must not be negative")
	}
	if summary.Succeeded+summary.Failed > summary.Targets {
		return fmt.Errorf("invalid sync job summary: terminal attempts must not exceed targets")
	}
	if summary.FailureCategory != nil && !summary.FailureCategory.Valid() {
		return fmt.Errorf("invalid sync job summary: failure category is not recognized")
	}
	return validateSyncJobOutcome(summary)
}

// counts lists every count a summary carries, in declaration order.
func (summary SyncJobSummary) counts() []int {
	return []int{
		summary.Targets,
		summary.Succeeded,
		summary.Failed,
		summary.Values,
		summary.Absences,
		summary.Rejected,
		summary.Corrections,
		summary.Gaps,
		summary.Retries,
	}
}

func validateSyncJobTimes(summary SyncJobSummary) error {
	if summary.StartedAt.IsZero() {
		return fmt.Errorf("invalid sync job summary: started at must not be zero")
	}
	if summary.FinishedAt.IsZero() {
		return fmt.Errorf("invalid sync job summary: finished at must not be zero")
	}
	if summary.FinishedAt.Before(summary.StartedAt) {
		return fmt.Errorf("invalid sync job summary: finished at must not precede started at")
	}
	return nil
}

// validateSyncJobOutcome checks the run, failure category and counts each
// outcome requires.
func validateSyncJobOutcome(summary SyncJobSummary) error {
	switch summary.Outcome {
	case SyncOutcomeComplete:
		return validateCompleteSummary(summary)
	case SyncOutcomePartial:
		return requireRunWithoutFailure(summary, "partial")
	case SyncOutcomeFailed:
		if summary.FailureCategory == nil {
			return fmt.Errorf("invalid sync job summary: failed outcome requires a failure category")
		}
		return nil
	case SyncOutcomeCanceled:
		if summary.FailureCategory == nil || *summary.FailureCategory != FailureCanceled {
			return fmt.Errorf("invalid sync job summary: canceled outcome requires canceled failure category")
		}
		return nil
	case SyncOutcomeNoTargets:
		return validateNoTargetsSummary(summary)
	default:
		return fmt.Errorf("invalid sync job summary: outcome is not recognized")
	}
}

func validateCompleteSummary(summary SyncJobSummary) error {
	if err := requireRunWithoutFailure(summary, "complete"); err != nil {
		return err
	}
	if summary.Failed != 0 {
		return fmt.Errorf("invalid sync job summary: complete outcome must not have failed targets")
	}
	return nil
}

// requireRunWithoutFailure checks an outcome that reconciled a run: it names
// that run and carries no job-level failure.
func requireRunWithoutFailure(summary SyncJobSummary, outcome string) error {
	if summary.RunID == nil {
		return fmt.Errorf("invalid sync job summary: %s outcome requires a run", outcome)
	}
	if summary.FailureCategory != nil {
		return fmt.Errorf("invalid sync job summary: %s outcome must not have a failure category", outcome)
	}
	return nil
}

func validateNoTargetsSummary(summary SyncJobSummary) error {
	if summary.RunID != nil {
		return fmt.Errorf("invalid sync job summary: no targets outcome must not have a run")
	}
	if summary.FailureCategory != nil {
		return fmt.Errorf("invalid sync job summary: no targets outcome must not have a failure category")
	}
	if slices.ContainsFunc(summary.counts(), func(count int) bool { return count != 0 }) {
		return fmt.Errorf("invalid sync job summary: no targets outcome must have zero counts")
	}
	return nil
}

// Valid reports whether category is one of the safe persisted values.
func (category FailureCategory) Valid() bool {
	switch category {
	case FailureProvider, FailurePersistence, FailureRunIdentity, FailureCanceled, FailureUnknown:
		return true
	default:
		return false
	}
}
