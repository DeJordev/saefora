//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// The HTTP duration tests own list bands 11 to 14, which no other test
// publishes in, so each area filter sees only its own routes.
const (
	durationHTTPBoundaryBand = 11
	durationHTTPAreaBand     = 12
	durationHTTPPagingBand   = 13
	durationHTTPChangesBand  = 14
)

// durationListBody is a served list page with the fields these tests check.
type durationListBody struct {
	Items []struct {
		ID                      uuid.UUID `json:"id"`
		IntendedDurationMinutes int       `json:"intendedDurationMinutes"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func (b durationListBody) ids() []uuid.UUID {
	ids := make([]uuid.UUID, len(b.Items))
	for i, item := range b.Items {
		ids[i] = item.ID
	}
	return ids
}

// durationQuery returns the query for page size limit over band's area with
// maximum spelled literally; an empty maximum omits the parameter.
func durationQuery(limit, band int, maximum string) string {
	query := listQuery(limit, band)
	if maximum != "" {
		query += "&maxDurationMinutes=" + maximum
	}
	return query
}

// bboxQuery returns the bbox parameter for area, spelled so that it parses
// back to the same numbers.
func bboxQuery(area *publicroute.Area) string {
	return fmt.Sprintf("bbox=%g,%g,%g,%g", area.West, area.South, area.East, area.North)
}

// withCursor appends cursor to query as the continuation parameter.
func withCursor(query, cursor string) string {
	return query + "&cursor=" + url.QueryEscape(cursor)
}

func getRouteList(api http.Handler, query string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	api.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/routes?"+query, nil))
	return response
}

// durationPage serves query and returns its page, checking the 200, no-store
// and the absence of every private or detail-only value.
func durationPage(t *testing.T, api http.Handler, query string) durationListBody {
	t.Helper()
	response := getRouteList(api, query)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list %q = %d %v: %s", query, response.Code, response.Header(), response.Body)
	}
	assertNoPrivateListData(t, response.Body.String())
	var page durationListBody
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if page.Items == nil {
		t.Fatalf("list %q served no items array: %s", query, response.Body)
	}
	return page
}

// durationPages follows every continuation of query and returns the served
// route ids in order and the size of each page.
func durationPages(t *testing.T, api http.Handler, query string) (ids []uuid.UUID, sizes []int) {
	t.Helper()
	page := durationPage(t, api, query)
	for {
		ids = append(ids, page.ids()...)
		sizes = append(sizes, len(page.Items))
		if page.NextCursor == nil {
			return ids, sizes
		}
		page = durationPage(t, api, withCursor(query, *page.NextCursor))
	}
}

// assertGenericListRefusal requires the shared no-store 400, which names
// neither the parameter nor the cause.
func assertGenericListRefusal(t *testing.T, api http.Handler, name, query string) {
	t.Helper()
	response := getRouteList(api, query)
	if response.Code != http.StatusBadRequest || response.Body.String() != "{\"code\":\"invalid_request\"}\n" {
		t.Errorf("%s: response = %d %q, want the generic 400", name, response.Code, response.Body)
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "application/json" {
		t.Errorf("%s: unsafe refusal headers %v", name, response.Header())
	}
}

// legacyQueryCursor spells a version-1 cursor continuing after the route
// after for the unfiltered request of page size limit over band's area.
func legacyQueryCursor(after uuid.UUID, limit, band int) string {
	return legacyListCursor(after, limit, *bandArea(band))
}

// publishHTTPChangingRoutes publishes six routes of band in ascending id
// order: four of 200 minutes, a fifth of 200 minutes whose permission ends at
// expires and a sixth of 300 minutes.
func (f stagingFixture) publishHTTPChangingRoutes(t *testing.T, band int, expires time.Time) []uuid.UUID {
	t.Helper()
	drafted := make([]uuid.UUID, 6)
	for i := range drafted {
		drafted[i] = f.importListDraft(t, bandTrack(i), band)
	}
	ids := sortedIDs(drafted...)
	for i, id := range ids {
		edit := drafts.EditInput{IntendedDurationMinutes: drafts.Set(200)}
		switch i {
		case 4:
			edit.PermissionExpiresAt = drafts.Set(expires)
		case 5:
			edit.IntendedDurationMinutes = drafts.Set(300)
		}
		f.publishEdited(t, id, edit)
	}
	return ids
}
