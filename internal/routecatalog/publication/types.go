package publication

import (
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// PromoteInput identifies the revision to publish and the nonblank actor who
// decides it. Origin is the path the caller publishes; a revision of another
// origin is ErrWrongState. For synced revisions, Actor must match the stored
// source identity. Observed is the route state the caller saw before
// staging the revision; a publication that finds another state under its
// locks is ErrConflict instead of silently replacing the winner of a
// competing decision. The zero Observed is a route that was never public.
type PromoteInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Actor          string
	Origin         routecatalog.Origin
	Observed       RouteState
}

// RouteState is a route's publication state. PublicRevision is the number of
// its public revision, zero when it has none; a withdrawn route keeps its last
// public revision here while it is hidden.
type RouteState struct {
	PublicRevision int
	Withdrawn      bool
}

// Result reports a route's committed publication. Targets are the revision's
// confirmed forecast targets in editorial order; Decision is the original
// publication decision, even when a later request confirmed it. Replaced is
// the formerly public revision that the publication replaced or, for a
// restoration, the withdrawn route's last public revision; it is nil for a
// first publication.
type Result struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Targets        []staging.Target
	Decision       Decision
	Replaced       *Replaced
}

// Replaced reports the formerly public revision of a publication. Retired is
// true once every one of its forecast target references has a saved
// retirement outcome; otherwise the retirement is pending and a repeated
// publication or reconciliation resumes it.
type Replaced struct {
	RevisionNumber int
	Retired        bool
}

// Decision is one immutable successful publication decision.
type Decision struct {
	ID        int64
	Actor     string
	DecidedAt time.Time
}

// WithdrawInput identifies the public revision to withdraw and the nonblank
// actor and reason of the decision. The reason is administrative audit data.
type WithdrawInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Actor          string
	Reason         string
}

// WithdrawalKind identifies the path that owns a withdrawal decision.
type WithdrawalKind int

const (
	// ManualWithdrawal records a republication block for a synced route.
	ManualWithdrawal WithdrawalKind = iota
	// SourceWithdrawal requires a fresh revision without an operator lift.
	SourceWithdrawal
)

// WithdrawResult reports a route's committed withdrawal. Decision is the
// original withdrawal decision, even when a later request confirmed it.
// Retired is true once every forecast target reference of the withdrawn
// revision has a saved retirement outcome; otherwise the retirement is
// pending and a repeated withdrawal resumes it.
type WithdrawResult struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Decision       Decision
	Retired        bool
}

// Expiry is the immutable automatic record that a public revision's
// publication permission expired. EffectiveAt is the stored permission expiry
// instant, from which the revision is ineligible; RecordedAt is when a
// reconciliation saved the record. It has no actor and is never a withdrawal.
type Expiry struct {
	ID          int64
	EffectiveAt time.Time
	RecordedAt  time.Time
}

// ExpiryOutcome reports one revision a reconciliation processed. RecordedNow
// is true when this pass saved the expiry. Retired is true once every
// forecast target reference of the revision has a saved retirement outcome.
// Err carries a safe category, such as ErrRetirementPending or
// ErrStorageFailure, and retains its cause.
type ExpiryOutcome struct {
	RouteID        uuid.UUID
	RevisionNumber int
	RecordedNow    bool
	Retired        bool
	Err            error
}

// Candidate is the locked view of one revision that promotion needs.
// Revision.Published reports whether this revision is the route's public
// pointer, even while the route is withdrawn. Current is the route's public
// revision, nil when it was never public. Decision is this revision's
// publication decision, if one was recorded, and Replaced the revision that
// decision replaced.
type Candidate struct {
	staging.Revision
	// SyncActor is the actor of the route's source identity, when present.
	SyncActor string
	// SyncBlocked reports whether a manual withdrawal of the route blocks this
	// revision: its block is active, or was lifted once the revision existed.
	SyncBlocked bool
	// SourceStale reports that the revision already existed when a source
	// withdrew the route and therefore cannot restore it.
	SourceStale bool
	Current     *PublicRevision
	Withdrawn   bool
	Decision    *Decision
	Replaced    *PublicRevision
	Withdrawal  *Decision
	// Expiry is the recorded automatic expiry of this revision, if any.
	Expiry *Expiry
}

// PublicRevision is a revision that is or was the route's public one, with
// the retirement status of its staging's references: empty while it is public
// and not withdrawn.
type PublicRevision struct {
	ID         int64
	Number     int
	Retirement staging.RetirementStatus
}

// state returns the route's publication state as the candidate sees it.
func (c Candidate) state() RouteState {
	state := RouteState{Withdrawn: c.Withdrawn}
	if c.Current != nil {
		state.PublicRevision = c.Current.Number
	}
	return state
}

// LiftSyncBlockInput identifies the withdrawal revision and the operator
// lifting its block. Reason is private audit data.
type LiftSyncBlockInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Actor          string
	Reason         string
}

// LiftSyncBlockResult reports the original lift. ThroughRevision is the
// greatest revision number that existed when the operator lifted the block.
type LiftSyncBlockResult struct {
	RouteID         uuid.UUID
	RevisionNumber  int
	Actor           string
	LiftedAt        time.Time
	ThroughRevision int
}
