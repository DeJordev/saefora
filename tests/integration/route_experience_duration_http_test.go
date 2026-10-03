//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

// These tests serve GET /api/v1/routes through the production router,
// contract validator and real PostgreSQL provider queries.

func TestRouteExperienceDurationHTTP_IncludesTheEditorialMaximum(t *testing.T) {
	const band = durationHTTPBoundaryBand
	f := newStagingFixture(t)
	now := time.Now()
	api := publicAPI(t, f, &now)
	ids := map[int]uuid.UUID{}
	for i, minutes := range []int{220, 240, 241, 250, 721} {
		ids[minutes] = f.publishLasting(t, bandTrack(i), band, minutes)
	}

	for _, tc := range []struct {
		name, maximum string
		want          []int
	}{
		{"no maximum", "", []int{220, 240, 241, 250, 721}},
		{"inclusive 240", "240", []int{220, 240}},
		{"leading zero", "0240", []int{220, 240}},
		{"one minute matches nothing", "1", nil},
		{"largest maximum", "2147483647", []int{220, 240, 241, 250, 721}},
	} {
		want := make([]uuid.UUID, len(tc.want))
		for i, minutes := range tc.want {
			want[i] = ids[minutes]
		}
		page := durationPage(t, api, durationQuery(20, band, tc.maximum))
		if got := page.ids(); !slices.Equal(got, sortedIDs(want...)) || page.NextCursor != nil {
			t.Errorf("%s: served %v (cursor %v), want %v and no continuation", tc.name, got, page.NextCursor, sortedIDs(want...))
		}
		for _, item := range page.Items {
			if ids[item.IntendedDurationMinutes] != item.ID {
				t.Errorf("%s: route %s reports %d minutes, not its editorial value", tc.name, item.ID, item.IntendedDurationMinutes)
			}
		}
	}
}

func TestRouteExperienceDurationHTTP_IntersectsWithTheTrackArea(t *testing.T) {
	const band = durationHTTPAreaBand
	f := newStagingFixture(t)
	now := time.Now()
	api := publicAPI(t, f, &now)
	// The request area is [-7.300, -7.290] × [42.700, 42.710].
	area := listArea(band, -7.300, 42.700, -7.290, 42.710)
	inside := f.publishLasting(t, segment(-7.298, 42.702, -7.292, 42.708), band, 240)
	touching := f.publishLasting(t, segment(-7.280, 42.703, -7.290, 42.703), band, 120)
	f.publishLasting(t, segment(-7.280, 42.706, -7.290, 42.706), band, 241)
	f.publishLasting(t, segment(-7.270, 42.720, -7.265, 42.725), band, 120)
	query := "limit=1&" + bboxQuery(area) + "&maxDurationMinutes="

	got, sizes := durationPages(t, api, query+"240")
	if want := sortedIDs(inside, touching); !slices.Equal(got, want) || !slices.Equal(sizes, []int{1, 1}) {
		t.Fatalf("served %v in pages %v, want only the short routes touching the area %v in pages [1 1]", got, sizes, want)
	}
	if empty := durationPage(t, api, query+"119"); len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("no match = %+v; want empty items and no continuation", empty)
	}
}

// TestRouteExperienceDurationHTTP_FiltersBeforePaging alternates short and
// long routes in id order, so a filter applied after the page limit would
// serve short pages or a false continuation.
func TestRouteExperienceDurationHTTP_FiltersBeforePaging(t *testing.T) {
	const band = durationHTTPPagingBand
	f := newStagingFixture(t)
	now := time.Now()
	api := publicAPI(t, f, &now)
	drafted := make([]uuid.UUID, 10)
	for i := range drafted {
		drafted[i] = f.importListDraft(t, pagingTrack(i), band)
	}
	all := sortedIDs(drafted...)
	var short []uuid.UUID
	for i, id := range all {
		minutes := 241
		if i%2 == 1 {
			minutes = 240
			short = append(short, id)
		}
		f.publishEdited(t, id, drafts.EditInput{IntendedDurationMinutes: drafts.Set(minutes)})
	}

	filtered := durationQuery(2, band, "240")
	got, sizes := durationPages(t, api, filtered)
	if !slices.Equal(got, short) || !slices.Equal(sizes, []int{2, 2, 1}) {
		t.Fatalf("served %v in pages %v, want %v in pages [2 2 1]", got, sizes, short)
	}
	cursor := *durationPage(t, api, filtered).NextCursor
	for name, query := range map[string]string{
		"same maximum":         withCursor(filtered, cursor),
		"leading-zero maximum": withCursor(durationQuery(2, band, "0240"), cursor),
	} {
		if page := durationPage(t, api, query); !slices.Equal(page.ids(), short[2:4]) {
			t.Errorf("%s: served %v, want %v", name, page.ids(), short[2:4])
		}
	}
	legacy := legacyQueryCursor(short[1], 2, band)
	if page := durationPage(t, api, withCursor(durationQuery(2, band, ""), legacy)); !slices.Equal(page.ids(), all[4:6]) {
		t.Errorf("unfiltered legacy cursor: served %v, want %v", page.ids(), all[4:6])
	}
	assertChangedFiltersRefuseCursor(t, api, band, cursor, legacy)
}

// assertChangedFiltersRefuseCursor continues cursor, issued for page size 2
// with maximum 240 over band, and legacy, issued without a maximum, with each
// changed request, which must receive the generic 400.
func assertChangedFiltersRefuseCursor(t *testing.T, api http.Handler, band int, cursor, legacy string) {
	t.Helper()
	unfiltered := durationPage(t, api, durationQuery(2, band, ""))
	otherArea := bandArea(band)
	otherArea.North += 0.001
	filteredArea := bboxQuery(bandArea(band)) + "&maxDurationMinutes=240"
	for name, query := range map[string]string{
		"removed maximum":            withCursor(durationQuery(2, band, ""), cursor),
		"changed maximum":            withCursor(durationQuery(2, band, "241"), cursor),
		"added maximum":              withCursor(durationQuery(2, band, "240"), *unfiltered.NextCursor),
		"changed limit":              withCursor(durationQuery(3, band, "240"), cursor),
		"default limit":              withCursor(filteredArea, cursor),
		"changed area":               withCursor("limit=2&"+bboxQuery(otherArea)+"&maxDurationMinutes=240", cursor),
		"maximum on a legacy cursor": withCursor(durationQuery(2, band, "240"), legacy),
	} {
		assertGenericListRefusal(t, api, name, query)
	}
}

func TestRouteExperienceDurationHTTP_RechecksCurrentRoutesBetweenPages(t *testing.T) {
	const band = durationHTTPChangesBand
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	now := expires.Add(-time.Microsecond)
	api := publicAPI(t, f, &now)
	ids := f.publishHTTPChangingRoutes(t, band, expires)
	query := durationQuery(2, band, "240")
	first := durationPage(t, api, query)
	if first.NextCursor == nil || !slices.Equal(first.ids(), ids[:2]) {
		t.Fatalf("first page = %+v; want ids[0:2] and a continuation", first)
	}

	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(ids[2], 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	f.replaceDuration(t, ids[3], 241)
	f.replaceDuration(t, ids[5], 240)
	now = expires

	second := durationPage(t, api, withCursor(query, *first.NextCursor))
	if !slices.Equal(second.ids(), ids[5:]) || second.Items[0].IntendedDurationMinutes != 240 || second.NextCursor != nil {
		t.Fatalf("second page = %+v; want only the shortened %s at 240 minutes", second, ids[5])
	}
}

func TestRouteExperienceDurationHTTP_RefusesMalformedMaximumsGenerically(t *testing.T) {
	f := newStagingFixture(t)
	now := time.Now()
	api := publicAPI(t, f, &now)
	for name, value := range map[string]string{
		"empty":            "maxDurationMinutes=",
		"bare":             "maxDurationMinutes",
		"repeated":         "maxDurationMinutes=240&maxDurationMinutes=240",
		"plus sign":        "maxDurationMinutes=%2B240",
		"form space":       "maxDurationMinutes=+240",
		"negative":         "maxDurationMinutes=-1",
		"zero":             "maxDurationMinutes=0",
		"above int32":      "maxDurationMinutes=2147483648",
		"decimal":          "maxDurationMinutes=240.0",
		"exponent":         "maxDurationMinutes=2.4e2",
		"non-ASCII digits": "maxDurationMinutes=%D9%A2%D9%A4%D9%A0",
		"non-numeric":      "maxDurationMinutes=four",
	} {
		assertGenericListRefusal(t, api, name, durationQuery(2, durationHTTPBoundaryBand, "")+"&"+value)
	}
}
