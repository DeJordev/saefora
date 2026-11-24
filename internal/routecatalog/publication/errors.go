package publication

import "errors"

// Safe error categories returned by promotion. Wrapped causes stay available
// to trusted callers through errors.Unwrap but never reach Error(), so
// outward messages never quote coordinates, evidence or storage details.
var (
	// ErrInvalidInput indicates a malformed route identity or a blank actor.
	ErrInvalidInput = errors.New("invalid route publication input")
	// ErrNotFound indicates that the route revision does not exist.
	ErrNotFound = errors.New("route revision not found")
	// ErrWrongState indicates a revision that cannot become public in its
	// current state. ErrNotStaged, ErrStagingClosed, ErrPermissionExpired,
	// ErrNoSyncBlock and ErrSyncBlocked are more specific kinds of it.
	ErrWrongState = errors.New("route revision cannot be published in its current state")
	// ErrConflict indicates that the route's publication state changed after
	// the caller observed it, such as a competing publication.
	ErrConflict = errors.New("route publication state changed during publication")
	// ErrCorruptData indicates stored revision, staging or publication data
	// that disagree.
	ErrCorruptData = errors.New("corrupt route publication data")
	// ErrStorageFailure indicates that publication state could not be read or
	// committed. The commit outcome may be unknown; repeating the request
	// discovers it.
	ErrStorageFailure = errors.New("route publication storage failure")
	// ErrRetirementPending accompanies a committed publication whose replaced
	// revision's forecast target references are not all retired yet. The
	// publication stands; repeating it resumes the retirement.
	ErrRetirementPending = errors.New("replaced revision forecast target retirement is pending")
)

// Wrong-state kinds. Each also matches ErrWrongState through errors.Is.
var (
	// ErrNotStaged indicates that not every forecast target is confirmed.
	ErrNotStaged error = wrongState("route revision forecast targets are not fully staged")
	// ErrStagingClosed indicates a staging closed by cancellation or
	// permission expiry, including one whose retirement is pending.
	ErrStagingClosed error = wrongState("route revision staging is closed")
	// ErrPermissionExpired indicates that the publication permission has
	// expired at the promotion instant.
	ErrPermissionExpired error = wrongState("route publication permission has expired")
	// ErrNoSyncBlock indicates a revision without a manual republication block.
	ErrNoSyncBlock error = wrongState("route revision has no republication block")
	// ErrSyncBlocked indicates a synced revision that a manual withdrawal of
	// its route keeps from being published.
	ErrSyncBlocked error = wrongState("route withdrawal blocks the publication of synced revisions")
)

type wrongState string

func (err wrongState) Error() string { return string(err) }

func (err wrongState) Is(target error) bool { return target == ErrWrongState }

// failure exposes a safe category while retaining its cause for trusted callers.
type failure struct {
	category error
	cause    error
}

func (err failure) Error() string { return err.category.Error() }

func (err failure) Unwrap() error { return err.cause }

func (err failure) Is(target error) bool { return errors.Is(err.category, target) }

// Failure wraps cause under a safe publication category. Store adapters use
// it so that storage details stay diagnosable without leaking into Error().
func Failure(category, cause error) error {
	return failure{category: category, cause: cause}
}

// categorized returns err unchanged when it already carries a publication
// category and otherwise wraps it as ErrStorageFailure.
func categorized(err error) error {
	for _, category := range []error{
		ErrInvalidInput, ErrNotFound, ErrWrongState, ErrConflict, ErrCorruptData, ErrStorageFailure, ErrRetirementPending,
	} {
		if errors.Is(err, category) {
			return err
		}
	}
	return Failure(ErrStorageFailure, err)
}
