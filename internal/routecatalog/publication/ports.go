package publication

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// Store serializes promotion and withdrawal, which contend for the same route
// state. WithPromotion takes the revision's staging lock
// and the route's lock, runs fn inside one short transaction and commits only
// when fn returns nil. It returns ErrNotFound for a missing revision. Reads
// inside fn observe the state as of the locks, and nothing fn writes is
// visible to others unless the transaction commits.
type Store interface {
	WithPromotion(ctx context.Context, routeID uuid.UUID, revisionNumber int, fn func(context.Context, Session) error) error
	// ObserveRoute reads the route's committed publication state without
	// locks. It returns ErrNotFound for a missing route.
	ObserveRoute(ctx context.Context, routeID uuid.UUID) (RouteState, error)
}

// Session reads and writes one locked revision and route inside the
// promotion or withdrawal transaction.
type Session interface {
	// Load reads the revision, its staging, its publication decision and the
	// route's current public revision.
	Load(ctx context.Context) (Candidate, error)
	// Publish makes revisionID the route's public revision and clears any
	// withdrawal, only while the route's public revision is still replacing,
	// or none when replacing is zero. It records the successful publication
	// decision with the replaced revision and makes that revision's reference
	// retirement pending unless it already has a retirement status. It returns
	// ErrConflict when the route's public revision changed.
	Publish(ctx context.Context, revisionID, replacing int64, actor string, at time.Time) (Decision, error)
	// Withdraw hides the route, keeping its public pointer, only while
	// revisionID is still its visible public revision. It records the
	// immutable withdrawal decision with the administrative reason and makes
	// the revision's reference retirement pending. It returns ErrConflict when
	// the route is no longer visibly public at revisionID.
	Withdraw(ctx context.Context, revisionID int64, actor, reason string, at time.Time) (Decision, error)
}

// Retirer retires the forecast target references of a revision released
// from publication. staging.UseCase satisfies it.
type Retirer interface {
	RetireReleased(ctx context.Context, key staging.RevisionKey) (bool, error)
}
