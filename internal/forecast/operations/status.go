// Package operations owns durable, privacy-safe evidence for monitored syncs.
package operations

import (
	"context"
	"errors"
	"fmt"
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
	if summary.StartedAt.IsZero() {
		return fmt.Errorf("invalid sync job summary: started at must not be zero")
	}
	if summary.FinishedAt.IsZero() {
		return fmt.Errorf("invalid sync job summary: finished at must not be zero")
	}
	if summary.FinishedAt.Before(summary.StartedAt) {
		return fmt.Errorf("invalid sync job summary: finished at must not precede started at")
	}
	for _, count := range []int{
		summary.Targets,
		summary.Succeeded,
		summary.Failed,
		summary.Values,
		summary.Absences,
		summary.Rejected,
		summary.Corrections,
		summary.Gaps,
		summary.Retries,
	} {
		if count < 0 {
			return fmt.Errorf("invalid sync job summary: counts must not be negative")
		}
	}
	if summary.Succeeded+summary.Failed > summary.Targets {
		return fmt.Errorf("invalid sync job summary: terminal attempts must not exceed targets")
	}
	if summary.FailureCategory != nil && !summary.FailureCategory.Valid() {
		return fmt.Errorf("invalid sync job summary: failure category is not recognized")
	}

	switch summary.Outcome {
	case SyncOutcomeComplete:
		if summary.RunID == nil {
			return fmt.Errorf("invalid sync job summary: complete outcome requires a run")
		}
		if summary.FailureCategory != nil {
			return fmt.Errorf("invalid sync job summary: complete outcome must not have a failure category")
		}
		if summary.Failed != 0 {
			return fmt.Errorf("invalid sync job summary: complete outcome must not have failed targets")
		}
	case SyncOutcomePartial:
		if summary.RunID == nil {
			return fmt.Errorf("invalid sync job summary: partial outcome requires a run")
		}
		if summary.FailureCategory != nil {
			return fmt.Errorf("invalid sync job summary: partial outcome must not have a failure category")
		}
	case SyncOutcomeFailed:
		if summary.FailureCategory == nil {
			return fmt.Errorf("invalid sync job summary: failed outcome requires a failure category")
		}
	case SyncOutcomeCanceled:
		if summary.FailureCategory == nil || *summary.FailureCategory != FailureCanceled {
			return fmt.Errorf("invalid sync job summary: canceled outcome requires canceled failure category")
		}
	case SyncOutcomeNoTargets:
		if summary.RunID != nil {
			return fmt.Errorf("invalid sync job summary: no targets outcome must not have a run")
		}
		if summary.FailureCategory != nil {
			return fmt.Errorf("invalid sync job summary: no targets outcome must not have a failure category")
		}
		if summary.Targets != 0 || summary.Succeeded != 0 || summary.Failed != 0 || summary.Values != 0 || summary.Absences != 0 || summary.Rejected != 0 || summary.Corrections != 0 || summary.Gaps != 0 || summary.Retries != 0 {
			return fmt.Errorf("invalid sync job summary: no targets outcome must have zero counts")
		}
	default:
		return fmt.Errorf("invalid sync job summary: outcome is not recognized")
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
