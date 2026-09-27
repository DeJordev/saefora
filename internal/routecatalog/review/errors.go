package review

import (
	"errors"

	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

// Safe error categories returned by review decisions. Wrapped causes stay
// available to trusted callers through errors.Unwrap but never reach Error().
var (
	// ErrInvalidInput indicates a malformed identity, actor, time, finding or reason.
	ErrInvalidInput = errors.New("invalid editorial decision input")
	// ErrNotFound indicates that the route revision does not exist.
	ErrNotFound = errors.New("route revision not found")
	// ErrWrongState indicates a transition that the revision's state never allows.
	ErrWrongState = errors.New("route revision state does not allow this decision")
	// ErrPublished indicates a decision on the currently published revision.
	ErrPublished = errors.New("route revision is published")
	// ErrConsumed indicates a decision on a revision resolved into another route.
	ErrConsumed = errors.New("route revision was resolved into another route")
	// ErrBlocked indicates current readiness or duplicate blockers; see BlockedError.
	ErrBlocked = errors.New("route revision has unresolved blockers")
	// ErrConflict indicates that a different decision already took this transition.
	ErrConflict = errors.New("conflicting editorial decision already recorded")
	// ErrCorruptData indicates stored revision data that cannot be verified.
	ErrCorruptData = errors.New("corrupt route revision data")
	// ErrStorageFailure indicates that the decision could not be read or committed.
	ErrStorageFailure = errors.New("editorial decision storage failure")
)

// BlockedError lists every current actionable blocker. Blockers carry field,
// code and message only; they never quote private values.
type BlockedError struct {
	Blockers []readiness.Blocker
}

func (err *BlockedError) Error() string { return ErrBlocked.Error() }

// Is reports whether target is ErrBlocked.
func (err *BlockedError) Is(target error) bool { return target == ErrBlocked }

// failure exposes a safe category while retaining its cause for trusted callers.
type failure struct {
	category error
	cause    error
}

func (err failure) Error() string { return err.category.Error() }

func (err failure) Unwrap() error { return err.cause }

func (err failure) Is(target error) bool { return target == err.category }

// Failure wraps cause under a safe review category. Store adapters use it so
// that storage details stay diagnosable without leaking into Error().
func Failure(category, cause error) error {
	return failure{category: category, cause: cause}
}
