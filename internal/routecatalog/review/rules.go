package review

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
)

func validRevision(routeID uuid.UUID, revisionNumber int) bool {
	return routeID != uuid.Nil && revisionNumber > 0 && revisionNumber <= math.MaxInt32
}

func validateIdentity(routeID uuid.UUID, revisionNumber int, actor string, at time.Time) error {
	if !validRevision(routeID, revisionNumber) || strings.TrimSpace(actor) == "" || at.IsZero() {
		return ErrInvalidInput
	}
	return nil
}

func validateValidateInput(in ValidateInput) error {
	if err := validateIdentity(in.RouteID, in.RevisionNumber, in.Actor, in.DecidedAt); err != nil {
		return err
	}
	if in.ManualFinding != nil && !completeFinding(*in.ManualFinding) {
		return ErrInvalidInput
	}
	return nil
}

func validateRejectInput(in RejectInput) error {
	if err := validateIdentity(in.RouteID, in.RevisionNumber, in.Actor, in.DecidedAt); err != nil {
		return err
	}
	if len(in.Reasons) == 0 {
		return ErrInvalidInput
	}
	for _, reason := range in.Reasons {
		if strings.TrimSpace(reason) == "" {
			return ErrInvalidInput
		}
	}
	return nil
}

func completeFinding(f geography.ManualFinding) bool {
	for _, text := range []string{f.BoundaryEdition, f.TrackIdentity, f.Affected, f.Reviewer, f.Evidence, f.Rationale} {
		if strings.TrimSpace(text) == "" {
			return false
		}
	}
	return !f.ReviewedAt.IsZero()
}

// replay reports whether a decision of the requested kind already exists. An
// identical request returns the original outcome; any other request conflicts.
func replay(rev Revision, req request) (Result, bool, error) {
	stored, ok := decisionOfKind(rev, req.kind)
	if !ok {
		return Result{}, false, nil
	}
	if !stored.matches(req) {
		return Result{}, true, ErrConflict
	}
	return Result{RouteID: rev.RouteID, RevisionNumber: rev.Number, State: stored.Resulting, DecisionID: stored.ID}, true, nil
}

// requireState accepts a transition only from one of allowed. A draft that
// has never been decided on is in the wrong state for a later transition;
// any other mismatch means another decision already moved the revision.
func requireState(rev Revision, allowed ...routecatalog.EditorialState) error {
	switch {
	case rev.Published:
		return ErrPublished
	case rev.Consumed:
		return ErrConsumed
	case slices.Contains(allowed, rev.State):
		return nil
	case rev.State == routecatalog.StateDraft:
		return ErrWrongState
	default:
		return ErrConflict
	}
}

func decisionOfKind(rev Revision, kind DecisionKind) (StoredDecision, bool) {
	for _, decision := range rev.Decisions {
		if decision.Kind == kind {
			return decision, true
		}
	}
	return StoredDecision{}, false
}

// matches compares a stored decision with a request at database precision.
func (d StoredDecision) matches(req request) bool {
	return d.Kind == req.kind && d.Actor == req.actor &&
		d.DecidedAt.Equal(req.at.Truncate(time.Microsecond)) &&
		slices.Equal(d.Reasons, req.reasons) && sameFinding(d.Finding, req.finding)
}

func sameFinding(stored, supplied *geography.ManualFinding) bool {
	if stored == nil || supplied == nil {
		return stored == nil && supplied == nil
	}
	return atDatabasePrecision(*stored) == atDatabasePrecision(*supplied)
}

// atDatabasePrecision drops sub-microsecond time and location differences
// that PostgreSQL does not store, so findings compare as stored.
func atDatabasePrecision(f geography.ManualFinding) geography.ManualFinding {
	f.ReviewedAt = f.ReviewedAt.Truncate(time.Microsecond).UTC()
	return f
}
