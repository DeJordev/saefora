//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

func TestRouteCatalogSyncedDuplicatePrefersTheMatchingPublicRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	const slot = 34
	public := f.importApproved(t, slot)
	f.publishFirst(t, public)
	// The matching draft is exact, while the public track is roughly eight metres away.
	raw := []byte(strings.Replace(string(reviewInteriorGPX(slot)), `lon="-7.950000"`, `lon="-7.950100"`, 1))
	private := f.importReady(t, raw)
	record := syncedDuplicateRecord(t, raw)

	conflict := f.syncedDuplicate(t, f.synced(nil), record)
	if conflict.RouteID != public || conflict.MatchKind != duplicates.MatchKindLikely || !conflict.IsPublished {
		t.Fatalf("conflict = %+v, want likely match against public route %s", conflict, public)
	}
	assertPublicRevisionNumber(t, f.pool, public, 1)
	assertStillPrivate(t, f.pool, private.RouteID)

	if _, err := f.publisher(reviewTime).Withdraw(ctx, withdrawal(public, 1)); err != nil {
		t.Fatal(err)
	}
	conflict = f.syncedDuplicate(t, f.synced(nil), record)
	if conflict.RouteID != private.RouteID || conflict.MatchKind != duplicates.MatchKindExact || conflict.IsPublished {
		t.Fatalf("conflict = %+v, want exact match against private route %s", conflict, private.RouteID)
	}
}

func TestRouteCatalogSyncedDuplicateDoesNotPrioritizeAnExpiredPublication(t *testing.T) {
	f := newStagingFixture(t)
	const slot = 34
	expires := reviewTime.Add(2 * time.Hour)
	routeID := f.publishExpiring(t, slot, expires)
	record := syncedDuplicateRecord(t, expiryTrackGPX(slot))
	uc := syncedroute.NewUseCase(f.store, nil, nil, func() time.Time { return expires })

	conflict := f.syncedDuplicate(t, uc, record)
	if conflict.RouteID != routeID || conflict.MatchKind != duplicates.MatchKindExact || conflict.IsPublished {
		t.Fatalf("conflict = %+v, want historical exact match with expired route %s", conflict, routeID)
	}
}

func TestRouteCatalogSyncedDuplicate_OnlyTheCurrentPublicRevisionHasPriority(t *testing.T) {
	f := newStagingFixture(t)
	original := syncedRecord(5)
	routeID := f.admitPublished(t, original).RouteID
	record := original
	record.Identity.Key = "9999/e09"

	f.admitPublished(t, syncedChange(original, "ef"))
	conflict := f.syncedDuplicate(t, f.synced(nil), record)
	if conflict.RouteID != routeID || conflict.MatchKind != duplicates.MatchKindLikely || !conflict.IsPublished ||
		!slices.Equal(conflict.MatchedRevisionNumbers, []int{2}) {
		t.Fatalf("conflict = %+v, want only the likely match with public revision 2 of %s", conflict, routeID)
	}

	// The current public track leaves the area, so only history matches.
	distant := syncedChange(original, "12")
	for i := range distant.Track {
		distant.Track[i].Latitude += 0.01
	}
	f.admitPublished(t, distant)
	conflict = f.syncedDuplicate(t, f.synced(nil), record)
	if conflict.RouteID != routeID || conflict.MatchKind != duplicates.MatchKindExact || conflict.IsPublished ||
		!slices.Equal(conflict.MatchedRevisionNumbers, []int{1, 2}) {
		t.Fatalf("conflict = %+v, want the historical exact match with revisions 1 and 2 of %s", conflict, routeID)
	}
}

func TestRouteCatalogSyncedDuplicate_TheEditorialSearchKeepsEveryMatchingRevision(t *testing.T) {
	f := newStagingFixture(t)
	original := syncedRecord(5)
	routeID := f.admitPublished(t, original).RouteID
	f.admitPublished(t, syncedChange(original, "ef"))
	vertices := make([]string, len(original.Track))
	for i, c := range original.Track {
		vertices[i] = fmt.Sprintf("%v %v", c.Longitude, c.Latitude)
	}
	draft, _ := insertDraftWithWKT(t, f.pool, "SRID=4326;LINESTRING("+strings.Join(vertices, ", ")+")", "Borrador editorial", 280)
	t.Cleanup(func() { deleteRouteAndRevisions(t, f.pool, draft) })

	got, err := f.store.FindCandidates(context.Background(), draft, 1)
	if err != nil || len(got) != 1 || got[0].RouteID != routeID || got[0].MatchKind != duplicates.MatchKindExact ||
		!got[0].IsPublished || !slices.Equal(got[0].MatchedRevisionNumbers, []int{1, 2}) {
		t.Fatalf("editorial candidates = %+v, %v, want the exact match with revisions 1 and 2 of %s", got, err, routeID)
	}
}

func TestRouteCatalogSyncedDuplicate_IgnoresAClosedRevisionThatWasNeverPublic(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	original := syncedRecord(5)
	closed := f.admit(t, original)
	stager := staging.NewUseCase(f.store, f.registry, func() time.Time { return reviewTime })
	if _, err := stager.CloseSynced(ctx, staging.CancelInput{
		RouteID: closed.RouteID, RevisionNumber: 1, Actor: "sync:xunta", Reason: "source discarded the unpublished revision",
	}); err != nil {
		t.Fatalf("close never-public revision: %v", err)
	}
	record := original
	record.Identity.Key = "9999/e09"

	other, err := f.synced(nil).Admit(ctx, record)
	if err != nil {
		t.Fatalf("admission over a closed never-public revision: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, f.pool, other.RouteID) })

	got, err := f.store.FindCandidates(ctx, other.RouteID, 1)
	if err != nil || len(got) != 1 || got[0].RouteID != closed.RouteID || got[0].MatchKind != duplicates.MatchKindExact || got[0].IsPublished {
		t.Fatalf("editorial candidates = %+v, %v, want the closed revision of %s", got, err, closed.RouteID)
	}
}

func TestRouteCatalogSyncedDuplicate_ACancelledManualRevisionStillBlocks(t *testing.T) {
	f := newStagingFixture(t)
	const slot = 34
	manual := f.importApproved(t, slot)
	if _, err := f.useCase(reviewTime).Cancel(context.Background(), cancelRevision(manual, 1)); err != nil {
		t.Fatalf("cancel manual revision: %v", err)
	}

	conflict := f.syncedDuplicate(t, f.synced(nil), syncedDuplicateRecord(t, reviewInteriorGPX(slot)))
	if conflict.RouteID != manual || conflict.MatchKind != duplicates.MatchKindExact || conflict.IsPublished {
		t.Fatalf("conflict = %+v, want the exact match with cancelled manual route %s", conflict, manual)
	}
}

func TestRouteCatalogSyncedDuplicate_ARouteWithdrawnOnlyByItsSourceDoesNotBlock(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	original := syncedRecord(5)
	withdrawn := f.admitPublished(t, original).RouteID
	if _, err := f.publisher(reviewTime).WithdrawSource(ctx, publication.WithdrawInput{
		RouteID: withdrawn, RevisionNumber: 1, Actor: "sync:xunta", Reason: "confirmed_absent",
	}); err != nil {
		t.Fatalf("withdraw source route: %v", err)
	}
	recreated := original
	recreated.Identity.Key = "9999/e09"

	adm := f.admitPublished(t, recreated)
	if adm.RouteID == withdrawn {
		t.Fatalf("recreated identity reused withdrawn route %s", withdrawn)
	}
	assertPublicRevisionNumber(t, f.pool, adm.RouteID, 1)
	assertSyncedRevisions(t, f, withdrawn, 1)
	if n := f.countRows(t, `SELECT count(*) FROM route_source_identities WHERE route_id = $1 AND source_key = $2`,
		withdrawn, original.Identity.Key); n != 1 {
		t.Fatalf("withdrawn route keeps %d source identities, want its original one", n)
	}
	if n := f.countRows(t, `SELECT count(*) FROM routes WHERE id = $1 AND withdrawn_at IS NOT NULL`, withdrawn); n != 1 {
		t.Fatalf("withdrawn route state changed")
	}
}

func TestRouteCatalogSyncedDuplicate_ARevisionAdmittedAfterASourceWithdrawalStillBlocks(t *testing.T) {
	f := newStagingFixture(t)
	original := syncedRecord(5)
	routeID := f.admitPublished(t, original).RouteID
	if _, err := f.publisher(reviewTime).WithdrawSource(context.Background(), publication.WithdrawInput{
		RouteID: routeID, RevisionNumber: 1, Actor: "sync:xunta", Reason: "confirmed_absent",
	}); err != nil {
		t.Fatalf("withdraw source route: %v", err)
	}
	assertReadmitted(t, f, syncedChange(original, "ef"), routeID, 2, 2)
	record := original
	record.Identity.Key = "9999/e09"

	conflict := f.syncedDuplicate(t, f.synced(nil), record)
	if conflict.RouteID != routeID || !slices.Equal(conflict.MatchedRevisionNumbers, []int{2}) {
		t.Fatalf("conflict = %+v, want only the readmitted revision 2 of %s", conflict, routeID)
	}
}

func TestRouteCatalogSyncedDuplicate_AManuallyWithdrawnSyncedRouteStillBlocks(t *testing.T) {
	f := newStagingFixture(t)
	original := syncedRecord(5)
	routeID := f.admitPublished(t, original).RouteID
	if _, err := f.publisher(reviewTime).Withdraw(context.Background(), withdrawal(routeID, 1)); err != nil {
		t.Fatalf("withdraw route manually: %v", err)
	}
	record := original
	record.Identity.Key = "9999/e09"

	conflict := f.syncedDuplicate(t, f.synced(nil), record)
	if conflict.RouteID != routeID || conflict.MatchKind != duplicates.MatchKindExact || conflict.IsPublished {
		t.Fatalf("conflict = %+v, want the exact match with manually withdrawn route %s", conflict, routeID)
	}
}

func TestRouteCatalogSyncedDuplicate_TheEditorialSearchStillSeesASourceWithdrawnRoute(t *testing.T) {
	f := newStagingFixture(t)
	original := syncedRecord(5)
	routeID := f.admitPublished(t, original).RouteID
	if _, err := f.publisher(reviewTime).WithdrawSource(context.Background(), publication.WithdrawInput{
		RouteID: routeID, RevisionNumber: 1, Actor: "sync:xunta", Reason: "confirmed_absent",
	}); err != nil {
		t.Fatalf("withdraw source route: %v", err)
	}
	vertices := make([]string, len(original.Track))
	for i, c := range original.Track {
		vertices[i] = fmt.Sprintf("%v %v", c.Longitude, c.Latitude)
	}
	draft, _ := insertDraftWithWKT(t, f.pool, "SRID=4326;LINESTRING("+strings.Join(vertices, ", ")+")", "Borrador editorial", 280)
	t.Cleanup(func() { deleteRouteAndRevisions(t, f.pool, draft) })

	got, err := f.store.FindCandidates(context.Background(), draft, 1)
	if err != nil || len(got) != 1 || got[0].RouteID != routeID || got[0].MatchKind != duplicates.MatchKindExact {
		t.Fatalf("editorial candidates = %+v, %v, want the exact match with source-withdrawn route %s", got, err, routeID)
	}
}

func syncedDuplicateRecord(t *testing.T, raw []byte) syncedroute.Record {
	t.Helper()
	track, err := gpx.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	record := syncedRecord(9)
	for i, p := range track.Points {
		record.Track[i] = routecatalog.Coordinate{Latitude: p.Latitude, Longitude: p.Longitude}
	}
	return record
}

func (f stagingFixture) syncedDuplicate(t *testing.T, uc *syncedroute.UseCase, record syncedroute.Record) *duplicates.Candidate {
	t.Helper()
	adm, err := uc.Admit(context.Background(), record)
	if err == nil {
		t.Cleanup(func() { deleteRouteAndRevisions(t, f.pool, adm.RouteID) })
	}
	var omission *syncedroute.OmissionError
	if !errors.As(err, &omission) || omission.Reason != syncedroute.ReasonDuplicate || omission.Conflict == nil {
		t.Fatalf("admission = %+v, %v, want duplicate conflict", adm, err)
	}
	if n := f.countRows(t, `SELECT count(*) FROM route_revisions WHERE source = $1`, record.Identity.String()); n != 0 {
		t.Fatalf("omission left %d revisions", n)
	}
	if n := f.countRows(t, `SELECT count(*) FROM route_source_identities WHERE provider = $1 AND source_key = $2`, record.Identity.Provider, record.Identity.Key); n != 0 {
		t.Fatalf("omission left %d identities", n)
	}
	return omission.Conflict
}
