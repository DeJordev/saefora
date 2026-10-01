package reconcile

import (
	"context"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// Candidate identifies one revision selected for reconciliation. Category is
// a scan hint; business operations recheck authority under their existing locks.
type Candidate struct {
	RevisionID int64
	Key        staging.RevisionKey
	Category   Category
}

// Store selects a common bounded queue and durably rotates attempted revisions.
type Store interface {
	ListReconciliationCandidates(ctx context.Context, at time.Time, limit int) ([]Candidate, error)
	// RecordReconciliationAttempt commits selection independently of business
	// effects, even if those effects subsequently roll back. Failure stops the pass.
	RecordReconciliationAttempt(ctx context.Context, revisionID int64, at time.Time) error
}

// Expirer rechecks and expires one public revision at the pass instant.
type Expirer interface {
	ExpireOneAt(ctx context.Context, key staging.RevisionKey, at time.Time) (publication.ExpiryOutcome, bool)
}

// Stager rechecks and reconciles one private or released revision.
type Stager interface {
	ReconcileOneAt(ctx context.Context, key staging.RevisionKey, at time.Time) staging.ReconcileOutcome
}

// UseCase owns a bounded reconciliation pass over the common queue.
type UseCase struct {
	store   Store
	expirer Expirer
	stager  Stager
	now     func() time.Time
}

// NewUseCase constructs a pass with an explicit evaluation clock.
func NewUseCase(store Store, expirer Expirer, stager Stager, clock func() time.Time) *UseCase {
	return &UseCase{store: store, expirer: expirer, stager: stager, now: clock}
}

// Run attempts each selected revision once. Durable attempt order lets later
// invocations advance after local failures. Storage/cancellation stops the pass
// with completed outcomes intact; business failures remain per-revision outcomes.
func (uc *UseCase) Run(ctx context.Context, limit int) (Report, error) {
	if limit < 1 || limit > MaxBatch {
		return Report{}, ErrInvalidInput
	}
	at := uc.now()
	candidates, err := uc.store.ListReconciliationCandidates(ctx, at, limit)
	if err != nil {
		return Report{}, failure{ErrStorageFailure, err}
	}
	var report Report
	seen := make(map[staging.RevisionKey]bool, limit)
	for _, c := range candidates {
		if seen[c.Key] || len(seen) == limit {
			continue
		}
		seen[c.Key] = true
		out, processed, err := uc.attempt(ctx, c, at)
		if err != nil {
			return report, failure{ErrStorageFailure, err}
		}
		if processed {
			report.Outcomes = append(report.Outcomes, out)
		}
	}
	if ctx.Err() != nil {
		return report, failure{ErrStorageFailure, ctx.Err()}
	}
	return report, nil
}

func (uc *UseCase) process(ctx context.Context, c Candidate, at time.Time) (Outcome, bool) {
	if c.Category == PublicExpiry {
		out, processed := uc.expirer.ExpireOneAt(ctx, c.Key, at)
		return publicOutcome(out), processed
	}
	out := uc.stager.ReconcileOneAt(ctx, c.Key, at)
	result := stagedOutcome(out)
	if out.Closure == "" && !out.Released {
		result.Category = c.Category
	}
	return result, true
}

// attempt records selection before performing any revision effect.
func (uc *UseCase) attempt(ctx context.Context, c Candidate, at time.Time) (Outcome, bool, error) {
	if ctx.Err() != nil {
		return Outcome{}, false, ctx.Err()
	}
	if err := uc.store.RecordReconciliationAttempt(ctx, c.RevisionID, at); err != nil {
		return Outcome{}, false, err
	}
	out, processed := uc.process(ctx, c, at)
	return out, processed, nil
}
