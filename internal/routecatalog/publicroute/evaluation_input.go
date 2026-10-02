package publicroute

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
)

// RevisionID identifies one immutable route revision. It is a server-side
// identity for detecting publication changes and never leaves the server.
type RevisionID int64

// EvaluationReader reads what forecast evaluation needs from the stored
// public revision of a route.
type EvaluationReader interface {
	// ReadEvaluationInput returns routeID's current public revision, its
	// identity and its staged target references when it is eligible at
	// instant at, all read from one consistent snapshot, or ErrNotFound.
	ReadEvaluationInput(ctx context.Context, routeID uuid.UUID, at time.Time) (EvaluationRecord, error)
	// ReadPublicRevisionID returns the identity of routeID's current public
	// revision when it is eligible at instant at, or ErrNotFound. It is a
	// fresh committed read, never part of an earlier snapshot.
	ReadPublicRevisionID(ctx context.Context, routeID uuid.UUID, at time.Time) (RevisionID, error)
}

// PublicationState is a route's publication relative to an expected revision
// at the instant of one check. The zero value is no state.
type PublicationState int

const (
	// PublicationUnchanged means the route is eligible with the expected revision.
	PublicationUnchanged PublicationState = iota + 1
	// PublicationReplaced means the route is eligible with another revision,
	// even one whose public text is identical.
	PublicationReplaced
	// PublicationUnavailable means the route has no eligible public revision,
	// whatever the reason, which takes precedence over any revision change.
	PublicationUnavailable
)

// EvaluationRecord is the stored public revision with its identity and
// staged forecast target references, before integrity checks apply.
type EvaluationRecord struct {
	Record
	RevisionID RevisionID
	// Targets are the revision's staged references in ordinal order.
	Targets []RecordTarget
}

// RecordTarget is one staged forecast target reference of an evaluation
// point: the point's frozen coordinate and its confirmed target revision.
type RecordTarget struct {
	Ordinal    int
	Coordinate routecatalog.Coordinate
	// TargetRevisionID is nil until the registration result is confirmed.
	TargetRevisionID *forecast.TargetRevisionID
	Retired          bool
}

// EvaluationInput is one coherent eligible route revision for forecast
// evaluation. Every field belongs to the same revision.
type EvaluationInput struct {
	Route      Route
	RevisionID RevisionID
	// Targets holds the confirmed forecast target of each Route.Points
	// entry, in the same order. Several points may share a target.
	Targets []forecast.TargetRevisionID
}

// EvaluationUseCase reads coherent evaluation input for published routes.
type EvaluationUseCase struct {
	reader EvaluationReader
	now    func() time.Time
}

// NewEvaluationUseCase returns an EvaluationUseCase that judges eligibility
// at the instant now returns, sampled once per call.
func NewEvaluationUseCase(reader EvaluationReader, now func() time.Time) *EvaluationUseCase {
	return &EvaluationUseCase{reader: reader, now: now}
}

// GetEvaluationInput returns routeID's eligible public revision with every
// evaluation point's confirmed forecast target, or ErrNotFound when the route
// has no eligible public revision now. A revision whose points and targets
// disagree is ErrCorruptData; no partial input is ever returned.
func (u *EvaluationUseCase) GetEvaluationInput(ctx context.Context, routeID uuid.UUID) (EvaluationInput, error) {
	record, err := u.reader.ReadEvaluationInput(ctx, routeID, u.now())
	if errors.Is(err, ErrNotFound) {
		return EvaluationInput{}, ErrNotFound
	}
	if err != nil {
		return EvaluationInput{}, fmt.Errorf("%w: %w", ErrStorageFailure, err)
	}
	if record.RevisionID <= 0 {
		return EvaluationInput{}, fmt.Errorf("%w: public revision has no identity", ErrCorruptData)
	}
	route, err := present(record.Record)
	if err != nil {
		return EvaluationInput{}, err
	}
	targets, err := targetsOf(record)
	if err != nil {
		return EvaluationInput{}, err
	}
	return EvaluationInput{Route: route, RevisionID: record.RevisionID, Targets: targets}, nil
}

// targetsOf requires exactly one confirmed, unretired target per evaluation
// point, matched by ordinal and staged at the point's track vertex. present
// has already checked the points' count, order and vertices.
func targetsOf(r EvaluationRecord) ([]forecast.TargetRevisionID, error) {
	if len(r.Targets) != len(r.Points) {
		return nil, fmt.Errorf("%w: %d staged targets for %d evaluation points", ErrCorruptData, len(r.Targets), len(r.Points))
	}
	targets := make([]forecast.TargetRevisionID, len(r.Targets))
	for i, target := range r.Targets {
		if target.Ordinal != i || target.Coordinate != r.Track[r.Points[i].GPXIndex] {
			return nil, fmt.Errorf("%w: staged target %d disagrees with its evaluation point", ErrCorruptData, i)
		}
		if target.TargetRevisionID == nil || *target.TargetRevisionID <= 0 || target.Retired {
			return nil, fmt.Errorf("%w: evaluation point %d has no confirmed active target", ErrCorruptData, i)
		}
		targets[i] = *target.TargetRevisionID
	}
	return targets, nil
}

// CheckPublication reports routeID's publication relative to expected at a
// newly sampled instant. The state holds at that instant only. Storage
// failures, cancellation and deadlines are errors, never PublicationUnavailable.
func (u *EvaluationUseCase) CheckPublication(ctx context.Context, routeID uuid.UUID, expected RevisionID) (PublicationState, error) {
	current, err := u.reader.ReadPublicRevisionID(ctx, routeID, u.now())
	if errors.Is(err, ErrNotFound) {
		return PublicationUnavailable, nil
	}
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrStorageFailure, err)
	}
	if current != expected {
		return PublicationReplaced, nil
	}
	return PublicationUnchanged, nil
}
