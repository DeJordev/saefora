package targets

import (
	"context"

	"github.com/DeJordev/saefora/internal/forecast"
)

// TargetRegistry is forecast-core's generic registry of monitored forecast
// targets.
type TargetRegistry interface {
	// Register idempotently associates sourceCapability/sourceReference with
	// point. Repeating the same source/coordinate pair returns the same
	// association without creating history. Registering an already-active
	// reference at a different point closes its prior association and
	// opens/reuses the revision at the new coordinate (a coordinate move);
	// the prior association's history is preserved, never rewritten.
	Register(ctx context.Context, sourceCapability, sourceReference string, point forecast.Point) (forecast.TargetReference, error)

	// Deactivate closes sourceCapability/sourceReference's current
	// association, if any. Idempotent: an already-inactive reference returns
	// its current (closed) state unchanged. Returns
	// ErrTargetReferenceNotFound if the reference was never registered.
	Deactivate(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error)

	// Reactivate opens a new association for sourceCapability/sourceReference
	// at its last registered coordinate's revision. Idempotent: an
	// already-active reference returns its current state unchanged. Returns
	// ErrTargetReferenceNotFound if the reference was never registered.
	Reactivate(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error)

	// List returns every known reference. includeInactive=false restricts
	// the result to currently active associations.
	List(ctx context.Context, includeInactive bool) ([]forecast.TargetReference, error)
}
