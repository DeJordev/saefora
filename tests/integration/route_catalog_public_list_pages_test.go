//go:build integration

package integration_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// publishListBand publishes n short parallel tracks in band and returns
// their ids in ascending order.
func (f stagingFixture) publishListBand(t *testing.T, band, n int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, n)
	for i := range ids {
		west := -7.320 + 0.01*float64(i)
		ids[i] = f.publishListTrack(t, segment(west, 42.700, west+0.005, 42.705), band)
	}
	return sortedIDs(ids...)
}

func TestRouteCatalogPublicList_PagesInStableAscendingOrder(t *testing.T) {
	const band = 3
	f := newStagingFixture(t)
	want := f.publishListBand(t, band, 5)
	lister := listerAt(f, time.Now())

	got, sizes := listPages(t, lister, publicroute.ListRequest{Limit: ptrTo(2), Area: bandArea(band)})
	if !slices.Equal(got, want) || !slices.Equal(sizes, []int{2, 2, 1}) {
		t.Fatalf("served %v in pages %v, want %v in pages [2 2 1]", got, sizes, want)
	}

	// Other tests may publish concurrently, so the unfiltered catalogue is
	// checked for order and for each of this test's routes exactly once.
	assertAscendingWith(t, listAll(t, lister, publicroute.ListRequest{Limit: ptrTo(100)}), want)
}

func assertAscendingWith(t *testing.T, all, want []uuid.UUID) {
	t.Helper()
	if !slices.Equal(all, sortedIDs(all...)) || len(slices.Compact(slices.Clone(all))) != len(all) {
		t.Fatalf("unfiltered traversal is not strictly ascending: %v", all)
	}
	for _, id := range want {
		if !slices.Contains(all, id) {
			t.Fatalf("unfiltered traversal omits %s", id)
		}
	}
}

func TestRouteCatalogPublicList_ContinuesAfterChangesBetweenPages(t *testing.T) {
	const band = 4
	f := newStagingFixture(t)
	ctx := context.Background()
	ids := f.publishListBand(t, band, 4)
	request := publicroute.ListRequest{Limit: ptrTo(2), Area: bandArea(band)}

	first, err := listerAt(f, time.Now()).List(ctx, request)
	if err != nil || first.NextCursor == nil || !slices.Equal([]uuid.UUID{first.Items[0].ID, first.Items[1].ID}, ids[:2]) {
		t.Fatalf("first page = %+v, %v; want ids[0:2] and a continuation", first, err)
	}
	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(ids[1], 1)); err != nil {
		t.Fatalf("withdraw the cursor's last route: %v", err)
	}
	f.renameAndReplace(t, ids[2], "Ruta renomeada")

	request.Cursor = first.NextCursor
	second, err := listerAt(f, time.Now()).List(ctx, request)
	if err != nil {
		t.Fatalf("continue after the cursor's route disappeared: %v", err)
	}
	assertRenamedFinalPage(t, second, ids[2], ids[3])
}

func assertRenamedFinalPage(t *testing.T, page publicroute.Page, renamed, last uuid.UUID) {
	t.Helper()
	if len(page.Items) != 2 || page.NextCursor != nil {
		t.Fatalf("second page = %+v, want two items and no continuation", page)
	}
	if page.Items[0].ID != renamed || page.Items[0].Name.GL != "Ruta renomeada" || page.Items[1].ID != last {
		t.Fatalf("second page = %+v, want renamed %s then %s", page.Items, renamed, last)
	}
}

// renameAndReplace derives revision 2 of routeID with a new Galician name,
// approves, stages and publishes it in place of revision 1.
func (f stagingFixture) renameAndReplace(t *testing.T, routeID uuid.UUID, name string) {
	t.Helper()
	if _, err := f.drafts.Edit(context.Background(), drafts.EditInput{RouteID: routeID, RevisionNumber: 1, NameGL: drafts.Set(name)}); err != nil {
		t.Fatalf("derive renamed revision: %v", err)
	}
	f.approve(t, routeID, 2)
	f.stage(t, routeID, 2)
	if _, err := f.publisher(time.Now()).Promote(context.Background(), replacement(routeID, 2, publication.RouteState{PublicRevision: 1})); err != nil {
		t.Fatalf("replace with revision 2: %v", err)
	}
}

func ptrTo[T any](v T) *T { return &v }
