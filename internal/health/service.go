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
