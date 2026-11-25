package routesourcing

import (
	"cmp"
	"context"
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
	switch {
	case !report.Scope.includes(id) || count != 1 || proof.PublicRevision < 1 || !proof.Cause.valid():
		return RecordResult{Identity: id, Outcome: Failed, Err: errInvalidEvidence}
	case proof.Cause == ConfirmedAbsent && (!report.Complete || present):
		return RecordResult{Identity: id, Outcome: Omitted, Omission: errUnverifiedAbsence}
	case report.Err != nil:
		return RecordResult{Identity: id, Outcome: Omitted, Omission: errFailedCapture}
	}
	return s.withdraw(ctx, proof)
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
	return RecordResult{Identity: id, RouteID: result.RouteID, Revision: result.RevisionNumber, Outcome: Withdrawn, Err: err}
}
