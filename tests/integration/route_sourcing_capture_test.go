//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
)

func TestRouteSourcingCapture_ReplaysAndRetriesAReplacement(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	capture := xuntaCapture(record)
	f.cleanCapturedRoute(t, record.Identity)
	syncer := f.routeSynchronizer(nil)

	id := requireCaptureOutcome(t, runRouteCapture(t, syncer, capture), record.Identity, routesourcing.Added, nil).RouteID
	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, capture), record.Identity, routesourcing.Unchanged, nil), id, 1)
	assertSyncedRevisions(t, f, id, 1)

	changed := syncedChange(record, "ef")
	replacement := xuntaCapture(changed)
	partial := refusingRegistry{f.registry, staging.SourceReference(id, 2, 1)}
	failed := requireCaptureOutcome(t, runRouteCapture(t, f.routeSynchronizer(partial), replacement), record.Identity, routesourcing.Failed, staging.ErrRegistryFailure)
	assertCaptureRevision(t, failed, id, 2)
	assertSyncedRevisions(t, f, id, 2)
	assertCaptureVisible(t, f, id, 1)
	assertKeysRegistered(t, f.pool, id, 1, len(record.Points))

	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, replacement), record.Identity, routesourcing.Changed, nil), id, 2)
	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, replacement), record.Identity, routesourcing.Unchanged, nil), id, 2)
	assertSyncedRevisions(t, f, id, 2)
	assertCaptureVisible(t, f, id, 2)
	assertKeysInactive(t, f.pool, id, 1, len(record.Points))
	assertKeysRegistered(t, f.pool, id, 2, len(changed.Points))
}

func TestRouteSourcingCapture_RequiresVerifiedAbsenceAndRestoresTheSameRoute(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	capture := xuntaCapture(record)
	f.cleanCapturedRoute(t, record.Identity)
	syncer := f.routeSynchronizer(nil)
	id := requireCaptureOutcome(t, runRouteCapture(t, syncer, capture), record.Identity, routesourcing.Added, nil).RouteID

	absence := routesourcing.Capture{Scope: capture.Scope, Complete: true, Withdrawals: []routesourcing.WithdrawalEvidence{
		{Identity: record.Identity, PublicRevision: 1, Cause: routesourcing.ConfirmedAbsent},
	}}
	assertUnverifiedAbsenceKeepsRoute(t, f, syncer, capture, absence, id)

	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, absence), record.Identity, routesourcing.Withdrawn, nil), id, 1)
	assertCaptureHidden(t, f, id)
	assertKeysInactive(t, f.pool, id, 1, len(record.Points))
	rows := withdrawalRows(t, f.pool, id)
	if len(rows) != 1 || rows[0].actor != "sync:xunta" || rows[0].reason != string(routesourcing.ConfirmedAbsent) {
		t.Fatalf("withdrawals = %+v, want the source decision for confirmed absence", rows)
	}

	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, capture), record.Identity, routesourcing.Changed, nil), id, 2)
	assertSyncedRevisions(t, f, id, 2)
	assertCaptureVisible(t, f, id, 2)
	assertKeysRegistered(t, f.pool, id, 2, len(record.Points))
}

func assertUnverifiedAbsenceKeepsRoute(t *testing.T, f stagingFixture, syncer routesourcing.Synchronizer, present, absence routesourcing.Capture, id uuid.UUID) {
	t.Helper()
	record := present.Records[0].Record
	failure := errors.New("synthetic capture read failed")
	for _, scenario := range []struct {
		name         string
		complete     bool
		captureError error
		records      []routesourcing.CapturedRecord
	}{
		{name: "incomplete inventory"},
		{name: "failed inventory", complete: true, captureError: failure},
		{name: "unreadable record is still present", complete: true, records: []routesourcing.CapturedRecord{{Record: record, Err: failure}}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			attempt := absence
			attempt.Complete, attempt.Err, attempt.Records = scenario.complete, scenario.captureError, scenario.records
			report := runRouteCapture(t, syncer, attempt)
			if report.Complete != (scenario.complete && scenario.captureError == nil) || !errors.Is(report.Err, scenario.captureError) {
				t.Fatalf("scope report = %+v", report)
			}
			results := report.Records
			if len(scenario.records) != 0 {
				if len(results) != 2 {
					t.Fatalf("results = %+v, want the read failure and absence omission", results)
				}
				assertCaptureOutcome(t, results[0], record.Identity, routesourcing.Failed, failure)
				report.Records = results[1:]
			}
			requireCaptureOutcome(t, report, record.Identity, routesourcing.Omitted, nil)
			assertCaptureVisible(t, f, id, 1)
			assertKeysRegistered(t, f.pool, id, 1, len(record.Points))
			if rows := withdrawalRows(t, f.pool, id); len(rows) != 0 {
				t.Fatalf("unverified absence left withdrawal decisions: %+v", rows)
			}
		})
	}
}

func TestRouteSourcingCapture_ManualWithdrawalRequiresAnExplicitLift(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	capture := xuntaCapture(record)
	f.cleanCapturedRoute(t, record.Identity)
	syncer := f.routeSynchronizer(nil)
	id := requireCaptureOutcome(t, runRouteCapture(t, syncer, capture), record.Identity, routesourcing.Added, nil).RouteID

	ctx := context.Background()
	publisher := f.publisher(reviewTime)
	if _, err := publisher.Withdraw(ctx, withdrawal(id, 1)); err != nil {
		t.Fatalf("manual withdrawal: %v", err)
	}
	blocked := requireCaptureOutcome(t, runRouteCapture(t, syncer, capture), record.Identity, routesourcing.Omitted, nil)
	if !errors.Is(blocked.Omission, syncedroute.ErrWithdrawn) {
		t.Fatalf("omission = %v, want withdrawn route", blocked.Omission)
	}
	assertCaptureHidden(t, f, id)
	assertSyncedRevisions(t, f, id, 1)
	assertOriginalWithdrawal(t, f.pool, id, reviewTime)
	assertKeysInactive(t, f.pool, id, 1, len(record.Points))

	if _, err := publisher.LiftSyncBlock(ctx, publication.LiftSyncBlockInput{
		RouteID: id, RevisionNumber: 1, Actor: "editora", Reason: "verified",
	}); err != nil {
		t.Fatalf("lift sync block: %v", err)
	}
	assertCaptureHidden(t, f, id)
	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, capture), record.Identity, routesourcing.Changed, nil), id, 2)
	assertSyncedRevisions(t, f, id, 2)
	assertCaptureVisible(t, f, id, 2)
}

func TestRouteSourcingCapture_PrefersXuntaAndIsolatesAnOperationalFailure(t *testing.T) {
	f := newStagingFixture(t)
	xunta, osm := syncedRecord(6), openStreetMapRecord(6)
	f.cleanCapturedRoute(t, xunta.Identity)
	f.cleanCapturedRoute(t, osm.Identity)

	failure := errors.New("synthetic Xunta capture failed")
	failed := routesourcing.Capture{
		Scope: routesourcing.Scope{Provider: syncedroute.ProviderXunta, Dataset: "0000"}, Complete: true, Err: failure,
	}
	winnerCapture := xuntaCapture(xunta)
	osmCapture := routesourcing.Capture{
		Scope: routesourcing.Scope{Provider: syncedroute.ProviderOSM}, Complete: true,
		Records: []routesourcing.CapturedRecord{{Record: osm}},
	}
	reports := f.routeSynchronizer(nil).Run(context.Background(), []routesourcing.Capture{osmCapture, winnerCapture, failed})
	if len(reports) != 3 || reports[0].Scope != failed.Scope || reports[1].Scope != winnerCapture.Scope || reports[2].Scope != osmCapture.Scope {
		t.Fatalf("expected failed Xunta, complete Xunta, then OSM scope reports, got %+v", reports)
	}
	if !errors.Is(reports[0].Err, failure) || reports[0].Complete {
		t.Fatalf("failed scope report = %+v, want incomplete with error %v", reports[0], failure)
	}
	winner := requireCaptureOutcome(t, reports[1], xunta.Identity, routesourcing.Added, nil)
	duplicate := requireCaptureOutcome(t, reports[2], osm.Identity, routesourcing.Omitted, nil)
	assertCaptureDuplicate(t, duplicate, winner.RouteID)
	assertCaptureVisible(t, f, winner.RouteID, 1)
	if known, err := f.store.FindRoute(context.Background(), osm.Identity); err != nil || known != nil {
		t.Fatalf("omitted OSM identity = %+v, %v, want no stored route", known, err)
	}
}

func assertCaptureDuplicate(t *testing.T, result routesourcing.RecordResult, winner uuid.UUID) {
	t.Helper()
	var omission *syncedroute.OmissionError
	if !errors.As(result.Omission, &omission) || omission.Reason != syncedroute.ReasonDuplicate ||
		omission.Conflict == nil || omission.Conflict.RouteID != winner || !omission.Conflict.IsPublished {
		t.Fatalf("omission = %+v, want conflict with the published Xunta route %s", omission, winner)
	}
}

func (f stagingFixture) routeSynchronizer(registry staging.Registry) routesourcing.Synchronizer {
	return routesourcing.Synchronizer{
		Inventory: f.store, Admissions: f.synced(registry), Withdrawals: f.publisher(reviewTime),
	}
}

func (f stagingFixture) cleanCapturedRoute(t *testing.T, id syncedroute.Identity) {
	t.Helper()
	t.Cleanup(func() {
		known, err := f.store.FindRoute(context.Background(), id)
		if err != nil {
			t.Errorf("find captured route for cleanup: %v", err)
			return
		}
		if known != nil {
			deleteRouteForecastReferences(t, f.pool, known.RouteID)
			deleteRouteAndRevisions(t, f.pool, known.RouteID)
		}
	})
}

func xuntaCapture(record syncedroute.Record) routesourcing.Capture {
	return routesourcing.Capture{Scope: routesourcing.Scope{Provider: syncedroute.ProviderXunta, Dataset: "9999"},
		Complete: true, Records: []routesourcing.CapturedRecord{{Record: record}},
	}
}

func runRouteCapture(t *testing.T, syncer routesourcing.Synchronizer, capture routesourcing.Capture) routesourcing.ScopeReport {
	t.Helper()
	reports := syncer.Run(context.Background(), []routesourcing.Capture{capture})
	if len(reports) != 1 || reports[0].Scope != capture.Scope {
		t.Fatalf("scope reports = %+v, want one for %+v", reports, capture.Scope)
	}
	return reports[0]
}

func requireCaptureOutcome(t *testing.T, report routesourcing.ScopeReport, id syncedroute.Identity, want routesourcing.Outcome, failure error) routesourcing.RecordResult {
	t.Helper()
	if len(report.Records) != 1 {
		t.Fatalf("scope report = %+v, want one result", report)
	}
	got := report.Records[0]
	assertCaptureOutcome(t, got, id, want, failure)
	return got
}

func assertCaptureOutcome(t *testing.T, got routesourcing.RecordResult, id syncedroute.Identity, want routesourcing.Outcome, failure error) {
	t.Helper()
	if got.Identity != id || got.Outcome != want || !errors.Is(got.Err, failure) ||
		(got.Omission != nil) != (want == routesourcing.Omitted) {
		t.Fatalf("result = %+v, want %s for %s with error %v", got, want, id, failure)
	}
}

func assertCaptureRevision(t *testing.T, result routesourcing.RecordResult, id uuid.UUID, revision int) {
	t.Helper()
	if id == uuid.Nil || result.RouteID != id || result.Revision != revision {
		t.Fatalf("result = %+v, want revision %d of %s", result, revision, id)
	}
}

// assertCaptureVisible reads the route as the public does: the revision pointer
// alone outlives a withdrawal.
func assertCaptureVisible(t *testing.T, f stagingFixture, id uuid.UUID, revision int) {
	t.Helper()
	assertPublicRevisionNumber(t, f.pool, id, revision)
	if _, err := publicReaderAt(f, reviewTime).Get(context.Background(), id); err != nil {
		t.Fatalf("read public route %s: %v", id, err)
	}
}

func assertCaptureHidden(t *testing.T, f stagingFixture, id uuid.UUID) {
	t.Helper()
	if _, err := publicReaderAt(f, reviewTime).Get(context.Background(), id); !errors.Is(err, publicroute.ErrNotFound) {
		t.Fatalf("read withdrawn route %s: %v, want ErrNotFound", id, err)
	}
}
