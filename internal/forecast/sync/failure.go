package sync

import (
	"context"
	"errors"

	"github.com/DeJordev/saefora/internal/forecast/operations"
)

// ClassifyFailure maps a pass or attempt error to the safe category the
// operational summary persists, so command boundaries report the same
// category. Cancellation wins over a store error it interrupted; any other
// unmarked failure originates at the provider boundary.
func ClassifyFailure(err error) operations.FailureCategory {
	if errors.Is(err, ErrNoRunIdentityConfirmed) || errors.Is(err, errRunIdentityMismatch) {
		return operations.FailureRunIdentity
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return operations.FailureCanceled
	}
	if errors.Is(err, operations.ErrPersistence) {
		return operations.FailurePersistence
	}
	return operations.FailureProvider
}
