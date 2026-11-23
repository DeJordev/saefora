// Package syncedroute admits route revisions derived from an admitted open
// source and publishes them without editorial approval.
//
// Admission is fail-closed: the revision, its source identity and provenance
// and an automatic validation decision commit together only when the record
// is complete, its track lies clearly inside Galicia and no other route has
// the same path. Anything else is an omission that stores nothing. The
// decision's actor is the source itself, such as sync:osm, so an admitted
// revision is validated and never carries an editorial approval.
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
	// ErrIdentityExists indicates a source identity that already has a route.
	ErrIdentityExists = errors.New("route source identity already exists")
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
type OmissionError struct {
	Reason Reason
	Field  string
}

func (err *OmissionError) Error() string {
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
	Geography  geography.Result
	Duplicates []duplicates.Candidate
}

// NewRevision is the first revision of a new synced route with the automatic
// validation decision to record with it.
type NewRevision struct {
	RouteID   uuid.UUID
	Number    int
	Record    Record
	Actor     string
	DecidedAt time.Time
}

// Store commits admissions. AdmitRevision inserts the route, its identity,
// revision, points and provenance, assesses the track in the same
// transaction and calls accept, then commits everything as a validated
// revision only when accept returns nil. It returns accept's error unchanged
// and ErrIdentityExists when the identity already has a route.
type Store interface {
	AdmitRevision(ctx context.Context, rev NewRevision, accept func(Assessment) error) error
}

// Stager prepares a revision's forecast targets. staging.UseCase satisfies it.
type Stager interface {
	Stage(ctx context.Context, in staging.StageInput) (staging.Result, error)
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

// Admit stores record as the first, validated revision of a new route. An
// unsuitable record is an *OmissionError and stores nothing.
func (uc *UseCase) Admit(ctx context.Context, record Record) (Admission, error) {
	if omission := record.omission(); omission != nil {
		return Admission{}, omission
	}
	rev := NewRevision{
		RouteID: uuid.New(), Number: 1, Record: record,
		Actor: record.Identity.Provider.actor(), DecidedAt: uc.now(),
	}
	if err := uc.store.AdmitRevision(ctx, rev, accept); err != nil {
		return Admission{}, categorized(err)
	}
	return Admission{Provider: record.Identity.Provider, RouteID: rev.RouteID, RevisionNumber: rev.Number}, nil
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
		return &OmissionError{Reason: ReasonDuplicate}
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
