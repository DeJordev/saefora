package duplicates

import "errors"

// Domain errors for duplicate track detection and resolution.
var (
	// ErrNotFound indicates that the requested route or revision does not exist.
	ErrNotFound = errors.New("route revision not found")

	// ErrInvalidInput indicates that input parameters violate domain constraints.
	ErrInvalidInput = errors.New("invalid duplicate detection or resolution input")

	// ErrSourceAlreadyPublished indicates that the source revision is already published.
	ErrSourceAlreadyPublished = errors.New("source revision is already published")

	// ErrSourceAlreadyConsumed indicates that the source revision was already resolved into an existing route.
	ErrSourceAlreadyConsumed = errors.New("source revision was already resolved into an existing route")

	// ErrInvalidTargetRoute indicates that the chosen target route is not in the candidate set.
	ErrInvalidTargetRoute = errors.New("chosen target route is not among matching candidates")

	// ErrStaleCandidates indicates that candidate state has changed and requires re-evaluation.
	ErrStaleCandidates = errors.New("candidate set is stale and must be re-evaluated")

	// ErrConflict indicates a conflicting duplicate resolution already exists.
	ErrConflict = errors.New("conflicting duplicate resolution already exists")

	// ErrCorruptData indicates that stored geometry or track data is corrupted.
	ErrCorruptData = errors.New("corrupt track geometry")

	// ErrStorageFailure indicates an underlying persistence failure.
	ErrStorageFailure = errors.New("duplicate detection storage failure")

	// ErrSearchIncomplete indicates that too many nearby revisions need geometric comparison.
	ErrSearchIncomplete = errors.New("duplicate search incomplete")
)
