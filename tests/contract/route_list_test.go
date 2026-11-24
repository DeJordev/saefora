package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// brokenListWest is the west edge of the one area routeTable fails to list.
const brokenListWest = -1

// ListPublicRoutes answers the summaries of a synced and a manual route, in
// ascending id order and after query.After, failing for an
// area whose west edge is brokenListWest and answering none for any other
// area that misses the summaries' extent.
func (routeTable) ListPublicRoutes(_ context.Context, query publicroute.ListQuery, _ time.Time) ([]publicroute.SummaryRecord, error) {
	extent := publicroute.Area{West: -8.22, South: 42.60, East: -8.20, North: 42.62}
	if area := query.Area; area != nil {
		if area.West == brokenListWest {
			return nil, errors.New("private storage failure")
		}
		if area.East < extent.West || area.West > extent.East || area.North < extent.South || area.South > extent.North {
			return []publicroute.SummaryRecord{}, nil
		}
	}
	var records []publicroute.SummaryRecord
	for _, route := range []publicroute.Record{syncedRecord(), publishedRecord()} {
		if query.After != nil && route.RouteID.String() <= query.After.String() {
			continue
		}
		records = append(records, summaryRecordFor(route, extent))
	}
	return records[:min(len(records), query.Limit)], nil
}

func summaryRecordFor(r publicroute.Record, extent publicroute.Area) publicroute.SummaryRecord {
	summary := publicroute.SummaryRecord{
		RouteID: r.RouteID, NameGL: r.NameGL, ShortDescriptionGL: r.ShortDescriptionGL,
		NameES: r.NameES, ShortDescriptionES: r.ShortDescriptionES, SpanishReviewStatus: r.SpanishReviewStatus,
		DistanceMeters: r.DistanceMeters, CalculatedAscentMeters: r.CalculatedAscentMeters,
		IntendedDurationMinutes: r.IntendedDurationMinutes, Extent: extent,
	}
	if r.Synced != nil {
		summary.Synced = &r.Synced.SyncedText
	}
	return summary
}

func TestRouteListResponsesSatisfyTheContract(t *testing.T) {
	cases := []struct {
		name   string
		query  string
		status int
	}{
		{"default page", "", http.StatusOK},
		{"first of two pages", "limit=1", http.StatusOK},
		{"maximum page size", "limit=100", http.StatusOK},
		{"matching area", "bbox=-9.3,41.8,-6.7,43.8", http.StatusOK},
		{"area without routes", "bbox=-20,-10,-19,-9", http.StatusOK},
		{"storage failure", "bbox=-1,0,1,1", http.StatusInternalServerError},
		{"limit zero", "limit=0", http.StatusBadRequest},
		{"limit above maximum", "limit=101", http.StatusBadRequest},
		{"non-integer limit", "limit=2.5", http.StatusBadRequest},
		{"duplicate limit", "limit=1&limit=2", http.StatusBadRequest},
		{"three coordinates", "bbox=-9.3,41.8,-6.7", http.StatusBadRequest},
		{"non-numeric coordinate", "bbox=west,41.8,-6.7,43.8", http.StatusBadRequest},
		{"non-finite coordinate", "bbox=NaN,41.8,-6.7,43.8", http.StatusBadRequest},
		{"infinite coordinate", "bbox=-9.3,41.8,Inf,43.8", http.StatusBadRequest},
		{"longitude out of range", "bbox=-181,41.8,-6.7,43.8", http.StatusBadRequest},
		{"latitude out of range", "bbox=-9.3,41.8,-6.7,91", http.StatusBadRequest},
		{"reversed area", "bbox=-6.7,41.8,-9.3,43.8", http.StatusBadRequest},
		{"degenerate area", "bbox=-9.3,41.8,-9.3,43.8", http.StatusBadRequest},
		{"area across the antimeridian", "bbox=170,-10,-170,10", http.StatusBadRequest},
		{"duplicate bbox", "bbox=-9.3,41.8,-6.7,43.8&bbox=-9.3,41.8,-6.7,43.8", http.StatusBadRequest},
		{"cursor outside the alphabet", "cursor=" + url.QueryEscape("a+b"), http.StatusBadRequest},
		{"overlong cursor", "cursor=" + strings.Repeat("A", 1025), http.StatusBadRequest},
		{"undecodable cursor", "cursor=AAAA", http.StatusBadRequest},
		{"duplicate cursor", "cursor=AAAA&cursor=AAAA", http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/routes?"+tc.query, nil)
			response := serve(t, readyChecker{}, request)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.status, response.Body)
			}
			if err := validateResponse(t, request, response.Code, response.Header(), response.Body.Bytes()); err != nil {
				t.Fatalf("served response does not satisfy the contract: %v", err)
			}
			assertSafeListBody(t, tc.status, response.Body.String())
		})
	}
}

// assertSafeListBody requires the exact shared error bodies, so no failure
// reveals parameter contents, cursor decoding or storage details.
func assertSafeListBody(t *testing.T, status int, body string) {
	t.Helper()
	switch status {
	case http.StatusBadRequest:
		if body != "{\"code\":\"invalid_request\"}\n" {
			t.Fatalf("400 body = %q, want the shared invalid_request", body)
		}
	case http.StatusInternalServerError:
		if body != "{\"status\":\"error\"}\n" {
			t.Fatalf("500 body = %q, want the generic error", body)
		}
	}
}

func TestRouteListContinuationIsBoundToItsRequest(t *testing.T) {
	first := listPage(t, "limit=1&bbox=-9.3,41.8,-6.7,43.8")
	if len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatalf("first page = %+v, want one item and a continuation", first)
	}
	cursor := "&cursor=" + first.NextCursor

	second := listPage(t, "limit=1&bbox=-9.30,41.80,-6.70,43.80"+cursor)
	if len(second.Items) != 1 || second.Items[0].ID == first.Items[0].ID || second.NextCursor != "" {
		t.Fatalf("second page = %+v, want the other item and no continuation", second)
	}
	for name, query := range map[string]string{
		"another limit": "limit=2&bbox=-9.3,41.8,-6.7,43.8",
		"default limit": "bbox=-9.3,41.8,-6.7,43.8",
		"another area":  "limit=1&bbox=-9.3,41.8,-6.7,43.9",
		"no area":       "limit=1",
	} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/routes?"+query+cursor, nil)
		response := serve(t, readyChecker{}, request)
		if response.Code != http.StatusBadRequest || response.Body.String() != "{\"code\":\"invalid_request\"}\n" {
			t.Errorf("%s: %d %q, want the shared 400", name, response.Code, response.Body)
		}
	}
}

type listBody struct {
	Items []struct {
		ID string `json:"id"`
	} `json:"items"`
	NextCursor string `json:"nextCursor"`
}

func listPage(t *testing.T, query string) listBody {
	t.Helper()
	response := serve(t, readyChecker{}, httptest.NewRequest(http.MethodGet, "/api/v1/routes?"+query, nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	var body listBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	return body
}

func TestRouteSummaryWithAPrivateFieldFailsValidation(t *testing.T) {
	valid := `{"items":[{"id":"` + publishedRouteID.String() + `","origin":"manual","name":{"gl":"Ruta"},"shortDescription":{"gl":"Ruta."},` +
		`"distanceMeters":1234.5,"ascentMeters":40,"intendedDurationMinutes":185,"bbox":[-8.22,42.6,-8.2,42.62]}]}`
	request := httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil)
	if err := validateResponse(t, request, http.StatusOK, contractualHeaders(), []byte(valid)); err != nil {
		t.Fatalf("fixture body breaks the contract: %v", err)
	}
	for name, extra := range map[string]string{
		"track":           `,"track":{"type":"LineString","coordinates":[[-8.2,42.6],[-8.21,42.61]]}`,
		"rights":          `,"rights":{"author":"A","source":"S","rightsBasis":"license","publicAttribution":"P"}`,
		"forecast target": `,"targetRevisionIds":[1,2,3]`,
	} {
		body := strings.Replace(valid, `,"bbox"`, extra+`,"bbox"`, 1)
		if err := validateResponse(t, request, http.StatusOK, contractualHeaders(), []byte(body)); err == nil {
			t.Errorf("%s: a summary carrying it satisfied the contract", name)
		}
	}
}
