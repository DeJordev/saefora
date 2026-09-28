package publication

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Store serializes promotion. WithPromotion takes the revision's staging lock
// and the route's lock, runs fn inside one short transaction and commits only
// when fn returns nil. It returns ErrNotFound for a missing revision. Reads
// inside fn observe the state as of the locks, and nothing fn writes is
// visible to others unless the transaction commits.
type Store interface {
	WithPromotion(ctx context.Context, routeID uuid.UUID, revisionNumber int, fn func(context.Context, Session) error) error
}

// Session reads and writes one locked revision and route inside the
// promotion transaction.
type Session interface {
	// Load reads the revision, its staging and any publication decision.
	Load(ctx context.Context) (Candidate, error)
	// Publish sets the route's public revision only while the route has none
	// and records the successful publication decision. It returns ErrConflict
	// when the route already has a public revision.
	Publish(ctx context.Context, revisionID int64, actor string, at time.Time) (Decision, error)
}
