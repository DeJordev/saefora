package review

import (
	"context"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

// Transaction is the consumer-owned view of one locked revision inside a
// single database transaction. Reads observe one coherent snapshot and the
// recorded decision commits only if the surrounding Decide call succeeds.
type Transaction interface {
	readiness.SnapshotReader
	readiness.GeographicEvaluator
	FindCandidates(ctx context.Context, routeID uuid.UUID, revisionNumber int) ([]duplicates.Candidate, error)
	RecordDecision(ctx context.Context, decision NewDecision) (int64, error)
	// DeriveDraft copies a revision's content into the next revision number of
	// the same route as a linked draft and returns that number.
	DeriveDraft(ctx context.Context, sourceRevisionID int64) (int, error)
}

// Store serializes decisions and corrections per revision. Decide locks the
// route and revision, calls decide with its current view, and commits only
// when decide returns nil.
// It returns ErrNotFound for a missing revision and ErrConflict when a
// concurrent decision prevents a coherent commit.
type Store interface {
	Decide(
		ctx context.Context,
		routeID uuid.UUID,
		revisionNumber int,
		decide func(context.Context, Revision, Transaction) (Result, error),
	) (Result, error)
}
