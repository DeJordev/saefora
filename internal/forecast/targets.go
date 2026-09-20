package forecast

import "context"

// TargetRegistry is forecast-core's generic registry of monitored forecast
// targets: registration and listing only. Deactivation, reactivation and
// coordinate moves are a later increment (FC-11).
type TargetRegistry interface {
	// Register idempotently associates sourceCapability/sourceReference with
	// point. Repeating the same source/coordinate pair returns the same
	// association without creating history. Registering an already-active
	// reference at a different point returns
	// ErrTargetRevisionChangeNotSupported.
	Register(ctx context.Context, sourceCapability, sourceReference string, point Point) (TargetReference, error)

	// List returns every known reference. includeInactive=false restricts
	// the result to currently active associations.
	List(ctx context.Context, includeInactive bool) ([]TargetReference, error)
}
