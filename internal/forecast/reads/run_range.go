package reads

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// MaxRunPageSize is the hard limit of runs in one range page. It bounds the
// work of a single read; raising it needs query-plan evidence.
const MaxRunPageSize = 14

// RunRange asks for the eligible runs of one model, grid and target revision
// whose model run lies in [From, To], newest first. Eligible runs are those
// ReadExact accepts.
type RunRange struct {
	Model    string
	Grid     string
	Revision forecast.TargetRevisionID
	// From and To are inclusive model run bounds; both are required.
	From time.Time
	To   time.Time
	// Limit is the number of runs in the page, from 1 to MaxRunPageSize.
	Limit int
	// After resumes the range after the last run of a previous page. The
	// zero value reads the first page.
	After RunCursor
}

// RunCursor is an opaque position in a run range. Callers pass back
// RunPage.Next unchanged and never build or parse one.
type RunCursor string

// RunPage is one page of a run range. Series holds one complete Series per
// run in descending ModelRun, each as ReadExact would return it. Next is
// empty when no eligible run remains in the range.
type RunPage struct {
	Series []Series
	Next   RunCursor
}

const runCursorPrefix = "v1:"

// EncodeRunCursor returns the cursor that resumes a range after modelRun.
func EncodeRunCursor(modelRun time.Time) RunCursor {
	raw := runCursorPrefix + strconv.FormatInt(modelRun.UnixNano(), 10)
	return RunCursor(base64.RawURLEncoding.EncodeToString([]byte(raw)))
}

// DecodeRunCursor returns the model run a cursor resumes after, in UTC. The
// empty cursor decodes to the zero time. A cursor that is not base64url, has
// an unknown version or a non-numeric position is a ReadValidationError.
func DecodeRunCursor(cursor RunCursor) (time.Time, error) {
	if cursor == "" {
		return time.Time{}, nil
	}
	invalid := ReadValidationError{Reason: "malformed run cursor"}
	raw, err := base64.RawURLEncoding.DecodeString(string(cursor))
	if err != nil {
		return time.Time{}, invalid
	}
	position, found := strings.CutPrefix(string(raw), runCursorPrefix)
	if !found {
		return time.Time{}, invalid
	}
	nanos, err := strconv.ParseInt(position, 10, 64)
	if err != nil {
		return time.Time{}, invalid
	}
	return time.Unix(0, nanos).UTC(), nil
}

// ValidateRangeRequest rejects a blank model or grid, a non-positive
// revision, a missing or reversed bound, a Limit outside 1..MaxRunPageSize
// and a cursor that is malformed or lies outside [From, To].
func ValidateRangeRequest(query RunRange) error {
	if err := validateSeries(query.Model, query.Grid); err != nil {
		return err
	}
	if err := validateRevision(query.Revision); err != nil {
		return err
	}
	if err := validateRunBounds(query.From, query.To); err != nil {
		return err
	}
	if query.Limit < 1 || query.Limit > MaxRunPageSize {
		return ReadValidationError{Reason: "page size must be between 1 and " + strconv.Itoa(MaxRunPageSize)}
	}
	return validateRunCursor(query.After, query.From, query.To)
}

func validateRunBounds(from, to time.Time) error {
	if from.IsZero() || to.IsZero() {
		return ReadValidationError{Reason: "both run bounds are required"}
	}
	if from.After(to) {
		return ReadValidationError{Reason: "lower run bound must not be after the upper one"}
	}
	return nil
}

// validateRunCursor accepts an empty cursor, or a well-formed one inside
// [from, to].
func validateRunCursor(cursor RunCursor, from, to time.Time) error {
	after, err := DecodeRunCursor(cursor)
	if err != nil {
		return err
	}
	if cursor != "" && (after.Before(from) || after.After(to)) {
		return ReadValidationError{Reason: "run cursor lies outside the run bounds"}
	}
	return nil
}
