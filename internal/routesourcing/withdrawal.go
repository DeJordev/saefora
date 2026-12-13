package routesourcing

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

type evidenceClaim struct {
	count      int
	ineligible bool
}

func (c Capture) evidence() map[syncedroute.Identity]evidenceClaim {
	claims := make(map[syncedroute.Identity]evidenceClaim, len(c.Withdrawals))
	for _, proof := range c.Withdrawals {
		claim := claims[proof.Identity]
		claim.count++
		claim.ineligible = claim.ineligible || proof.Cause == ConfirmedIneligible
		claims[proof.Identity] = claim
	}
	return claims
}

func (s Synchronizer) applyWithdrawals(ctx context.Context, capture Capture, report *ScopeReport,
	claims map[syncedroute.Identity]evidenceClaim, present map[syncedroute.Identity]int,
) {
	proofs := slices.Clone(capture.Withdrawals)
	slices.SortStableFunc(proofs, func(a, b WithdrawalEvidence) int { return cmp.Compare(a.Identity.Key, b.Identity.Key) })
	for _, proof := range proofs {
		if ctx.Err() != nil {
			return
		}
		id := proof.Identity
		result := s.applyWithdrawal(ctx, report, proof, claims[id].count, present[id] > 0)
		report.Records = append(report.Records, result)
	}
}

func (s Synchronizer) applyWithdrawal(ctx context.Context, report *ScopeReport, proof WithdrawalEvidence,
	count int, present bool,
) RecordResult {
	id := proof.Identity
	if !report.Scope.includes(id) || count != 1 || !proof.namesOneRevision() || !proof.Cause.valid() {
		return RecordResult{Identity: id, Outcome: Failed, Err: errInvalidEvidence}
	}
	if omission := withdrawalOmission(report, proof, present); omission != nil {
		return RecordResult{Identity: id, Outcome: Omitted, Omission: omission}
	}
	if proof.PendingRevision > 0 {
		return s.discard(ctx, proof)
	}
	return s.withdraw(ctx, proof)
}

// withdrawalOmission names why valid evidence cannot act in this scope, or
// returns nil when it can.
func withdrawalOmission(report *ScopeReport, proof WithdrawalEvidence, present bool) error {
	switch {
	case proof.Cause == ConfirmedAbsent && report.AbsenceDisabled:
		return ErrAbsenceDisabled
	case proof.Cause == ConfirmedAbsent && (!report.Complete || present):
		return errUnverifiedAbsence
	case report.Err != nil:
		return errFailedCapture
	}
	return nil
}

func (cause WithdrawalCause) valid() bool {
	return cause == ConfirmedAbsent || cause == ConfirmedIneligible
}

func (s Synchronizer) withdraw(ctx context.Context, proof WithdrawalEvidence) RecordResult {
	id := proof.Identity
	known, err := s.Inventory.FindRoute(ctx, id)
	if err != nil {
		return RecordResult{Identity: id, Outcome: Failed, Err: err}
	}
	if known == nil || known.Public.Number != proof.PublicRevision {
		return RecordResult{Identity: id, Outcome: Failed, Err: publication.ErrConflict}
	}
	result, err := s.Withdrawals.WithdrawSource(ctx, publication.WithdrawInput{
		RouteID: known.RouteID, RevisionNumber: proof.PublicRevision,
		Actor: "sync:" + string(id.Provider), Reason: string(proof.Cause),
	})
	if result.RouteID == uuid.Nil {
		return catalogFailure(id, known.RouteID, proof.PublicRevision, err)
	}
	// The committed withdrawal limit can include admissions after the first read.
	_, closeErr := s.Admissions.CloseVetoed(ctx, id)
	return RecordResult{Identity: id, RouteID: result.RouteID, Revision: result.RevisionNumber, Outcome: Withdrawn, Err: errors.Join(err, closeErr)}
}

// discard closes a pending revision that was never public. The catalog
// re-reads the route, so evidence about a revision published or admitted
// since it was collected is a publication.ErrConflict.
func (s Synchronizer) discard(ctx context.Context, proof WithdrawalEvidence) RecordResult {
	id := proof.Identity
	adm, err := s.Admissions.Discard(ctx, id, proof.PendingRevision)
	if adm.RouteID == uuid.Nil {
		return catalogFailure(id, uuid.Nil, proof.PendingRevision, err)
	}
	return RecordResult{Identity: id, RouteID: adm.RouteID, Revision: adm.RevisionNumber, Outcome: Discarded, Err: err}
}
