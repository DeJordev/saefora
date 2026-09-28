package staging

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// MaxReconcileBatch bounds the revisions one reconciliation may process.
const MaxReconcileBatch = 100

// RevisionKey identifies one revision found by a reconciliation scan.
type RevisionKey struct {
	RouteID        uuid.UUID
	RevisionNumber int
}

// ReconcileReport lists every revision one reconciliation processed.
type ReconcileReport struct {
	Outcomes []ReconcileOutcome
}

// ReconcileOutcome reports one processed revision. ClosedNow is true when
// this reconciliation recorded the expiry closure. Err carries a safe
// category, such as ErrRetirementPending, and retains its cause.
type ReconcileOutcome struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Closure        ClosureKind
	ClosedNow      bool
	Retired        bool
	Err            error
}

// Reconcile durably closes private stagings whose permission has expired and
// retries pending retirement, including after cancellation, processing at
// most limit revisions and five registry calls per revision. A staging is
// already closed for publication at its expiry instant; this operation only
// records that closure, dated at the instant, and retires its references.
// Published revisions are left to the withdrawal workflow. A failure on one
// revision is reported in its outcome and does not stop the others.
func (uc *UseCase) Reconcile(ctx context.Context, limit int) (ReconcileReport, error) {
	if limit < 1 || limit > MaxReconcileBatch {
		return ReconcileReport{}, ErrInvalidInput
	}
	now := uc.now()
	expired, err := uc.store.ListExpiredStagings(ctx, now, limit)
	if err != nil {
		return ReconcileReport{}, Failure(ErrStorageFailure, fmt.Errorf("list expired stagings: %w", err))
	}
	var report ReconcileReport
	seen := make(map[RevisionKey]bool, limit)
	for _, key := range expired {
		seen[key] = true
		report.Outcomes = append(report.Outcomes, uc.reconcileRevision(ctx, key, now))
	}
	if len(report.Outcomes) >= limit {
		return report, nil
	}
	pending, err := uc.store.ListPendingRetirements(ctx, limit-len(report.Outcomes))
	if err != nil {
		return report, Failure(ErrStorageFailure, fmt.Errorf("list pending retirements: %w", err))
	}
	for _, key := range pending {
		if !seen[key] {
			report.Outcomes = append(report.Outcomes, uc.reconcileRevision(ctx, key, now))
		}
	}
	return report, nil
}

// reconcileRevision rechecks one scanned revision under its lock, records an
// expiry closure when still due and retires a closed staging's references.
func (uc *UseCase) reconcileRevision(ctx context.Context, key RevisionKey, now time.Time) ReconcileOutcome {
	out := ReconcileOutcome{RouteID: key.RouteID, RevisionNumber: key.RevisionNumber}
	err := uc.store.WithRevision(ctx, key.RouteID, key.RevisionNumber, func(ctx context.Context, s Session) error {
		rev, err := s.Load(ctx)
		if err != nil {
			return categorized(err, ErrStorageFailure)
		}
		if closure, due := expiryClosure(rev, now); due {
			if err := s.Close(ctx, rev.ID, closure); err != nil {
				return Failure(ErrStorageFailure, fmt.Errorf("save expiry closure: %w", err))
			}
			out.ClosedNow, out.Closure = true, closure.Kind
		} else if rev.Staging != nil && rev.Staging.Status == StatusClosed && rev.Staging.Closure != nil {
			out.Closure = rev.Staging.Closure.Kind
		} else {
			return nil
		}
		out.Retired, err = uc.retire(ctx, s, rev)
		return err
	})
	if err != nil {
		out.Err = categorized(err, ErrStorageFailure)
	}
	return out
}

// expiryClosure returns the closure of an open, unpublished staging whose
// permission has expired, dated at the expiry instant.
func expiryClosure(rev Revision, now time.Time) (Closure, bool) {
	if rev.Staging == nil || rev.Staging.Status == StatusClosed || rev.Published || !expired(rev, now) {
		return Closure{}, false
	}
	return Closure{Kind: ClosurePermissionExpired, ClosedAt: *rev.PermissionExpiresAt, RecordedAt: now}, true
}
