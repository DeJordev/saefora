// Package reads owns the internal read contract for the monitored forecast
// archive. A read returns exactly one run of one model and grid: the
// promoted current run, or one exact run that met the promotion rule. It
// never fills a gap from another run, model, grid or target revision, and it
// reports each revision's coverage instead of fabricating missing data.
package reads

import (
	"context"
	"errors"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// MaxCurrentRevisions is the hard limit of target revisions in one current
// read. It bounds the work of a single read.
const MaxCurrentRevisions = 100

// Coverage states how a target revision took part in the passes for the run
// a Series belongs to. It is derived from recorded attempts, never from the
// presence of archived rows.
type Coverage string

const (
	// CoverageAttempted means at least one pass for the run recorded a
	// successful attempt for the revision.
	CoverageAttempted Coverage = "attempted"
	// CoverageAttemptFailed means the revision was in the snapshot of at
	// least one pass for the run, but no recorded attempt succeeded.
	CoverageAttemptFailed Coverage = "attempt_failed"
	// CoverageNotAttempted means no pass for the run snapshotted the
	// revision, for example because it became active after the pass began.
	CoverageNotAttempted Coverage = "not_attempted"
)

// Series is everything archived for one target revision in one run.
// Values are ordered by valid instant, variable and effective point; sky
// conditions by valid instant and effective point; absences by valid
// instant and source field; solar days and absences by date. Rows archived
// for the run are returned whatever the Coverage is.
//
// Absences include only those stored under this exact run. SolarDays and
// SolarAbsences cover the UTC calendar days of the series' instants, the
// same days ingestion requested solar information for.
type Series struct {
	TargetRevision forecast.TargetRevisionID
	RequestedPoint forecast.Point
	Model          string
	Grid           string
	ModelRun       time.Time
	Coverage       Coverage
	Values         []forecast.NumericValue
	SkyConditions  []forecast.SkyCondition
	Absences       []forecast.NumericAbsence
	SolarDays      []forecast.SolarDay
	SolarAbsences  []forecast.SolarAbsence
}

// Snapshot is the promoted current run of one model and grid for several
// target revisions, read at one moment. Every Series shares its run identity
// and Series is ordered by ascending target revision.
type Snapshot struct {
	Model    string
	Grid     string
	ModelRun time.Time
	Series   []Series
}

// SeriesReader reads the monitored forecast archive. Implementations read
// each call in one consistent snapshot, so a concurrent promotion yields the
// old or the new run, never a mixture.
type SeriesReader interface {
	// ReadCurrent returns the promoted run of model/grid for revisions. It
	// returns ErrNoPromotedRun when model/grid has no promoted run yet and
	// ErrUnknownTargetRevision when any revision does not exist.
	ReadCurrent(ctx context.Context, model, grid string, revisions []forecast.TargetRevisionID) (Snapshot, error)
	// ReadExact returns the run of model/grid identified by modelRun for
	// revision. The run must be the promoted one, or not newer than it with
	// at least one pass whose every snapshotted revision was attempted;
	// otherwise it returns ErrRunNotFound. It returns
	// ErrUnknownTargetRevision when revision does not exist.
	ReadExact(ctx context.Context, model, grid string, modelRun time.Time, revision forecast.TargetRevisionID) (Series, error)
	// ReadRange returns one page of the runs ReadExact accepts for
	// query.Revision whose model run lies in [query.From, query.To], newest
	// first. It returns ErrNoPromotedRun when model/grid has no promoted run
	// and ErrUnknownTargetRevision when the revision does not exist; a range
	// without eligible runs is an empty page.
	//
	// Each page is its own snapshot. Eligibility only grows, so following
	// Next returns every run that was eligible when the first page was read
	// exactly once. A run that becomes eligible later appears only if it is
	// older than the cursor; restarting from the first page shows it.
	ReadRange(ctx context.Context, query RunRange) (RunPage, error)
}

var (
	// ErrNoPromotedRun reports that a model/grid has no promoted run yet.
	ErrNoPromotedRun = errors.New("forecast: no promoted run")
	// ErrRunNotFound reports that a requested run does not exist or never
	// met the promotion rule.
	ErrRunNotFound = errors.New("forecast: run not found")
	// ErrUnknownTargetRevision reports a requested target revision that does
	// not exist.
	ErrUnknownTargetRevision = errors.New("forecast: unknown target revision")
)

// ReadValidationError reports read input rejected before any database I/O.
type ReadValidationError struct{ Reason string }

// Error implements error.
func (e ReadValidationError) Error() string { return "invalid forecast read: " + e.Reason }

// ValidateCurrentRequest rejects a blank model or grid and a revision list
// that is empty, longer than MaxCurrentRevisions, or holds a non-positive or
// duplicated ID.
func ValidateCurrentRequest(model, grid string, revisions []forecast.TargetRevisionID) error {
	if err := validateSeries(model, grid); err != nil {
		return err
	}
	if len(revisions) == 0 {
		return ReadValidationError{Reason: "at least one target revision is required"}
	}
	if len(revisions) > MaxCurrentRevisions {
		return ReadValidationError{Reason: "too many target revisions"}
	}
	seen := make(map[forecast.TargetRevisionID]struct{}, len(revisions))
	for _, revision := range revisions {
		if err := validateRevision(revision); err != nil {
			return err
		}
		if _, duplicated := seen[revision]; duplicated {
			return ReadValidationError{Reason: "target revisions must not repeat"}
		}
		seen[revision] = struct{}{}
	}
	return nil
}

// ValidateExactRequest rejects a blank model or grid, a zero model run and a
// non-positive revision.
func ValidateExactRequest(model, grid string, modelRun time.Time, revision forecast.TargetRevisionID) error {
	if err := validateSeries(model, grid); err != nil {
		return err
	}
	if modelRun.IsZero() {
		return ReadValidationError{Reason: "model run must not be zero"}
	}
	return validateRevision(revision)
}

func validateSeries(model, grid string) error {
	if model == "" {
		return ReadValidationError{Reason: "model must not be blank"}
	}
	if grid == "" {
		return ReadValidationError{Reason: "grid must not be blank"}
	}
	return nil
}

func validateRevision(revision forecast.TargetRevisionID) error {
	if revision <= 0 {
		return ReadValidationError{Reason: "target revision must be positive"}
	}
	return nil
}
