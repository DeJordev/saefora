// Package prune removes expired raw responses and obsolete point-cache generations.
package prune

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	retention     = 90 * 24 * time.Hour
	finishTimeout = 2 * time.Second
)

// JobID identifies one durable prune invocation.
type JobID int64

// Outcome is the closed terminal result of one prune invocation.
type Outcome string

// Supported prune outcomes.
const (
	OutcomeComplete Outcome = "complete"
	OutcomeFailed   Outcome = "failed"
	OutcomeCanceled Outcome = "canceled"
)

// FailureCategory is a safe, closed classification of a failed prune.
type FailureCategory string

// Supported prune failure categories.
const (
	FailurePersistence FailureCategory = "persistence"
	FailureCanceled    FailureCategory = "canceled"
	FailureUnknown     FailureCategory = "unknown"
)

// Summary is the durable, privacy-safe result of one prune invocation.
type Summary struct {
	StartedAt        time.Time
	FinishedAt       time.Time
	Outcome          Outcome
	FailureCategory  FailureCategory
	RawResponses     int64
	PointGenerations int64
}

// Store owns the durable invocation record and atomic retention deletion.
type Store interface {
	// Start creates one unfinished invocation record.
	Start(context.Context, time.Time) (JobID, error)
	// DeleteExpired atomically removes expired monitored raw and obsolete point data.
	DeleteExpired(context.Context, time.Time) (int64, int64, error)
	// Finish records the invocation's terminal summary.
	Finish(context.Context, JobID, Summary) error
}

// Pruner runs one retention cleanup at an injected instant.
type Pruner struct {
	Store Store
	Clock func() time.Time
}

// ValidateSummary rejects terminal summaries that cannot be stored safely.
func ValidateSummary(summary Summary) error {
	if summary.StartedAt.IsZero() || summary.FinishedAt.IsZero() || summary.FinishedAt.Before(summary.StartedAt) {
		return fmt.Errorf("invalid forecast prune summary: finish must not precede start")
	}
	if summary.RawResponses < 0 || summary.PointGenerations < 0 {
		return fmt.Errorf("invalid forecast prune summary: counts must not be negative")
	}
	if err := validateOutcomeCategory(summary); err != nil {
		return err
	}
	if summary.Outcome != OutcomeComplete && (summary.RawResponses != 0 || summary.PointGenerations != 0) {
		return fmt.Errorf("invalid forecast prune summary: unsuccessful outcome must have zero counts")
	}
	return nil
}

// validateOutcomeCategory checks the failure category each outcome allows.
func validateOutcomeCategory(summary Summary) error {
	switch summary.Outcome {
	case OutcomeComplete:
		if summary.FailureCategory != "" {
			return fmt.Errorf("invalid forecast prune summary: complete outcome must not have a failure category")
		}
	case OutcomeFailed:
		if summary.FailureCategory != FailurePersistence && summary.FailureCategory != FailureUnknown {
			return fmt.Errorf("invalid forecast prune summary: failed outcome requires a safe failure category")
		}
	case OutcomeCanceled:
		if summary.FailureCategory != FailureCanceled {
			return fmt.Errorf("invalid forecast prune summary: canceled outcome requires canceled category")
		}
	default:
		return fmt.Errorf("invalid forecast prune summary: unknown outcome")
	}
	return nil
}

// Run records one prune invocation and removes expired data.
func (p *Pruner) Run(ctx context.Context) (Summary, error) {
	if ctx == nil || p.Store == nil || p.Clock == nil {
		return Summary{}, fmt.Errorf("prune forecast data: context, store and clock are required")
	}
	started := p.Clock().UTC().Truncate(time.Microsecond)
	job, err := p.Store.Start(ctx, started)
	if err != nil {
		finished := p.Clock().UTC().Truncate(time.Microsecond)
		summary := terminalSummary(ctx, started, finished, 0, 0, err)
		return summary, fmt.Errorf("prune forecast data: start job: %w", err)
	}
	raw, point, deleteErr := p.Store.DeleteExpired(ctx, started.Add(-retention))
	finished := p.Clock().UTC().Truncate(time.Microsecond)
	summary := terminalSummary(ctx, started, finished, raw, point, deleteErr)
	// The deletes have committed or rolled back by now, so the record must be
	// written even if the caller was canceled in the meantime.
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
	defer cancel()
	var runErr error
	if deleteErr != nil {
		runErr = fmt.Errorf("delete expired data: %w", deleteErr)
	}
	if err := p.Store.Finish(finishCtx, job, summary); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("finish job: %w", err))
		summary.Outcome = OutcomeFailed
		summary.FailureCategory = FailurePersistence
		summary.RawResponses, summary.PointGenerations = 0, 0
	}
	if runErr != nil {
		return summary, fmt.Errorf("prune forecast data: %w", runErr)
	}
	return summary, nil
}

// terminalSummary classifies one invocation. Counts are kept only on success,
// because a failed or canceled delete transaction rolled back.
func terminalSummary(ctx context.Context, started, finished time.Time, raw, point int64, deleteErr error) Summary {
	if finished.Before(started) {
		finished = started
	}
	summary := Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeComplete}
	switch {
	case deleteErr == nil:
		summary.RawResponses, summary.PointGenerations = raw, point
	case errors.Is(deleteErr, context.Canceled) || errors.Is(deleteErr, context.DeadlineExceeded) || ctx.Err() != nil:
		summary.Outcome, summary.FailureCategory = OutcomeCanceled, FailureCanceled
	default:
		summary.Outcome, summary.FailureCategory = OutcomeFailed, FailurePersistence
	}
	return summary
}
