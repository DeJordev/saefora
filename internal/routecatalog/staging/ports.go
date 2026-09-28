package staging

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
)

// Registry is the part of forecast-core's target registry that staging uses.
// targets.TargetRegistry satisfies it.
type Registry interface {
	Register(ctx context.Context, sourceCapability, sourceReference string, point forecast.Point) (forecast.TargetReference, error)
	// Deactivate returns forecast.ErrTargetReferenceNotFound for a reference
	// that was never registered.
	Deactivate(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error)
}

// Store serializes staging work per revision. WithRevision holds an exclusive
// per-revision lock for the whole of fn, including its registry calls, and
// returns ErrNotFound for a missing revision. The scans read without locks;
// callers recheck each found revision under its lock.
type Store interface {
	WithRevision(ctx context.Context, routeID uuid.UUID, revisionNumber int, fn func(context.Context, Session) error) error
	// ListExpiredStagings returns at most limit open stagings of unpublished
	// revisions whose permission expired at or before at, earliest first.
	ListExpiredStagings(ctx context.Context, at time.Time, limit int) ([]RevisionKey, error)
	// ListPendingRetirements returns at most limit closed stagings whose
	// retirement is pending, least recently attempted first.
	ListPendingRetirements(ctx context.Context, limit int) ([]RevisionKey, error)
}

// Session reads and writes one locked revision's staging. Each write is
// durable as soon as it returns nil, independently of later failures.
type Session interface {
	// Load reads a coherent view of the revision and its staging.
	Load(ctx context.Context) (Revision, error)
	// CreateIntent saves every expected reference, unconfirmed, as staging.
	CreateIntent(ctx context.Context, revisionID int64, refs []Reference, at time.Time) error
	// SaveResult confirms one reference's target revision id.
	SaveResult(ctx context.Context, revisionID int64, ordinal int, id forecast.TargetRevisionID, at time.Time) error
	// MarkReady records that every reference is confirmed.
	MarkReady(ctx context.Context, revisionID int64, at time.Time) error
	// Close records the one terminal closure and makes retirement pending,
	// creating the staging when none exists.
	Close(ctx context.Context, revisionID int64, closure Closure) error
	// SaveRetirement records one reference's retirement outcome.
	SaveRetirement(ctx context.Context, revisionID int64, ordinal int, outcome RetirementOutcome, at time.Time) error
	// RecordRetirementAttempt counts one retirement attempt and, when
	// complete, marks the closed staging retired.
	RecordRetirementAttempt(ctx context.Context, revisionID int64, at time.Time, complete bool) error
}
