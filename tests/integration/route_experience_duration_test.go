//go:build integration

package integration_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

func TestRouteExperienceDuration_IncludesTheEditorialMaximum(t *testing.T) {
	f := newStagingFixture(t)
	ids := map[int]uuid.UUID{}
	for i, minutes := range []int{239, 240, 241, 721} {
		ids[minutes] = f.publishLasting(t, bandTrack(i), durationBoundaryBand, minutes)
	}
	lister := listerAt(f, time.Now())
	area := bandArea(durationBoundaryBand)

	for _, tc := range []struct {
		name    string
		maximum *int
		want    []int
	}{
		{"no maximum", nil, []int{239, 240, 241, 721}},
		{"inclusive 240", ptr(240), []int{239, 240}},
		{"one minute", ptr(1), nil},
		{"largest maximum", ptr(math.MaxInt32), []int{239, 240, 241, 721}},
	} {
		want := make([]uuid.UUID, len(tc.want))
		for i, minutes := range tc.want {
			want[i] = ids[minutes]
		}
		page, err := lister.List(context.Background(), publicroute.ListRequest{Area: area, MaxDurationMinutes: tc.maximum})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := idsOf(page); !slices.Equal(got, sortedIDs(want...)) || page.NextCursor != nil {
			t.Errorf("%s: served %v (cursor %v), want %v and no continuation", tc.name, got, page.NextCursor, sortedIDs(want...))
		}
		for _, item := range page.Items {
			if ids[item.IntendedDurationMinutes] != item.ID {
				t.Errorf("%s: route %s reports %d minutes, not its editorial value", tc.name, item.ID, item.IntendedDurationMinutes)
			}
		}
	}
}

func TestRouteExperienceDuration_IntersectsWithTheTrackArea(t *testing.T) {
	const band = durationAreaBand
	f := newStagingFixture(t)
	// The request area is [-7.300, -7.290] × [42.700, 42.710].
	area := listArea(band, -7.300, 42.700, -7.290, 42.710)
	inside := f.publishLasting(t, segment(-7.298, 42.702, -7.292, 42.708), band, 240)
	touching := f.publishLasting(t, segment(-7.280, 42.703, -7.290, 42.703), band, 120)
	f.publishLasting(t, segment(-7.280, 42.706, -7.290, 42.706), band, 241)
	f.publishLasting(t, segment(-7.270, 42.720, -7.265, 42.725), band, 120)
	lister := listerAt(f, time.Now())

	got := listAll(t, lister, publicroute.ListRequest{Area: area, MaxDurationMinutes: ptr(240)})
	if want := sortedIDs(inside, touching); !slices.Equal(got, want) {
		t.Fatalf("served %v, want only the short routes touching the area %v", got, want)
	}

	empty, err := lister.List(context.Background(), publicroute.ListRequest{Area: area, MaxDurationMinutes: ptr(119)})
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("no match = %+v, %v; want empty items and no continuation", empty, err)
	}
}

// pagingTrack is the i-th of ten tracks laid out in two rows of five.
func pagingTrack(i int) listSegment {
	west, south := -7.320+0.01*float64(i%5), 42.700+0.015*float64(i/5)
	return segment(west, south, west+0.005, south+0.005)
}

// TestRouteExperienceDuration_FiltersBeforePaging alternates short and long
// routes in id order, so a filter applied after the page limit would serve
// short pages or a false continuation.
func TestRouteExperienceDuration_FiltersBeforePaging(t *testing.T) {
	const band = durationPagingBand
	f := newStagingFixture(t)
	drafted := make([]uuid.UUID, 10)
	for i := range drafted {
		drafted[i] = f.importListDraft(t, pagingTrack(i), band)
	}
	var short []uuid.UUID
	for i, id := range sortedIDs(drafted...) {
		minutes := 240
		if i%2 == 0 {
			minutes = 241
		} else {
			short = append(short, id)
		}
		f.publishEdited(t, id, drafts.EditInput{IntendedDurationMinutes: drafts.Set(minutes)})
	}
	lister := listerAt(f, time.Now())

	request := publicroute.ListRequest{Limit: ptr(2), Area: bandArea(band), MaxDurationMinutes: ptr(240)}
	got, sizes := listPages(t, lister, request)
	if !slices.Equal(got, short) || !slices.Equal(sizes, []int{2, 2, 1}) {
		t.Fatalf("served %v in pages %v, want %v in pages [2 2 1]", got, sizes, short)
	}
	first, err := lister.List(context.Background(), request)
	if err != nil || first.NextCursor == nil {
		t.Fatalf("first page = %+v, %v; want a continuation", first, err)
	}
	assertChangedFiltersRejectCursor(t, lister, request, *first.NextCursor)
	request.Cursor = first.NextCursor
	assertContinues(t, lister, "same filter", request, short[2:4])
	legacy := legacyListCursor(short[1], 2, *request.Area)
	unrestricted := publicroute.ListRequest{Limit: request.Limit, Area: request.Area, Cursor: &legacy}
	assertContinues(t, lister, "unrestricted legacy cursor", unrestricted, sortedIDs(drafted...)[4:6])
}

// assertChangedFiltersRejectCursor continues cursor, issued for request, with
// each changed filter, which must fail as an invalid request.
func assertChangedFiltersRejectCursor(t *testing.T, lister *publicroute.ListUseCase, request publicroute.ListRequest, cursor string) {
	t.Helper()
	other := *request.Area
	other.North += 0.001
	legacy := legacyListCursor(uuid.Nil, *request.Limit, *request.Area)
	for name, changed := range map[string]publicroute.ListRequest{
		"removed maximum":            {Limit: request.Limit, Area: request.Area, Cursor: &cursor},
		"changed maximum":            {Limit: request.Limit, Area: request.Area, MaxDurationMinutes: ptr(241), Cursor: &cursor},
		"changed area":               {Limit: request.Limit, Area: &other, MaxDurationMinutes: request.MaxDurationMinutes, Cursor: &cursor},
		"changed limit":              {Limit: ptr(3), Area: request.Area, MaxDurationMinutes: request.MaxDurationMinutes, Cursor: &cursor},
		"maximum on a legacy cursor": {Limit: request.Limit, Area: request.Area, MaxDurationMinutes: request.MaxDurationMinutes, Cursor: &legacy},
	} {
		if _, err := lister.List(context.Background(), changed); !errors.Is(err, publicroute.ErrInvalidRequest) {
			t.Errorf("%s: err = %v, want ErrInvalidRequest", name, err)
		}
	}
	first, err := lister.List(context.Background(), publicroute.ListRequest{Limit: request.Limit, Area: request.Area})
	if err != nil || first.NextCursor == nil {
		t.Fatalf("unrestricted first page = %+v, %v; want a continuation", first, err)
	}
	added := publicroute.ListRequest{Limit: request.Limit, Area: request.Area, MaxDurationMinutes: ptr(240), Cursor: first.NextCursor}
	if _, err := lister.List(context.Background(), added); !errors.Is(err, publicroute.ErrInvalidRequest) {
		t.Errorf("added maximum: err = %v, want ErrInvalidRequest", err)
	}
}

func assertContinues(t *testing.T, lister *publicroute.ListUseCase, name string, request publicroute.ListRequest, want []uuid.UUID) {
	t.Helper()
	page, err := lister.List(context.Background(), request)
	if err != nil || !slices.Equal(idsOf(page), want) {
		t.Fatalf("%s: served %v, %v; want %v", name, idsOf(page), err, want)
	}
}

func TestRouteExperienceDuration_RechecksCurrentRoutesBetweenPages(t *testing.T) {
	const band = durationChangesBand
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	ids := f.publishChangingRoutes(t, expires)
	request := publicroute.ListRequest{Limit: ptr(2), Area: bandArea(band), MaxDurationMinutes: ptr(240)}
	first, err := listerAt(f, expires.Add(-time.Microsecond)).List(ctx, request)
	if err != nil || first.NextCursor == nil || !slices.Equal(idsOf(first), ids[:2]) {
		t.Fatalf("first page = %+v, %v; want ids[0:2] and a continuation", first, err)
	}

	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(ids[2], 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	f.replaceDuration(t, ids[3], 241)
	f.replaceDuration(t, ids[5], 240)

	request.Cursor = first.NextCursor
	second, err := listerAt(f, expires).List(ctx, request)
	if err != nil || !slices.Equal(durationsOf(second), []int{240}) || !slices.Equal(idsOf(second), ids[5:]) || second.NextCursor != nil {
		t.Fatalf("second page = %+v, %v; want only the shortened %s at 240 minutes", second, err, ids[5])
	}
}

// publishChangingRoutes publishes six routes in ascending id order: four of
// 200 minutes, a fifth of 200 minutes whose permission ends at expires and a
// sixth of 300 minutes.
func (f stagingFixture) publishChangingRoutes(t *testing.T, expires time.Time) []uuid.UUID {
	t.Helper()
	drafted := make([]uuid.UUID, 6)
	for i := range drafted {
		drafted[i] = f.importListDraft(t, bandTrack(i), durationChangesBand)
	}
	ids := sortedIDs(drafted...)
	for _, id := range ids[:4] {
		f.publishEdited(t, id, drafts.EditInput{IntendedDurationMinutes: drafts.Set(200)})
	}
	f.publishEdited(t, ids[4], drafts.EditInput{IntendedDurationMinutes: drafts.Set(200), PermissionExpiresAt: drafts.Set(expires)})
	f.publishEdited(t, ids[5], drafts.EditInput{IntendedDurationMinutes: drafts.Set(300)})
	return ids
}

func TestRouteExperienceDuration_ReportsCancellationWithoutAPage(t *testing.T) {
	f := newStagingFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	page, err := listerAt(f, time.Now()).List(ctx, publicroute.ListRequest{MaxDurationMinutes: ptr(240)})
	if !errors.Is(err, publicroute.ErrStorageFailure) || !errors.Is(err, context.Canceled) || page.Items != nil || page.NextCursor != nil {
		t.Fatalf("cancelled list = %+v, %v; want no page and a recognizable cancellation", page, err)
	}
}

func idsOf(page publicroute.Page) []uuid.UUID {
	ids := make([]uuid.UUID, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.ID
	}
	return ids
}
