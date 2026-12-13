package routesourcing

import (
	"context"
	"errors"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// The run budget spans scopes: Xunta consumes it first, then OSM.
func TestRunAdmitsAtMostTheLimitOfNewRoutesAcrossScopes(t *testing.T) {
	known, rejected, first, second, third := xunta("e01"), xunta("e02"), xunta("e03"), xunta("e04"), osm("relation/1")
	omitted := record(xunta("e05"))
	omitted.Omission = errUnavailable
	catalog := newCatalog()
	catalog.seed(known, 1)
	catalog.reject = func(id syncedroute.Identity) error {
		if id == rejected {
			return &syncedroute.OmissionError{Reason: syncedroute.ReasonDuplicate, Conflict: &duplicates.Candidate{}}
		}
		return nil
	}
	syncer := catalog.syncer()
	syncer.Limit = NewAdmissionLimit(1)
	reports := syncer.Run(context.Background(), []Capture{
		{Scope: xuntaScope(), Records: []CapturedRecord{record(known), record(rejected), record(first), record(second), omitted}},
		{Scope: osmScope(), Records: []CapturedRecord{record(third)}},
	})
	// The known route updates and the duplicate and omission consume nothing.
	assertOutcomes(t, reports[0], Changed, Omitted, Added, Omitted, Omitted)
	assertOutcomes(t, reports[1], Omitted)
	for _, deferred := range []RecordResult{reports[0].Records[3], reports[1].Records[0]} {
		if !errors.Is(deferred.Omission, ErrDeferredNewRoute) || deferred.Err != nil {
			t.Fatalf("deferred record = %+v", deferred)
		}
	}
	if reports[0].Records[4].Omission != errUnavailable || catalog.known[second] != nil || catalog.known[third] != nil {
		t.Fatalf("deferral reached the catalog or replaced a source omission: %+v", reports)
	}
}

func TestRunWithALimitWithdrawsNothingByAbsence(t *testing.T) {
	absent, ineligible := xunta("e01"), osm("relation/1")
	catalog := newCatalog()
	catalog.seed(absent, 1)
	catalog.seed(ineligible, 1)
	syncer := catalog.syncer()
	syncer.Limit = NewAdmissionLimit(10)
	reports := syncer.Run(context.Background(), []Capture{
		{Scope: xuntaScope(), Complete: true, Withdrawals: []WithdrawalEvidence{{Identity: absent, PublicRevision: 1, Cause: ConfirmedAbsent}}},
		{Scope: osmScope(), Withdrawals: []WithdrawalEvidence{{Identity: ineligible, PublicRevision: 1, Cause: ConfirmedIneligible}}},
	})
	assertOutcomes(t, reports[0], Omitted)
	assertOutcomes(t, reports[1], Withdrawn)
	if !errors.Is(reports[0].Records[0].Omission, ErrAbsenceDisabled) || catalog.known[absent].Withdrawn {
		t.Fatalf("limited run withdrew by absence: %+v", reports[0])
	}
	for _, report := range reports {
		if !report.AbsenceDisabled {
			t.Fatalf("report does not say absence withdrawals are disabled: %+v", report)
		}
	}
	if report := catalog.syncer().Run(context.Background(), nil); len(report) != 0 {
		t.Fatalf("unexpected reports: %+v", report)
	}
}
