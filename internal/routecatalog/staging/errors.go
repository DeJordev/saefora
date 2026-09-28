package staging

import "errors"

// Safe error categories returned by staging operations. Wrapped causes stay
// available to trusted callers through errors.Unwrap but never reach Error(),
// so outward messages never quote coordinates, keys or storage details.
var (
	// ErrInvalidInput indicates a malformed route identity.
	ErrInvalidInput = errors.New("invalid target staging input")
	// ErrNotFound indicates that the route revision does not exist.
	ErrNotFound = errors.New("route revision not found")
	// ErrWrongState indicates a revision that is not approved for publication.
	ErrWrongState = errors.New("route revision is not approved for staging")
	// ErrPublished indicates the route's currently published revision.
	ErrPublished = errors.New("route revision is published")
	// ErrClosed indicates a staging closed by cancellation or permission expiry.
	ErrClosed = errors.New("route revision staging is closed")
	// ErrPermissionExpired indicates that the publication permission has expired.
	ErrPermissionExpired = errors.New("route publication permission has expired")
	// ErrCorruptData indicates stored points or staging state that disagree.
	ErrCorruptData = errors.New("corrupt route target staging data")
	// ErrConflict indicates a registry result inconsistent with the frozen point.
	ErrConflict = errors.New("forecast target registration conflict")
	// ErrRegistryFailure indicates that forecast-core's registry call failed.
	ErrRegistryFailure = errors.New("forecast target registry failure")
	// ErrStorageFailure indicates that staging state could not be read or saved.
	ErrStorageFailure = errors.New("route target staging storage failure")
	// ErrRetirementPending indicates a durably closed staging whose reference
	// retirement is incomplete and will be retried.
	ErrRetirementPending = errors.New("forecast target retirement is pending")
)

// failure exposes a safe category while retaining its cause for trusted callers.
type failure struct {
	category error
	cause    error
}

func (err failure) Error() string { return err.category.Error() }

func (err failure) Unwrap() error { return err.cause }

func (err failure) Is(target error) bool { return target == err.category }

// Failure wraps cause under a safe staging category. Store adapters use it so
// that storage details stay diagnosable without leaking into Error().
func Failure(category, cause error) error {
	return failure{category: category, cause: cause}
}

// categorized returns err unchanged when it already carries a staging
// category and otherwise wraps it under fallback.
func categorized(err error, fallback error) error {
	for _, category := range []error{
		ErrInvalidInput, ErrNotFound, ErrWrongState, ErrPublished, ErrClosed, ErrPermissionExpired,
		ErrCorruptData, ErrConflict, ErrRegistryFailure, ErrStorageFailure, ErrRetirementPending,
	} {
		if errors.Is(err, category) {
			return err
		}
	}
	return Failure(fallback, err)
}
