// Package consultationbudget keeps one internal deadline across location
// consultation and projection, distinct from the caller's interruption.
package consultationbudget

import (
	"context"
	"errors"
	"time"
)

type budgetKey struct{}

var expired = errors.New("location consultation budget expired")

// WithTimeout starts an owned budget, or reuses the enclosing consultation's
// budget without restarting its timer. Only the owner cancels that timer.
func WithTimeout(ctx context.Context, duration time.Duration) (context.Context, context.CancelFunc) {
	if ctx.Value(budgetKey{}) != nil {
		return ctx, func() {}
	}
	bounded, cancel := context.WithTimeoutCause(ctx, duration, expired)
	return context.WithValue(bounded, budgetKey{}, true), cancel
}

// CallerErr reports a caller cancellation or deadline, excluding expiry of
// the internal consultation budget, whose response depends on its phase.
func CallerErr(ctx context.Context) error {
	if errors.Is(context.Cause(ctx), expired) {
		return nil
	}
	return ctx.Err()
}
