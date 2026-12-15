// Package routesourcing coordinates normalized captures of open route sources
// while the route catalog owns all validation and publication writes.
package routesourcing

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// Inventory looks up the catalog state for a source identity.
type Inventory interface {
	FindRoute(context.Context, syncedroute.Identity) (*syncedroute.KnownRoute, error)
}

// Admissions validates, publishes and closes synced revisions through the catalog.
type Admissions interface {
	Admit(context.Context, syncedroute.Record) (syncedroute.Admission, error)
	Publish(context.Context, syncedroute.Admission) (publication.Result, error)
	Discard(ctx context.Context, id syncedroute.Identity, pending int) (syncedroute.Admission, error)
	CloseVetoed(context.Context, syncedroute.Identity) (syncedroute.Admission, error)
}

// Withdrawals applies a source withdrawal through the catalog.
type Withdrawals interface {
	WithdrawSource(context.Context, publication.WithdrawInput) (publication.WithdrawResult, error)
}

// Synchronizer applies a run through catalog-owned ports. A caller provides
// the captures for one run and serializes runs over the same scope. A non-nil
// Limit bounds the new routes of the run and disables absence withdrawals.
type Synchronizer struct {
	Inventory   Inventory
	Admissions  Admissions
	Withdrawals Withdrawals
	Limit       *AdmissionLimit
}

// Outcome identifies the observable result of applying a record or withdrawal.
type Outcome string

const (
	// Added is a first publication.
	Added Outcome = "added"
	// Changed is a replacement or restoration of a previously published route.
	Changed Outcome = "changed"
	// Unchanged confirms a public revision already matching the record.
	Unchanged Outcome = "unchanged"
	// Withdrawn confirms the source withdrawal of a route.
	Withdrawn Outcome = "withdrawn"
	// Discarded confirms the closure of a revision that was never public.
	Discarded Outcome = "discarded"
	// Omitted is an expected exclusion, with the reason in Omission.
	Omitted Outcome = "omitted"
	// Failed identifies work incomplete due to an operational error.
	Failed Outcome = "failed"
)

// RecordResult carries a catalog decision or reason per identity. A committed
// result can also have Err when forecast target retirement needs a retry.
type RecordResult struct {
	Identity syncedroute.Identity
	RouteID  uuid.UUID
	Revision int
	Outcome  Outcome
	Omission error
	Err      error
}

// ScopeReport contains evidence of completeness and results for one scope.
// Err identifies a scope failure separately from errors on individual records.
// Incomplete is the capture's reason for not being complete, when it gave one.
// AbsenceDisabled records that an admission limit disabled absence withdrawals.
type ScopeReport struct {
	Scope           Scope
	Complete        bool
	Incomplete      error
	AbsenceDisabled bool
	Err             error
	Records         []RecordResult
}

// Run applies captures sequentially, with Xunta first and stable identity
// ordering within each scope. An error leaves other records and scopes eligible
// to proceed unless the caller cancelled the run.
func (s Synchronizer) Run(ctx context.Context, input []Capture) []ScopeReport {
	captures := slices.Clone(input)
	slices.SortStableFunc(captures, func(a, b Capture) int { return compareScope(a.Scope, b.Scope) })
	counts := make(map[Scope]int, len(captures))
	for _, capture := range captures {
		counts[capture.Scope]++
	}
	reports := make([]ScopeReport, 0, len(captures))
	for _, capture := range captures {
		if !capture.Scope.valid() || counts[capture.Scope] != 1 {
			reports = append(reports, ScopeReport{Scope: capture.Scope, Err: errors.Join(capture.Err, errInvalidScope)})
			continue
		}
		reports = append(reports, s.apply(ctx, capture))
	}
	return reports
}

func (s Synchronizer) apply(ctx context.Context, capture Capture) ScopeReport {
	present, unambiguous := capture.inventory()
	report := ScopeReport{Scope: capture.Scope, Complete: capture.Complete && capture.Err == nil && unambiguous,
		Incomplete: capture.Incomplete, AbsenceDisabled: s.Limit != nil, Err: capture.Err}
	records := slices.Clone(capture.Records)
	slices.SortStableFunc(records, func(a, b CapturedRecord) int { return compareIdentity(a.Record.Identity, b.Record.Identity) })
	evidence := capture.evidence()
	for _, entry := range records {
		if ctx.Err() != nil {
			break
		}
		id := entry.Record.Identity
		if evidence[id].ineligible && present[id] == 1 {
			continue // The source confirmed loss of eligibility for this identity.
		}
		report.Records = append(report.Records, s.applyRecord(ctx, entry, present[id]))
	}
	s.applyWithdrawals(ctx, capture, &report, evidence, present)
	if err := ctx.Err(); err != nil {
		report.Err = errors.Join(report.Err, err)
	}
	return report
}

func (s Synchronizer) applyRecord(ctx context.Context, entry CapturedRecord, inventoryCount int) RecordResult {
	id := entry.Record.Identity
	if inventoryCount != 1 {
		return RecordResult{Identity: id, Outcome: Failed, Err: errInvalidRecord}
	}
	if entry.Err != nil {
		return RecordResult{Identity: id, Outcome: Failed, Err: entry.Err}
	}
	if entry.Omission != nil {
		return RecordResult{Identity: id, Outcome: Omitted, Omission: entry.Omission}
	}
	before, err := s.Inventory.FindRoute(ctx, id)
	if err != nil {
		return RecordResult{Identity: id, Outcome: Failed, Err: err}
	}
	if before == nil && s.Limit.spent() {
		return RecordResult{Identity: id, Outcome: Omitted, Omission: ErrDeferredNewRoute}
	}
	admission, err := s.Admissions.Admit(ctx, entry.Record)
	if err != nil {
		return catalogFailure(id, admission.RouteID, admission.RevisionNumber, err)
	}
	if before == nil {
		s.Limit.consume()
	}
	published, err := s.Admissions.Publish(ctx, admission)
	if published.RouteID == uuid.Nil {
		return catalogFailure(id, admission.RouteID, admission.RevisionNumber, err)
	}
	return RecordResult{Identity: id, RouteID: published.RouteID, Revision: published.RevisionNumber,
		Outcome: publicationOutcome(before, published), Err: err}
}

func publicationOutcome(before *syncedroute.KnownRoute, published publication.Result) Outcome {
	if before != nil && before.RouteID == published.RouteID && !before.Withdrawn && before.Public.Number == published.RevisionNumber {
		return Unchanged
	}
	if published.Replaced != nil {
		return Changed
	}
	return Added
}

func catalogFailure(id syncedroute.Identity, route uuid.UUID, revision int, err error) RecordResult {
	result := RecordResult{Identity: id, RouteID: route, Revision: revision, Outcome: Failed, Err: err}
	var omission *syncedroute.OmissionError
	if errors.As(err, &omission) || errors.Is(err, syncedroute.ErrWithdrawn) || errors.Is(err, publication.ErrSyncBlocked) {
		result.Outcome, result.Omission, result.Err = Omitted, err, nil
	}
	return result
}
