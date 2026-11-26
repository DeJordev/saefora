// Package syncedroute admits route revisions derived from an admitted open
// source and publishes them without editorial approval.
//
// Admission is fail-closed: the revision, its source identity and provenance
// and an automatic validation decision commit together only when the record
// is complete, its track lies clearly inside Galicia and no other route has
// the same path. Anything else is an omission that stores nothing. The
// decision's actor is the source itself, such as sync:osm, so an admitted
// revision is validated and never carries an editorial approval.
//
// A source identity keeps one route forever. Admitting it again is idempotent:
// content equal to the public or the pending revision stores nothing, and any
// other content is the route's next revision, private until it is published.
// After withdrawal, only revisions admitted past the withdrawal or lift
// limit qualify as pending content.
package syncedroute

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

var (
	// ErrIdentityExists indicates a source identity that another admission
	// stored meanwhile. Nothing was stored; admitting again resumes it.
	ErrIdentityExists = errors.New("route source identity already exists")
	// ErrWithdrawn indicates a manual withdrawal whose republication block
	// is still active.
	ErrWithdrawn = errors.New("synced route is withdrawn")
	// ErrInvalidAdmission indicates an admission of no admitted provider.
	ErrInvalidAdmission = errors.New("invalid synced route admission")
	// ErrStorageFailure indicates that the revision could not be assessed or
	// committed. The commit outcome may be unknown.
	ErrStorageFailure = errors.New("synced route storage failure")
)

// Reason is why a record was omitted.
type Reason string

const (
	// ReasonInvalidRecord is a record with missing or malformed data.
	ReasonInvalidRecord Reason = "invalid_record"
	// ReasonDuration is a duration outside 1 to 720 minutes.
	ReasonDuration Reason = "duration_out_of_range"
	// ReasonPoints is a selection that is not three to five ordered track
	// vertices from its start to its end.
	ReasonPoints Reason = "invalid_points"
	// ReasonOutsideGalicia is a track clearly outside Galicia.
	ReasonOutsideGalicia Reason = "outside_galicia"
	// ReasonBoundaryUncertain is a track not clearly inside Galicia.
	ReasonBoundaryUncertain Reason = "boundary_uncertain"
	// ReasonDuplicate is a track that another route already has.
	ReasonDuplicate Reason = "duplicate"
)

// OmissionError reports a record that was not stored because it is not
// suitable. Field names the first unsuitable datum of an invalid record.
// Conflict identifies the preferred duplicate match when Reason is duplicate.
type OmissionError struct {
	Reason   Reason
	Field    string
	Conflict *duplicates.Candidate
}

func (err *OmissionError) Error() string {
	if err.Conflict != nil {
		return fmt.Sprintf("synced route omitted: %s: %s match with route %s", err.Reason, err.Conflict.MatchKind, err.Conflict.RouteID)
	}
	if err.Field == "" {
		return fmt.Sprintf("synced route omitted: %s", err.Reason)
	}
	return fmt.Sprintf("synced route omitted: %s: %s", err.Reason, err.Field)
}

// failure exposes a safe category while retaining its cause for trusted callers.
type failure struct{ category, cause error }

func (err failure) Error() string { return err.category.Error() }

func (err failure) Unwrap() error { return err.cause }

func (err failure) Is(target error) bool { return target == err.category }

// Assessment is what the store found about a record's track.
type Assessment struct {
	Geography geography.Result
	// Duplicates lists matches in conflict priority order, with current public matches first.
	Duplicates []duplicates.Candidate
}

// StoredRevision is a stored synced revision. The zero value is none.
type StoredRevision struct {
	Number        int
	ContentSHA256 string
}

// KnownRoute is the route that holds a source identity. Public is its current
// public revision and Latest its last stored one.
type KnownRoute struct {
	RouteID        uuid.UUID
	Public, Latest StoredRevision
	Withdrawn      bool
	SyncBlocked    bool
	// RestoreAfter is the newest revision that cannot restore a withdrawn route.
	RestoreAfter int
	// SourceWithdrawnThrough identifies the source withdrawal observed at admission.
	SourceWithdrawnThrough int
}

// holding returns the number of the public or pending revision with content
// digest. A replaced revision, or a pending one that a later revision
// superseded, does not count: its content needs a new revision.
func (k KnownRoute) holding(digest string) (int, bool) {
	if k.Withdrawn {
		return k.Latest.Number, k.Latest.Number > max(k.Public.Number, k.RestoreAfter) && k.Latest.ContentSHA256 == digest
	}
	for _, rev := range []StoredRevision{k.Public, k.Latest} {
		if rev.ContentSHA256 == digest {
			return rev.Number, true
		}
	}
	return 0, false
}

// NewRevision is the next revision of a synced route with the automatic
// validation decision to record with it. Number 1 is a new route's.
type NewRevision struct {
	RouteID   uuid.UUID
	Number    int
	Record    Record
	Actor     string
	DecidedAt time.Time
	// SourceWithdrawnThrough is the withdrawal limit from FindRoute, or zero
	// when the route was not withdrawn by its source.
	SourceWithdrawnThrough int
}

// Store commits admissions and closes superseded private revisions.
type Store interface {
	// FindRoute returns the route that holds id, or nil. It takes no locks.
	FindRoute(ctx context.Context, id Identity) (*KnownRoute, error)
	// AdmitRevision inserts the revision, its points and provenance, and for
	// revision 1 its route and identity first. It assesses the track in the
	// same transaction and calls accept, then commits everything as a validated
	// revision only when accept returns nil, closing the preceding revision
	// if it is still private and publishable. It returns accept's error
	// unchanged, ErrIdentityExists when revision 1's identity already has a
	// route, and an error when the route already has that revision number.
	// Admissions across all sources serialize before assessment so each sees
	// the previous admission's committed changes. Cancelling the wait writes nothing.
	AdmitRevision(ctx context.Context, rev NewRevision, accept func(Assessment) error) error
}

// Stager prepares forecast targets and reconciles their retirement.
type Stager interface {
	Stage(ctx context.Context, in staging.StageInput) (staging.Result, error)
	ReconcileOneAt(ctx context.Context, key staging.RevisionKey, now time.Time) staging.ReconcileOutcome
}

// Publisher observes and switches public revisions. publication.UseCase
// satisfies it.
type Publisher interface {
	Observe(ctx context.Context, routeID uuid.UUID) (publication.RouteState, error)
	Promote(ctx context.Context, in publication.PromoteInput) (publication.Result, error)
}

// UseCase admits and publishes synced route revisions.
type UseCase struct {
	store     Store
	stager    Stager
	publisher Publisher
	now       func() time.Time
}

// NewUseCase constructs a UseCase. now supplies the decision instant.
func NewUseCase(store Store, stager Stager, publisher Publisher, now func() time.Time) *UseCase {
	return &UseCase{store: store, stager: stager, publisher: publisher, now: now}
}

// Admission identifies a stored, validated synced revision.
type Admission struct {
	Provider       Provider
	RouteID        uuid.UUID
	RevisionNumber int
}

// Admit stores record as a validated revision: the first of a new route, or
// the next of the route that already holds its identity. A record equal to
// that route's public or pending revision returns that revision and stores
// nothing, unless it predates a withdrawal or lift. An unsuitable record is an *OmissionError and stores nothing, so
// the route keeps its public revision. When retirement fails after admission,
// the committed admission accompanies the error. Readmission retries cleanup.
func (uc *UseCase) Admit(ctx context.Context, record Record) (Admission, error) {
	if omission := record.omission(); omission != nil {
		return Admission{}, omission
	}
	known, err := uc.store.FindRoute(ctx, record.Identity)
	if err != nil {
		return Admission{}, categorized(err)
	}
	adm := Admission{Provider: record.Identity.Provider, RouteID: uuid.New(), RevisionNumber: 1}
	var sourceWithdrawnThrough int
	if known != nil {
		if known.SyncBlocked {
			return Admission{}, ErrWithdrawn
		}
		sourceWithdrawnThrough = known.SourceWithdrawnThrough
		adm.RouteID, adm.RevisionNumber = known.RouteID, known.Latest.Number+1
		if number, held := known.holding(record.Source.ContentSHA256); held {
			adm.RevisionNumber = number
			return adm, uc.retirePredecessor(ctx, adm.RouteID, known.Latest.Number)
		}
	}
	rev := NewRevision{
		RouteID: adm.RouteID, Number: adm.RevisionNumber, Record: record,
		Actor: adm.Provider.actor(), DecidedAt: uc.now(), SourceWithdrawnThrough: sourceWithdrawnThrough,
	}
	if err := uc.store.AdmitRevision(ctx, rev, accept); err != nil {
		return Admission{}, categorized(err)
	}
	return adm, uc.retirePredecessor(ctx, adm.RouteID, adm.RevisionNumber)
}

// retirePredecessor resumes cleanup after the admission transaction closed
// the previous private revision. Reconciliation leaves a public or open
// predecessor alone.
func (uc *UseCase) retirePredecessor(ctx context.Context, routeID uuid.UUID, latest int) error {
	if latest < 2 {
		return nil
	}
	return uc.stager.ReconcileOneAt(ctx, staging.RevisionKey{RouteID: routeID, RevisionNumber: latest - 1}, uc.now()).Err
}

// Publish stages the admitted revision's forecast targets and makes it the
// route's public revision under its source's actor. A failure before the
// switch leaves the prior public state; repeating Publish resumes it, and
// confirms an already public revision. A pending retirement of the replaced
// revision accompanies the committed result as publication.ErrRetirementPending.
func (uc *UseCase) Publish(ctx context.Context, adm Admission) (publication.Result, error) {
	if !adm.Provider.admitted() {
		return publication.Result{}, ErrInvalidAdmission
	}
	observed, err := uc.publisher.Observe(ctx, adm.RouteID)
	if err != nil {
		return publication.Result{}, err
	}
	_, err = uc.stager.Stage(ctx, staging.StageInput{
		RouteID: adm.RouteID, RevisionNumber: adm.RevisionNumber, Origin: routecatalog.OriginSynced,
	})
	if err != nil && !errors.Is(err, staging.ErrPublished) {
		return publication.Result{}, err
	}
	return uc.publisher.Promote(ctx, publication.PromoteInput{
		RouteID: adm.RouteID, RevisionNumber: adm.RevisionNumber, Actor: adm.Provider.actor(),
		Origin: routecatalog.OriginSynced, Observed: observed,
	})
}

// accept admits only a track clearly inside Galicia that no other route has.
// A pending manual review is not available to this path.
func accept(found Assessment) error {
	switch {
	case found.Geography.Status == geography.Ineligible:
		return &OmissionError{Reason: ReasonOutsideGalicia}
	case found.Geography.Status != geography.Eligible:
		return &OmissionError{Reason: ReasonBoundaryUncertain}
	case len(found.Duplicates) > 0:
		return &OmissionError{Reason: ReasonDuplicate, Conflict: &found.Duplicates[0]}
	}
	return nil
}

func categorized(err error) error {
	var omission *OmissionError
	if errors.As(err, &omission) || errors.Is(err, ErrIdentityExists) {
		return err
	}
	return failure{category: ErrStorageFailure, cause: err}
}
