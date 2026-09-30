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
// this reconciliation recorded the expiry closure. Released is true for a
// revision that was public and stopped being, whose retirement is resumed; it
// has no Closure. Err carries a safe category, such as ErrRetirementPending,
// and retains its cause.
type ReconcileOutcome struct {
	RouteID        uuid.UUID
	RevisionNumber int
	Closure        ClosureKind
	ClosedNow      bool
	Released       bool
	Retired        bool
	Err            error
}

// Reconcile durably closes private stagings whose permission has expired and
// retries pending retirement, whether it follows a closure or the release of
// a revision from publication, processing at most limit revisions and five
// registry calls per revision. A staging is already closed for publication at
// its expiry instant; this operation only records that closure, dated at the
// instant, and retires its references. Revisions in skip were already
// processed by the caller and count toward neither the scans nor the limit.
// Published revisions are left to the expiry and withdrawal workflows. A
// failure on one revision is reported in its outcome and does not stop the
// others.
func (uc *UseCase) Reconcile(ctx context.Context, limit int, skip ...RevisionKey) (ReconcileReport, error) {
	return uc.ReconcileAt(ctx, uc.now(), limit, skip...)
}

// ReconcileAt evaluates the pass at the caller's captured instant.
func (uc *UseCase) ReconcileAt(ctx context.Context, now time.Time, limit int, skip ...RevisionKey) (ReconcileReport, error) {
	if limit < 1 || limit > MaxReconcileBatch {
		return ReconcileReport{}, ErrInvalidInput
	}
	seen := make(map[RevisionKey]bool, limit+len(skip))
	for _, key := range skip {
		seen[key] = true
	}
	var report ReconcileReport
	expired, err := uc.store.ListExpiredStagings(ctx, now, limit+len(skip))
	if err != nil {
		return report, Failure(ErrStorageFailure, fmt.Errorf("list expired stagings: %w", err))
	}
	if err := uc.reconcileCandidates(ctx, expired, now, seen, limit, &report); err != nil {
		return report, err
	}
	remaining := limit - len(report.Outcomes)
	if remaining == 0 {
		return report, nil
	}
	pending, err := uc.store.ListPendingRetirements(ctx, remaining+len(skip))
	if err != nil {
		return report, Failure(ErrStorageFailure, fmt.Errorf("list pending retirements: %w", err))
	}
	if err := uc.reconcileCandidates(ctx, pending, now, seen, limit, &report); err != nil {
		return report, err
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
			return err
		}
		closure, due := expiryClosure(rev, now)
		switch {
		case due:
			if err := s.Close(ctx, rev.ID, closure); err != nil {
				return Failure(ErrStorageFailure, fmt.Errorf("save expiry closure: %w", err))
			}
			out.ClosedNow, out.Closure = true, closure.Kind
		case rev.closed() && rev.Staging.Closure != nil:
			out.Closure = rev.Staging.Closure.Kind
		case rev.released():
			out.Released = true
		default:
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
	if rev.Staging == nil || rev.closed() || rev.Published || !expired(rev, now) {
		return Closure{}, false
	}
	return Closure{Kind: ClosurePermissionExpired, ClosedAt: *rev.PermissionExpiresAt, RecordedAt: now}, true
}

// reconcileCandidates preserves completed outcomes and stops on cancellation.
func (uc *UseCase) reconcileCandidates(ctx context.Context, keys []RevisionKey, now time.Time, seen map[RevisionKey]bool, limit int, report *ReconcileReport) error {
	for _, key := range keys {
		if ctx.Err() != nil {
			return Failure(ErrStorageFailure, ctx.Err())
		}
		if seen[key] || len(report.Outcomes) == limit {
			continue
		}
		seen[key] = true
		report.Outcomes = append(report.Outcomes, uc.reconcileRevision(ctx, key, now))
	}
	if ctx.Err() != nil {
		return Failure(ErrStorageFailure, ctx.Err())
	}
	return nil
}
