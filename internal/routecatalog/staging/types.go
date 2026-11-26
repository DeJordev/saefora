package staging

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
)

// SourceCapability is the provenance under which route-catalog registers its
// forecast target references.
const SourceCapability = "route-catalog"

// Status is the lifecycle of one revision's target staging.
type Status string

const (
	// StatusStaging is a durable intent whose references are not all confirmed.
	StatusStaging Status = "staging"
	// StatusReady means every reference is confirmed; the revision stays private.
	StatusReady Status = "ready"
	// StatusClosed means the revision can no longer be published.
	StatusClosed Status = "closed"
)

// ClosureKind records why a staging closed for publication.
type ClosureKind string

const (
	// ClosureCancelled is an editorial cancellation or closure by a synced source.
	ClosureCancelled ClosureKind = "cancelled"
	// ClosurePermissionExpired is a publication permission that expired.
	ClosurePermissionExpired ClosureKind = "permission_expired"
)

// RetirementStatus tracks deactivation of the references of a closed staging
// or of a ready staging released from publication.
type RetirementStatus string

const (
	// RetirementPending means at least one reference has no saved outcome.
	RetirementPending RetirementStatus = "pending"
	// RetirementRetired means every reference was deactivated or never registered.
	RetirementRetired RetirementStatus = "retired"
)

// RetirementOutcome is one reference's saved retirement result.
type RetirementOutcome string

const (
	// RetiredDeactivated means forecast-core closed the reference's association.
	RetiredDeactivated RetirementOutcome = "deactivated"
	// RetiredNeverRegistered means forecast-core never knew the reference.
	RetiredNeverRegistered RetirementOutcome = "never_registered"
)

// StageInput identifies the publishable revision to stage. Origin is the path
// the caller publishes; a revision of another origin is ErrWrongState.
type StageInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Origin         routecatalog.Origin
}

// CancelInput identifies the revision to close, with a nonblank actor and
// actionable reason.
type CancelInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Actor          string
	Reason         string
	// VerifySynced optionally rechecks caller evidence under CloseSynced's
	// revision lock, before any writes or retirement. It must only read and
	// must not acquire the revision lock. Cancel does not use it.
	VerifySynced func(context.Context) error
}

// ClosureResult reports a closed staging. Retired is true once every
// reference has a saved retirement outcome.
type ClosureResult struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Closure        Closure
	Retired        bool
}

// Result reports a revision's staging. Targets are in editorial order and
// carry no coordinates or private editorial data.
type Result struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Status         Status
	Targets        []Target
}

// Target is one confirmed forecast target of a staged revision.
type Target struct {
	Ordinal         int
	SourceReference string
	TargetRevision  forecast.TargetRevisionID
}

// Revision is the serialized view of one route revision that staging needs.
// Track and Points are its frozen content.
type Revision struct {
	ID                  int64
	RouteID             uuid.UUID
	Number              int
	Origin              routecatalog.Origin
	State               routecatalog.EditorialState
	Published           bool
	Consumed            bool
	PermissionExpiresAt *time.Time
	Track               []routecatalog.Coordinate
	Points              []StoredPoint
	Staging             *Staging
}

// closed reports whether the revision's staging is closed for publication,
// either by a closure or by its release after the revision stopped being
// public.
func (r Revision) closed() bool {
	return r.Staging != nil && (r.Staging.Status == StatusClosed || r.released())
}

// released reports whether the revision was public and a publication switch
// released it: its staging stays ready and its references retire.
func (r Revision) released() bool {
	return r.Staging != nil && r.Staging.Status == StatusReady && r.Staging.Retirement != ""
}

// StoredPoint is one stored evaluation point: its editorial ordinal and the
// zero-based track vertex it selects.
type StoredPoint struct {
	Ordinal  int
	GPXIndex int
}

// Staging is the durable staging state of one revision. Retirement and its
// attempt count are set only once the staging is closed, or once its ready
// revision stops being public.
type Staging struct {
	Status             Status
	References         []Reference
	Closure            *Closure
	Retirement         RetirementStatus
	RetirementAttempts int
}

// Reference is one intended forecast target reference. TargetRevision is zero
// until its registration result is durably confirmed.
type Reference struct {
	Ordinal         int
	SourceReference string
	Point           forecast.Point
	TargetRevision  forecast.TargetRevisionID
	Retired         RetirementOutcome
}

// Closure records why and when a staging closed for publication. ClosedAt is
// the effective instant: the cancellation time or the permission expiry.
// RecordedAt is when the closure was saved. Actor and Reason are set only for
// a cancellation.
type Closure struct {
	Kind       ClosureKind
	ClosedAt   time.Time
	RecordedAt time.Time
	Actor      string
	Reason     string
}
