//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
)

// TestRouteSourcingLimit_BoundsNewRoutesAcrossDatasets runs two Xunta
// datasets through the real catalog with an admission limit of three: the
// earlier dataset publishes two stages, the later dataset's copy of a
// published stage is a duplicate that consumes nothing, its next new stage
// spends the limit and the last one is deferred without reaching the
// catalog. A limited run withdraws nothing by absence, and a later limited
// run admits the deferred stage.
func TestRouteSourcingLimit_BoundsNewRoutesAcrossDatasets(t *testing.T) {
	f := newStagingFixture(t)
	first, second := datasetRecord("9998", "e01", 7), datasetRecord("9998", "e02", 8)
	copied, third, deferred := datasetRecord("9999", "e01", 7), datasetRecord("9999", "e02", 9), datasetRecord("9999", "e03", 5)
	for _, record := range []syncedroute.Record{first, second, copied, third, deferred} {
		f.cleanCapturedRoute(t, record.Identity)
	}
	limited := f.routeSynchronizer(nil)
	limited.Limit = routesourcing.NewAdmissionLimit(3)

	reports := limited.Run(context.Background(), []routesourcing.Capture{
		datasetCapture("9999", copied, third, deferred), datasetCapture("9998", first, second),
	})

	if len(reports) != 2 || reports[0].Scope.Dataset != "9998" || !reports[0].AbsenceDisabled {
		t.Fatalf("reports = %+v, want 9998 first with absence disabled", reports)
	}
	assertCaptureOutcome(t, reports[0].Records[0], first.Identity, routesourcing.Added, nil)
	assertCaptureOutcome(t, reports[0].Records[1], second.Identity, routesourcing.Added, nil)
	assertDuplicateOf(t, reports[1].Records[0], copied.Identity, reports[0].Records[0].RouteID)
	assertCaptureOutcome(t, reports[1].Records[1], third.Identity, routesourcing.Added, nil)
	assertCaptureOutcome(t, reports[1].Records[2], deferred.Identity, routesourcing.Omitted, nil)
	if !errors.Is(reports[1].Records[2].Omission, routesourcing.ErrDeferredNewRoute) {
		t.Fatalf("deferred omission = %v", reports[1].Records[2].Omission)
	}
	assertNotStored(t, f, copied.Identity, deferred.Identity)

	assertLimitedAbsenceKeepsRoute(t, f, first, reports[0].Records[0])

	next := f.routeSynchronizer(nil)
	next.Limit = routesourcing.NewAdmissionLimit(1)
	again := next.Run(context.Background(), []routesourcing.Capture{datasetCapture("9998", first, second), datasetCapture("9999", third, deferred)})
	assertCaptureOutcome(t, again[0].Records[0], first.Identity, routesourcing.Unchanged, nil)
	assertCaptureOutcome(t, again[0].Records[1], second.Identity, routesourcing.Unchanged, nil)
	assertCaptureOutcome(t, again[1].Records[0], third.Identity, routesourcing.Unchanged, nil)
	assertCaptureOutcome(t, again[1].Records[1], deferred.Identity, routesourcing.Added, nil)
}

func assertDuplicateOf(t *testing.T, got routesourcing.RecordResult, id syncedroute.Identity, winner uuid.UUID) {
	t.Helper()
	assertCaptureOutcome(t, got, id, routesourcing.Omitted, nil)
	var omission *syncedroute.OmissionError
	if !errors.As(got.Omission, &omission) || omission.Reason != syncedroute.ReasonDuplicate ||
		omission.Conflict == nil || omission.Conflict.RouteID != winner {
		t.Fatalf("omission = %+v, want a duplicate of %v", got.Omission, winner)
	}
}

func assertNotStored(t *testing.T, f stagingFixture, ids ...syncedroute.Identity) {
	t.Helper()
	for _, id := range ids {
		if known, err := f.store.FindRoute(context.Background(), id); err != nil || known != nil {
			t.Fatalf("%s reached the catalog: %+v, %v", id, known, err)
		}
	}
}

// assertLimitedAbsenceKeepsRoute offers complete absence evidence to a
// limited run: it is reported and the route stays public.
func assertLimitedAbsenceKeepsRoute(t *testing.T, f stagingFixture, record syncedroute.Record, added routesourcing.RecordResult) {
	t.Helper()
	syncer := f.routeSynchronizer(nil)
	syncer.Limit = routesourcing.NewAdmissionLimit(1)
	absence := routesourcing.Capture{Scope: routesourcing.Scope{Provider: syncedroute.ProviderXunta, Dataset: "9998"}, Complete: true,
		Withdrawals: []routesourcing.WithdrawalEvidence{{Identity: record.Identity, PublicRevision: 1, Cause: routesourcing.ConfirmedAbsent}}}
	got := requireCaptureOutcome(t, runRouteCapture(t, syncer, absence), record.Identity, routesourcing.Omitted, nil)
	if !errors.Is(got.Omission, routesourcing.ErrAbsenceDisabled) {
		t.Fatalf("absence omission = %v", got.Omission)
	}
	assertCaptureVisible(t, f, added.RouteID, 1)
}

// datasetRecord is synthetic stage slot under another dataset identity.
func datasetRecord(dataset, stage string, slot int) syncedroute.Record {
	record := syncedRecord(slot)
	record.Identity.Key = dataset + "/" + stage
	return record
}

func datasetCapture(dataset string, records ...syncedroute.Record) routesourcing.Capture {
	capture := routesourcing.Capture{Scope: routesourcing.Scope{Provider: syncedroute.ProviderXunta, Dataset: dataset}, Complete: true}
	for _, record := range records {
		capture.Records = append(capture.Records, routesourcing.CapturedRecord{Record: record})
	}
	return capture
}
