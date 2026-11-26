//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
)

func TestRouteSourcingCapture_DiscardsAnUnpublishedRouteAndReleasesItsTrack(t *testing.T) {
	f := newStagingFixture(t)
	xunta, osm := syncedRecord(6), openStreetMapRecord(6)
	f.cleanCapturedRoute(t, xunta.Identity)
	f.cleanCapturedRoute(t, osm.Identity)
	orphan := f.admitWithPartialTargets(t, xunta)

	gone := routesourcing.Capture{Scope: xuntaCapture(xunta).Scope, Complete: true, Withdrawals: []routesourcing.WithdrawalEvidence{
		{Identity: xunta.Identity, PendingRevision: 1, Cause: routesourcing.ConfirmedAbsent},
	}}
	held := f.routeSynchronizer(refusingRetirement{f.registry})
	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, held, gone), xunta.Identity, routesourcing.Discarded, staging.ErrRetirementPending), orphan, 1)
	assertKeysRegistered(t, f.pool, orphan, 1, 1)
	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, f.routeSynchronizer(nil), gone), xunta.Identity, routesourcing.Discarded, nil), orphan, 1)
	assertStagingClosure(t, f.pool, orphan, 1, stagingClosure{
		status: "closed", kind: "cancelled", actor: "sync:xunta", retirement: "retired", attempts: 2,
		outcomes: []string{"deactivated", "never_registered", "never_registered"},
	})
	assertKeysInactive(t, f.pool, orphan, 1, len(xunta.Points))
	if rows := withdrawalRows(t, f.pool, orphan); len(rows) != 0 {
		t.Fatalf("discard recorded withdrawal decisions: %+v", rows)
	}
	if n := f.countRows(t, `SELECT count(*) FROM route_sync_blocks WHERE route_id = $1`, orphan); n != 0 {
		t.Fatalf("discard left %d sync blocks", n)
	}

	osmCapture := routesourcing.Capture{Scope: routesourcing.Scope{Provider: syncedroute.ProviderOSM}, Complete: true,
		Records: []routesourcing.CapturedRecord{{Record: osm}}}
	winner := requireCaptureOutcome(t, runRouteCapture(t, f.routeSynchronizer(nil), osmCapture), osm.Identity, routesourcing.Added, nil)
	assertCaptureVisible(t, f, winner.RouteID, 1)

	reappeared := requireCaptureOutcome(t, runRouteCapture(t, f.routeSynchronizer(nil), xuntaCapture(xunta)), xunta.Identity, routesourcing.Omitted, nil)
	assertCaptureDuplicate(t, reappeared, winner.RouteID)
	known, err := f.store.FindRoute(context.Background(), xunta.Identity)
	if err != nil || known == nil || known.RouteID != orphan || known.Latest.Number != 1 || !known.LatestClosed {
		t.Fatalf("reappeared identity = %+v, %v, want closed revision 1 of %s", known, err, orphan)
	}
}

func TestRouteSourcingCapture_SourceWithdrawalClosesTheBlockedReplacement(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	f.cleanCapturedRoute(t, record.Identity)
	syncer := f.routeSynchronizer(nil)
	id := requireCaptureOutcome(t, runRouteCapture(t, syncer, xuntaCapture(record)), record.Identity, routesourcing.Added, nil).RouteID
	changed := syncedChange(record, "ef")
	partial := refusingRegistry{f.registry, staging.SourceReference(id, 2, 1)}
	requireCaptureOutcome(t, runRouteCapture(t, f.routeSynchronizer(partial), xuntaCapture(changed)), record.Identity, routesourcing.Failed, staging.ErrRegistryFailure)
	assertKeysRegistered(t, f.pool, id, 2, 1)

	absence := routesourcing.Capture{Scope: xuntaCapture(record).Scope, Complete: true, Withdrawals: []routesourcing.WithdrawalEvidence{
		{Identity: record.Identity, PublicRevision: 1, Cause: routesourcing.ConfirmedAbsent},
	}}
	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, absence), record.Identity, routesourcing.Withdrawn, nil), id, 1)
	assertCaptureHidden(t, f, id)
	assertStagingClosure(t, f.pool, id, 2, stagingClosure{
		status: "closed", kind: "cancelled", actor: "sync:xunta", retirement: "retired", attempts: 1,
		outcomes: []string{"deactivated", "never_registered", "never_registered"},
	})
	assertKeysInactive(t, f.pool, id, 2, len(changed.Points))

	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, xuntaCapture(changed)), record.Identity, routesourcing.Changed, nil), id, 3)
	assertCaptureVisible(t, f, id, 3)
}

func TestRouteSourcingCapture_SourceWithdrawalClosesAReplacementAdmittedAfterItsRead(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	f.cleanCapturedRoute(t, record.Identity)
	syncer := f.routeSynchronizer(nil)
	id := requireCaptureOutcome(t, runRouteCapture(t, syncer, xuntaCapture(record)), record.Identity, routesourcing.Added, nil).RouteID
	replacement := syncedChange(record, "ef")
	syncer.Inventory = &afterSyncedRouteRead{Store: f.store, afterRead: func() {
		if _, err := f.synced(nil).Admit(ctx, replacement); err != nil {
			t.Fatalf("admit replacement: %v", err)
		}
		stager := staging.NewUseCase(f.store, f.registry, func() time.Time { return reviewTime })
		if _, err := stager.Stage(ctx, staging.StageInput{RouteID: id, RevisionNumber: 2, Origin: routecatalog.OriginSynced}); err != nil {
			t.Fatalf("stage replacement: %v", err)
		}
		assertKeysRegistered(t, f.pool, id, 2, len(replacement.Points))
	}}
	absence := routesourcing.Capture{Scope: xuntaCapture(record).Scope, Complete: true, Withdrawals: []routesourcing.WithdrawalEvidence{
		{Identity: record.Identity, PublicRevision: 1, Cause: routesourcing.ConfirmedAbsent},
	}}

	assertCaptureRevision(t, requireCaptureOutcome(t, runRouteCapture(t, syncer, absence), record.Identity, routesourcing.Withdrawn, nil), id, 1)
	assertStagingClosure(t, f.pool, id, 2, stagingClosure{
		status: "closed", kind: "cancelled", actor: "sync:xunta", retirement: "retired", attempts: 1,
		outcomes: []string{"deactivated", "deactivated", "deactivated"},
	})
	assertKeysInactive(t, f.pool, id, 2, len(replacement.Points))
}

func TestRouteSourcingCapture_RejectsDiscardSupersededAfterItsRead(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	f.cleanCapturedRoute(t, record.Identity)
	id := f.admitWithPartialTargets(t, record)
	store := &afterSyncedRouteRead{Store: f.store, afterRead: func() {
		replacement, err := f.synced(refusingRetirement{f.registry}).Admit(context.Background(), syncedChange(record, "ef"))
		if replacement.RouteID != id || replacement.RevisionNumber != 2 || !errors.Is(err, staging.ErrRetirementPending) {
			t.Fatalf("admit replacement = %+v, %v, want saved revision 2 with pending cleanup", replacement, err)
		}
	}}
	now := func() time.Time { return reviewTime }
	syncer := f.routeSynchronizer(nil)
	syncer.Admissions = syncedroute.NewUseCase(store, staging.NewUseCase(f.store, f.registry, now), f.publisher(reviewTime), now)
	absence := routesourcing.Capture{Scope: xuntaCapture(record).Scope, Complete: true, Withdrawals: []routesourcing.WithdrawalEvidence{
		{Identity: record.Identity, PendingRevision: 1, Cause: routesourcing.ConfirmedAbsent},
	}}

	requireCaptureOutcome(t, runRouteCapture(t, syncer, absence), record.Identity, routesourcing.Failed, publication.ErrConflict)
	assertKeysRegistered(t, f.pool, id, 1, 1)
}

// afterSyncedRouteRead lets an admission commit between the observed state and
// the command that uses it, without depending on goroutine timing.
type afterSyncedRouteRead struct {
	syncedroute.Store
	afterRead func()
}

func (s *afterSyncedRouteRead) FindRoute(ctx context.Context, id syncedroute.Identity) (*syncedroute.KnownRoute, error) {
	known, err := s.Store.FindRoute(ctx, id)
	if s.afterRead != nil {
		afterRead := s.afterRead
		s.afterRead = nil
		afterRead()
	}
	return known, err
}

// admitWithPartialTargets leaves the first revision of record admitted and
// never public, with one forecast reference registered.
func (f stagingFixture) admitWithPartialTargets(t *testing.T, record syncedroute.Record) uuid.UUID {
	t.Helper()
	adm, err := f.synced(nil).Admit(context.Background(), record)
	if err != nil {
		t.Fatalf("admit synced record: %v", err)
	}
	partial := refusingRegistry{f.registry, staging.SourceReference(adm.RouteID, 1, 1)}
	requireCaptureOutcome(t, runRouteCapture(t, f.routeSynchronizer(partial), xuntaCapture(record)), record.Identity, routesourcing.Failed, staging.ErrRegistryFailure)
	assertKeysRegistered(t, f.pool, adm.RouteID, 1, 1)
	return adm.RouteID
}
