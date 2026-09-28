package publication

import (
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// PromoteInput identifies the approved revision to publish first and the
// nonblank actor who decides it.
type PromoteInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Actor          string
}

// Result reports a route's committed first publication. Targets are the
// revision's confirmed forecast targets in editorial order; Decision is the
// original publication decision, even when a later request confirmed it.
type Result struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Targets        []staging.Target
	Decision       Decision
}

// Decision is one immutable successful publication decision.
type Decision struct {
	ID        int64
	Actor     string
	DecidedAt time.Time
}

// Candidate is the locked view of one revision that promotion needs.
// Revision.Published reports whether this revision is the route's public
// one; RoutePublished reports whether the route has any public revision.
// Decision is this revision's publication decision, if one was recorded.
type Candidate struct {
	staging.Revision
	RoutePublished bool
	Decision       *Decision
}
