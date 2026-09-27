package review

import (
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
)

// State is the private editorial state of one route revision.
type State string

const (
	// StateDraft is an editable revision that has not passed validation.
	StateDraft State = "draft"
	// StateValidated is a revision whose content passed validation and is frozen.
	StateValidated State = "validated"
	// StateApproved is a validated revision approved for later explicit publication.
	StateApproved State = "approved"
	// StateRejected is a frozen revision that an editor rejected with reasons.
	StateRejected State = "rejected"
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
	State          State
	DecisionID     int64
}

// Revision is the locked editorial view of one revision that a decision needs.
type Revision struct {
	ID                  int64
	RouteID             uuid.UUID
	Number              int
	State               State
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
	Resulting     State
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
	Previous      State
	Resulting     State
	Reasons       []string
	ContentDigest string
	Geography     *geography.Result
	Finding       *geography.ManualFinding
}
