// Package reconcile runs one bounded pass over a route's permission expiry
// and its unfinished forecast target retirement.
//
// A pass records the expiry of public revisions first, through the
// publication use case, then spends the remaining budget on the staging
// reconciliation: private stagings whose permission expired, and retirement
// still pending after a cancellation, an expiry, a withdrawal or a
// replacement. The two parts share one budget of distinct revisions, and a
// revision that the first part processed is never revisited by the second.
// Recording public expiry first keeps a persistently failing retirement from
// starving it: the staging scan retries the least recently attempted work.
package reconcile

import (
	"context"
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

// Expirer records the expiry of public revisions. publication.UseCase
// satisfies it.
type Expirer interface {
	ExpireDue(ctx context.Context, limit int) ([]publication.ExpiryOutcome, error)
}

// Stager reconciles private stagings and pending retirement, skipping the
// revisions already processed. staging.UseCase satisfies it.
type Stager interface {
	Reconcile(ctx context.Context, limit int, skip ...staging.RevisionKey) (staging.ReconcileReport, error)
}

// UseCase runs one reconciliation pass.
type UseCase struct {
	expirer Expirer
	stager  Stager
}

// NewUseCase constructs a UseCase.
func NewUseCase(expirer Expirer, stager Stager) *UseCase {
	return &UseCase{expirer: expirer, stager: stager}
}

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

// Run processes at most limit distinct revisions: first the expiry of public
// revisions, then staging closure and retirement with what remains. A failure
// on one revision is reported in its outcome and does not stop the others. A
// scan failure or a cancelled context stops the pass and returns the outcomes
// already recorded together with ErrStorageFailure.
func (uc *UseCase) Run(ctx context.Context, limit int) (Report, error) {
	if limit < 1 || limit > MaxBatch {
		return Report{}, ErrInvalidInput
	}
	var report Report
	public, err := uc.expirer.ExpireDue(ctx, limit)
	skip := make([]staging.RevisionKey, len(public))
	for i, out := range public {
		skip[i] = staging.RevisionKey{RouteID: out.RouteID, RevisionNumber: out.RevisionNumber}
		report.Outcomes = append(report.Outcomes, publicOutcome(out))
	}
	if err != nil {
		return report, failure{category: ErrStorageFailure, cause: err}
	}
	remaining := limit - len(public)
	if remaining == 0 {
		return report, nil
	}
	staged, err := uc.stager.Reconcile(ctx, remaining, skip...)
	for _, out := range staged.Outcomes {
		report.Outcomes = append(report.Outcomes, stagedOutcome(out))
	}
	if err != nil {
		return report, failure{category: ErrStorageFailure, cause: err}
	}
	return report, nil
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
