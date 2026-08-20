// Package health implements the API health-check behavior independently from
// database and HTTP runtime adapters.
package health

import "context"

// DependencyChecker checks whether dependencies required to serve requests are available.
// Implementations must abandon the check when ctx expires and return its error,
// because readiness enforces its time bound through ctx alone.
type DependencyChecker interface {
	Ready(ctx context.Context) error
}

// Service evaluates readiness through its injected dependency checker.
type Service struct {
	checker DependencyChecker
}

// NewService creates a Service that delegates readiness checks to checker.
func NewService(checker DependencyChecker) Service {
	return Service{checker: checker}
}

// Ready checks whether the service dependencies are ready.
func (s Service) Ready(ctx context.Context) error {
	return s.checker.Ready(ctx)
}
