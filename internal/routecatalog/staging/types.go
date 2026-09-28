package staging

import (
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
	// ClosureCancelled is an explicit editorial cancellation.
	ClosureCancelled ClosureKind = "cancelled"
	// ClosurePermissionExpired is a publication permission that expired.
	ClosurePermissionExpired ClosureKind = "permission_expired"
)

// StageInput identifies the approved revision to stage.
type StageInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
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
// Track and Points are its frozen approved content.
type Revision struct {
	ID                  int64
	RouteID             uuid.UUID
	Number              int
	State               routecatalog.EditorialState
	Published           bool
	Consumed            bool
	PermissionExpiresAt *time.Time
	Track               []routecatalog.Coordinate
	Points              []StoredPoint
	Staging             *Staging
}

// StoredPoint is one stored evaluation point: its editorial ordinal and the
// zero-based track vertex it selects.
type StoredPoint struct {
	Ordinal  int
	GPXIndex int
}

// Staging is the durable staging state of one revision.
type Staging struct {
	Status     Status
	References []Reference
	Closure    *Closure
}

// Reference is one intended forecast target reference. TargetRevision is zero
// until its registration result is durably confirmed.
type Reference struct {
	Ordinal         int
	SourceReference string
	Point           forecast.Point
	TargetRevision  forecast.TargetRevisionID
}

// Closure records why and when a staging closed for publication.
type Closure struct {
	Kind ClosureKind
}
