// Package prune removes expired raw responses and obsolete point-cache generations.
package prune

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const retention = 90 * 24 * time.Hour

type JobID int64

type Outcome string

const (
	OutcomeComplete Outcome = "complete"
	OutcomeFailed   Outcome = "failed"
	OutcomeCanceled Outcome = "canceled"
)

type FailureCategory string

const (
	FailurePersistence FailureCategory = "persistence"
	FailureCanceled    FailureCategory = "canceled"
	FailureUnknown     FailureCategory = "unknown"
)

type Summary struct {
	StartedAt        time.Time
	FinishedAt       time.Time
	Outcome          Outcome
	FailureCategory  FailureCategory
	RawResponses     int64
	PointGenerations int64
}

type Store interface {
	Start(context.Context, time.Time) (JobID, error)
	DeleteExpired(context.Context, time.Time) (int64, int64, error)
	Finish(context.Context, JobID, Summary) error
}

type Pruner struct {
	Store Store
	Clock func() time.Time
}

type Result struct {
	RawResponses     int64
	PointGenerations int64
}

func (p *Pruner) Run(ctx context.Context) (Result, error) {
	if ctx == nil || p.Store == nil || p.Clock == nil {
		return Result{}, fmt.Errorf("prune forecast data: context, store and clock are required")
	}
	started := p.Clock().UTC().Truncate(time.Microsecond)
	job, err := p.Store.Start(ctx, started)
	if err != nil {
		return Result{}, fmt.Errorf("prune forecast data: start job: %w", err)
	}
	cutoff := started.Add(-retention)
	raw, point, runErr := p.Store.DeleteExpired(ctx, cutoff)
	finished := p.Clock().UTC().Truncate(time.Microsecond)
	summary := Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeComplete}
	if runErr != nil {
		summary.Outcome = OutcomeFailed
		summary.FailureCategory = FailurePersistence
		if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) || ctx.Err() != nil {
			summary.Outcome = OutcomeCanceled
			summary.FailureCategory = FailureCanceled
		}
	} else {
		summary.RawResponses = raw
		summary.PointGenerations = point
	}
	finishCtx := ctx
	var cancel context.CancelFunc
	if summary.Outcome == OutcomeCanceled {
		finishCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
	}
	if err := p.Store.Finish(finishCtx, job, summary); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("prune forecast data: finish job: %w", err))
	}
	if runErr != nil {
		return Result{}, fmt.Errorf("prune forecast data: delete expired data: %w", runErr)
	}
	return Result{RawResponses: raw, PointGenerations: point}, nil
}
