//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// syncedChange returns record with its track moved about a metre and the
// digest of that content.
func syncedChange(record syncedroute.Record, digest string) syncedroute.Record {
	moved := make([]routecatalog.Coordinate, len(record.Track))
	for i, c := range record.Track {
		moved[i] = routecatalog.Coordinate{Latitude: c.Latitude + 0.00001, Longitude: c.Longitude}
	}
	record.Track, record.Source.ContentSHA256 = moved, strings.Repeat(digest, 32)
	return record
}

// admitPublished admits record and makes it public.
func (f stagingFixture) admitPublished(t *testing.T, record syncedroute.Record) syncedroute.Admission {
	t.Helper()
	adm := f.admit(t, record)
	if _, err := f.synced(nil).Publish(context.Background(), adm); err != nil {
		t.Fatalf("publish revision %d: %v", adm.RevisionNumber, err)
	}
	return adm
}

// assertReadmitted proves that admitting record returns revision number of
// routeID and leaves the route with revisions stored revisions.
func assertReadmitted(t *testing.T, f stagingFixture, record syncedroute.Record, routeID uuid.UUID, number, revisions int) syncedroute.Admission {
	t.Helper()
	adm, err := f.synced(nil).Admit(context.Background(), record)
	if err != nil || adm.RouteID != routeID || adm.RevisionNumber != number {
		t.Fatalf("readmission = %+v, %v, want revision %d of %s", adm, err, number, routeID)
	}
	assertSyncedRevisions(t, f, routeID, revisions)
	return adm
}

func assertSyncedRevisions(t *testing.T, f stagingFixture, routeID uuid.UUID, want int) {
	t.Helper()
	stored := f.countRows(t, `
		SELECT count(*) FROM route_revisions r
		JOIN route_revision_sources s ON s.route_revision_id = r.id
		JOIN route_revision_decisions d ON d.route_revision_id = r.id AND d.content_digest = s.content_sha256
		WHERE r.route_id = $1 AND r.origin = 'synced' AND r.editorial_state = 'validated' AND d.actor = 'sync:xunta'`, routeID)
	if all := f.countRows(t, `SELECT count(*) FROM route_revisions WHERE route_id = $1`, routeID); all != want || stored != want {
		t.Fatalf("revisions = %d, %d of them complete, want %d", all, stored, want)
	}
}

func TestRouteCatalogSyncedReadmission_EquivalentContentStoresNothing(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	adm := f.admit(t, record)
	later := record
	later.Source.ExtractedAt = record.Source.ExtractedAt.Add(24 * time.Hour)

	assertReadmitted(t, f, later, adm.RouteID, 1, 1)
	published, err := f.synced(nil).Publish(ctx, adm)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	again := assertReadmitted(t, f, later, adm.RouteID, 1, 1)
	repeated, err := f.synced(nil).Publish(ctx, again)
	if err != nil || repeated.Decision.ID != published.Decision.ID {
		t.Fatalf("repeated publish = %+v, %v, want decision %d", repeated, err, published.Decision.ID)
	}
	assertRegisteredOnce(t, f.pool, repeated.Targets)
}

// refusingRegistry refuses to register one reference.
type refusingRegistry struct {
	staging.Registry
	refuse string
}

func (r refusingRegistry) Register(ctx context.Context, capability, reference string, point forecast.Point) (forecast.TargetReference, error) {
	if reference == r.refuse {
		return forecast.TargetReference{}, errors.New("registry unavailable")
	}
	return r.Registry.Register(ctx, capability, reference, point)
}

func TestRouteCatalogSyncedReadmission_ReplacesOnlyOnceEveryTargetIsReady(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	original := syncedRecord(6)
	adm := f.admitPublished(t, original)
	changed := syncedChange(original, "ef")

	replacement := assertReadmitted(t, f, changed, adm.RouteID, 2, 2)
	partial := refusingRegistry{f.registry, staging.SourceReference(adm.RouteID, 2, 1)}
	if _, err := f.synced(partial).Publish(ctx, replacement); !errors.Is(err, staging.ErrRegistryFailure) {
		t.Fatalf("publish with a failing target: %v, want ErrRegistryFailure", err)
	}
	assertPublicRevisionNumber(t, f.pool, adm.RouteID, 1)
	assertKeysRegistered(t, f.pool, adm.RouteID, 1, 3)

	// While the replacement is pending the source may restore the public content.
	assertReadmitted(t, f, original, adm.RouteID, 1, 2)

	resumed, err := f.synced(nil).Publish(ctx, assertReadmitted(t, f, changed, adm.RouteID, 2, 2))
	if err != nil || resumed.Replaced == nil || resumed.Replaced.RevisionNumber != 1 || !resumed.Replaced.Retired {
		t.Fatalf("resumed publish = %+v, %v, want revision 1 replaced and retired", resumed, err)
	}
	assertPublicRevisionNumber(t, f.pool, adm.RouteID, 2)
	assertRegisteredOnce(t, f.pool, resumed.Targets)
	assertKeysInactive(t, f.pool, adm.RouteID, 1, 3)

	assertReadmitted(t, f, original, adm.RouteID, 3, 3)
	assertPublicRevisionNumber(t, f.pool, adm.RouteID, 2)
}

func TestRouteCatalogSyncedReadmission_AnUnsuitableReplacementKeepsThePublicRevision(t *testing.T) {
	f := newStagingFixture(t)
	adm := f.admitPublished(t, syncedRecord(6))
	other := syncedRecord(7)
	f.admit(t, other)
	outside, duplicate := syncedChange(syncedRecord(6), "ef"), syncedChange(syncedRecord(6), "ef")
	for i := range outside.Track {
		outside.Track[i] = routecatalog.Coordinate{Latitude: 40.4168 + 0.0005*float64(i), Longitude: -3.7038}
	}
	duplicate.Track = other.Track
	for name, tc := range map[string]struct {
		record syncedroute.Record
		want   syncedroute.Reason
	}{
		"outside Galicia":        {outside, syncedroute.ReasonOutsideGalicia},
		"track of another route": {duplicate, syncedroute.ReasonDuplicate},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.synced(nil).Admit(context.Background(), tc.record)
			var omission *syncedroute.OmissionError
			if !errors.As(err, &omission) || omission.Reason != tc.want {
				t.Fatalf("Admit: %v, want omission %q", err, tc.want)
			}
			assertSyncedRevisions(t, f, adm.RouteID, 1)
			assertPublicRevisionNumber(t, f.pool, adm.RouteID, 1)
			assertKeysRegistered(t, f.pool, adm.RouteID, 1, 3)
		})
	}
}

func TestRouteCatalogSyncedReadmission_RefusesAWithdrawnRoute(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	adm := f.admitPublished(t, record)
	if _, err := f.publisher(reviewTime).Withdraw(ctx, withdrawal(adm.RouteID, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	for name, rec := range map[string]syncedroute.Record{"same content": record, "changed content": syncedChange(record, "ef")} {
		t.Run(name, func(t *testing.T) {
			if _, err := f.synced(nil).Admit(ctx, rec); !errors.Is(err, syncedroute.ErrWithdrawn) {
				t.Fatalf("Admit: %v, want ErrWithdrawn", err)
			}
			assertSyncedRevisions(t, f, adm.RouteID, 1)
		})
	}
}

// A racing admission that read the identity before this one committed finds
// its revision number taken and stores nothing.
func TestRouteCatalogSyncedReadmission_ALateAdmissionStoresNothing(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	adm := f.admit(t, record)
	late := syncedroute.NewRevision{RouteID: uuid.New(), Number: 1, Record: record, Actor: "sync:xunta", DecidedAt: reviewTime}
	accept := func(syncedroute.Assessment) error { return nil }

	if err := f.store.AdmitRevision(context.Background(), late, accept); !errors.Is(err, syncedroute.ErrIdentityExists) {
		t.Fatalf("second route for the identity: %v, want ErrIdentityExists", err)
	}
	if n := f.countRows(t, `SELECT count(*) FROM routes WHERE id = $1`, late.RouteID); n != 0 {
		t.Fatalf("a refused admission left %d routes", n)
	}

	assertReadmitted(t, f, syncedChange(record, "ef"), adm.RouteID, 2, 2)
	late.RouteID, late.Number = adm.RouteID, 2
	if err := f.store.AdmitRevision(context.Background(), late, accept); err == nil {
		t.Fatal("a second revision 2 was stored")
	}
	assertSyncedRevisions(t, f, adm.RouteID, 2)
}

type refusingRetirement struct{ staging.Registry }

func (refusingRetirement) Deactivate(context.Context, string, string) (forecast.TargetReference, error) {
	return forecast.TargetReference{}, errors.New("retirement unavailable")
}

func TestRouteCatalogSyncedReadmission_SupersedesPartialStaging(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	public := f.admitPublished(t, record)
	pending := f.admit(t, syncedChange(record, "ef"))
	partial := refusingRegistry{f.registry, staging.SourceReference(public.RouteID, 2, 1)}
	if _, err := f.synced(partial).Publish(ctx, pending); !errors.Is(err, staging.ErrRegistryFailure) {
		t.Fatalf("partially stage revision 2: %v", err)
	}

	changed := syncedChange(record, "12")
	replacement, err := f.synced(refusingRetirement{f.registry}).Admit(ctx, changed)
	if !errors.Is(err, staging.ErrRetirementPending) || replacement.RevisionNumber != 3 {
		t.Fatalf("replacement = %+v, %v", replacement, err)
	}
	if _, err := f.synced(nil).Publish(ctx, pending); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("publish superseded admission: %v, want ErrClosed", err)
	}
	assertPublicRevisionNumber(t, f.pool, public.RouteID, 1)
	assertKeysRegistered(t, f.pool, public.RouteID, 1, 3)
	if retried := assertReadmitted(t, f, changed, public.RouteID, 3, 3); retried != replacement {
		t.Fatalf("retry = %+v, want %+v", retried, replacement)
	}
	refs := registryReferences(t, f.pool, staging.SourceReference(public.RouteID, 2, 0))
	if len(refs) != 1 || refs[0].active {
		t.Fatalf("superseded revision references = %+v, want one inactive", refs)
	}
}

func TestRouteCatalogSyncedReadmission_SupersedesAnUnstagedRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	pending := f.admit(t, record)
	replacement := assertReadmitted(t, f, syncedChange(record, "ef"), pending.RouteID, 2, 2)

	if _, err := f.synced(nil).Publish(ctx, pending); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("publish superseded admission: %v, want ErrClosed", err)
	}
	assertStagingClosure(t, f.pool, pending.RouteID, 1, stagingClosure{
		status: "closed", kind: "cancelled", retirement: "retired", actor: "sync:xunta", attempts: 1,
	})
	if _, err := f.synced(nil).Publish(ctx, replacement); err != nil {
		t.Fatalf("publish replacement: %v", err)
	}
	assertPublicRevisionNumber(t, f.pool, pending.RouteID, 2)
}

func TestRouteCatalogSyncedReadmission_AnOmissionKeepsThePendingRevisionOpen(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	pending := f.admit(t, record)
	outside := syncedChange(record, "ef")
	for i := range outside.Track {
		outside.Track[i] = routecatalog.Coordinate{Latitude: 40.4168 + 0.0005*float64(i), Longitude: -3.7038}
	}

	var omission *syncedroute.OmissionError
	if _, err := f.synced(nil).Admit(ctx, outside); !errors.As(err, &omission) {
		t.Fatalf("Admit: %v, want an omission", err)
	}
	if _, err := f.synced(nil).Publish(ctx, pending); err != nil {
		t.Fatalf("publish pending revision after an omission: %v", err)
	}
	assertPublicRevisionNumber(t, f.pool, pending.RouteID, 1)
}

// An admission that did not wait for the staging in flight would close it
// between two registrations and fail it.
func TestRouteCatalogSyncedReadmission_WaitsForInFlightStaging(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	pending := f.admit(t, record)
	blocking := &blockingRegistry{Registry: f.registry, inFlight: make(chan struct{}), release: make(chan struct{})}
	staged, admitted := make(chan error, 1), make(chan error, 1)
	go func() {
		stager := staging.NewUseCase(f.store, blocking, func() time.Time { return reviewTime })
		_, err := stager.Stage(ctx, staging.StageInput{RouteID: pending.RouteID, RevisionNumber: 1, Origin: routecatalog.OriginSynced})
		staged <- err
	}()
	<-blocking.inFlight
	go func() {
		_, err := f.synced(nil).Admit(ctx, syncedChange(record, "ef"))
		admitted <- err
	}()

	waitForBlockedAdvisoryLock(t, f.pool)
	close(blocking.release)

	if err := <-staged; err != nil {
		t.Fatalf("in-flight stage: %v", err)
	}
	if err := <-admitted; err != nil {
		t.Fatalf("queued admission: %v", err)
	}
	assertStagingClosure(t, f.pool, pending.RouteID, 1, stagingClosure{
		status: "closed", kind: "cancelled", retirement: "retired", actor: "sync:xunta", attempts: 1,
		outcomes: []string{"deactivated", "deactivated", "deactivated"},
	})
	assertKeysInactive(t, f.pool, pending.RouteID, 1, 3)
	assertSyncedRevisions(t, f, pending.RouteID, 2)
}
