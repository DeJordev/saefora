package review

import (
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
)

// DecisionKind identifies one editorial transition.
type DecisionKind string

const (
	// DecisionValidate moves a draft to validated.
	DecisionValidate DecisionKind = "validate"
	// DecisionApprove moves a validated revision to approved.
	DecisionApprove DecisionKind = "approve"
	// DecisionReject moves a draft or validated revision to rejected.
	DecisionReject DecisionKind = "reject"
)

// ValidateInput requests validation of one revision. ManualFinding, when
// supplied, must be complete; it is accepted only when the track lies in the
// boundary review band and the finding matches it.
type ValidateInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Actor          string
	DecidedAt      time.Time
	ManualFinding  *geography.ManualFinding
}

// ApproveInput requests approval of one validated revision.
type ApproveInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Actor          string
	DecidedAt      time.Time
}

// RejectInput requests rejection of one draft or validated revision with at
// least one nonblank, actionable reason.
type RejectInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Actor          string
	DecidedAt      time.Time
	Reasons        []string
}

// Result reports a committed decision. It never carries private evidence.
type Result struct {
	RouteID        uuid.UUID
	RevisionNumber int
	State          routecatalog.EditorialState
	DecisionID     int64
}

// Revision is the locked editorial view of one revision that a decision needs.
type Revision struct {
	ID                  int64
	RouteID             uuid.UUID
	Number              int
	State               routecatalog.EditorialState
	Published           bool
	Consumed            bool
	Decisions           []StoredDecision
	DuplicateResolution *DuplicateResolution
}

// StoredDecision is one successful decision previously recorded for a revision.
type StoredDecision struct {
	ID            int64
	Kind          DecisionKind
	Actor         string
	DecidedAt     time.Time
	Resulting     routecatalog.EditorialState
	Reasons       []string
	ContentDigest string
	Finding       *geography.ManualFinding
}

// DuplicateResolution is the RC-08 resolution linked to a revision, with each
// recorded candidate revision's route so the gate can tell which candidates
// belonged to a chosen target route.
type DuplicateResolution struct {
	Kind               duplicates.DecisionKind
	SourceRouteID      uuid.UUID
	SourceRevisionID   int64
	TargetRouteID      *uuid.UUID
	CandidateRouteIDs  []uuid.UUID
	CandidateRevisions []CandidateRevision
}

// CandidateRevision identifies one recorded duplicate candidate revision.
type CandidateRevision struct {
	RouteID    uuid.UUID
	RevisionID int64
}

// NewDecision is a validated transition ready to be recorded atomically with
// the revision's new state.
type NewDecision struct {
	RevisionID    int64
	RouteID       uuid.UUID
	Kind          DecisionKind
	Actor         string
	DecidedAt     time.Time
	Previous      routecatalog.EditorialState
	Resulting     routecatalog.EditorialState
	Reasons       []string
	ContentDigest string
	Geography     *geography.Result
	Finding       *geography.ManualFinding
}
