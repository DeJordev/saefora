// Package reconcile runs one bounded pass over route permission expiry and
// unfinished target retirement. A common queue records selection before
// business effects so a persistent local failure yields to other revisions.
package reconcile

import (
	"errors"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// Safe error categories of a pass. Wrapped causes stay available to trusted
// callers but never reach Error().
var (
	// ErrInvalidInput indicates a limit outside 1 to MaxBatch.
	ErrInvalidInput = errors.New("invalid route reconciliation input")
	// ErrStorageFailure indicates that a scan failed or the pass was cancelled
	// before it could finish. Recorded outcomes stand; repeating resumes.
	ErrStorageFailure = errors.New("route reconciliation storage failure")
)

// failure exposes a safe category while retaining its cause for trusted callers.
type failure struct {
	category error
	cause    error
}

func (err failure) Error() string { return err.category.Error() }

func (err failure) Unwrap() []error { return []error{err.category, err.cause} }

// MaxBatch bounds the revisions one pass may process.
const MaxBatch = staging.MaxReconcileBatch

// Category is why a revision was processed.
type Category string

const (
	// PublicExpiry is a public revision whose permission expired.
	PublicExpiry Category = "public_expiry"
	// PrivateExpiry is a private staging closed by permission expiry.
	PrivateExpiry Category = "private_expiry"
	// Cancelled is a private staging closed by an editorial cancellation.
	Cancelled Category = "cancelled"
	// Released is a revision that stopped being public, by withdrawal or
	// replacement, whose retirement is pending.
	Released Category = "released"
)

// Problem is the safe category of an unresolved outcome.
type Problem string

const (
	// NoProblem means the processed revision has no failure.
	NoProblem Problem = ""
	// RetirementPending means some forecast target reference is not retired.
	RetirementPending Problem = "retirement_pending"
	// StorageFailure means the revision's state could not be read or saved.
	StorageFailure Problem = "storage_failure"
	// OtherFailure is any other failure of one revision.
	OtherFailure Problem = "failure"
)

// Outcome reports one processed revision. ExpiryRecorded is true when this
// pass saved its expiry. Err retains the cause for trusted callers; Problem
// is its safe category.
type Outcome struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Category       Category
	ExpiryRecorded bool
	Retired        bool
	Problem        Problem
	Err            error
}

// Report lists every revision one pass processed.
type Report struct {
	Outcomes []Outcome
}

// Counts summarizes a report. Expiry recording and retirement are counted
// independently, so one revision may be in several counts.
type Counts struct {
	Processed        int
	ExpiriesRecorded int
	Retired          int
	Pending          int
	Failed           int
}

// Counts totals the report's outcomes.
func (r Report) Counts() Counts {
	c := Counts{Processed: len(r.Outcomes)}
	for _, out := range r.Outcomes {
		if out.ExpiryRecorded {
			c.ExpiriesRecorded++
		}
		if out.Retired {
			c.Retired++
		}
		switch out.Problem {
		case NoProblem:
		case RetirementPending:
			c.Pending++
		default:
			c.Failed++
		}
	}
	return c
}

// Unresolved reports whether any processed revision failed or still has
// pending retirement. Work the budget left unattempted does not count.
func (r Report) Unresolved() bool {
	c := r.Counts()
	return c.Pending > 0 || c.Failed > 0
}

func publicOutcome(out publication.ExpiryOutcome) Outcome {
	return Outcome{
		RouteID: out.RouteID, RevisionNumber: out.RevisionNumber, Category: PublicExpiry,
		ExpiryRecorded: out.RecordedNow, Retired: out.Retired, Problem: problemOf(out.Err), Err: out.Err,
	}
}

func stagedOutcome(out staging.ReconcileOutcome) Outcome {
	category := Released
	switch {
	case out.Closure == staging.ClosureCancelled:
		category = Cancelled
	case out.Closure == staging.ClosurePermissionExpired:
		category = PrivateExpiry
	}
	return Outcome{
		RouteID: out.RouteID, RevisionNumber: out.RevisionNumber, Category: category,
		ExpiryRecorded: out.ClosedNow, Retired: out.Retired, Problem: problemOf(out.Err), Err: out.Err,
	}
}

// problemOf maps a use-case error to its safe category.
func problemOf(err error) Problem {
	switch {
	case err == nil:
		return NoProblem
	case errors.Is(err, publication.ErrRetirementPending), errors.Is(err, staging.ErrRetirementPending):
		return RetirementPending
	case errors.Is(err, publication.ErrStorageFailure), errors.Is(err, staging.ErrStorageFailure):
		return StorageFailure
	default:
		return OtherFailure
	}
}
