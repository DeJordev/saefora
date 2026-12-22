package publicapi_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog/publicapi"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

type stubLister struct {
	records []publicroute.SummaryRecord
	err     error
	read    func(context.Context) error
	query   *publicroute.ListQuery
}

func (s stubLister) ListPublicRoutes(ctx context.Context, query publicroute.ListQuery, _ time.Time) ([]publicroute.SummaryRecord, error) {
	if s.query != nil {
		*s.query = query
	}
	if s.read != nil {
		return nil, s.read(ctx)
	}
	return s.records, s.err
}

func listHandlerFor(lister publicroute.Lister) publicapi.Handler {
	return publicapi.NewHandler(nil, publicroute.NewListUseCase(lister, time.Now))
}

func summaryRecord(id uuid.UUID) publicroute.SummaryRecord {
	return publicroute.SummaryRecord{
		RouteID:                 id,
		NameGL:                  "Ruta do Tambre",
		ShortDescriptionGL:      "Ruta pola beira do río.",
		NameES:                  ptr("Ruta del Tambre"),
		ShortDescriptionES:      ptr("Ruta por la orilla del río."),
		SpanishReviewStatus:     ptr("reviewed"),
		DistanceMeters:          1234.5,
		EditorialAscentMeters:   ptr(80.0),
		IntendedDurationMinutes: 185,
		Extent:                  publicroute.Area{West: -8.23, South: 42.60, East: -8.20, North: 42.63},
	}
}

func TestListRoutesMapsAPageToTheContract(t *testing.T) {
	lister := stubLister{records: []publicroute.SummaryRecord{summaryRecord(routeID), summaryRecord(secondID)}}

	response, err := listHandlerFor(lister).ListRoutes(context.Background(), api.ListRoutesRequestObject{Params: api.ListRoutesParams{Limit: ptr(1)}})
	if err != nil {
		t.Fatalf("list routes: %v", err)
	}
	page, ok := response.(api.ListRoutes200JSONResponse)
	if !ok || page.Headers.CacheControl != "no-store" || page.Body.NextCursor == nil {
		t.Fatalf("response = %+v, want a no-store 200 with a continuation", response)
	}
	want := api.ManualRouteSummary{
		Id:                      routeID,
		Origin:                  api.ManualRouteSummaryOriginManual,
		Name:                    api.LocalizedText{Gl: "Ruta do Tambre", Es: ptr("Ruta del Tambre")},
		ShortDescription:        api.LocalizedText{Gl: "Ruta pola beira do río.", Es: ptr("Ruta por la orilla del río.")},
		DistanceMeters:          1234.5,
		AscentMeters:            80,
		IntendedDurationMinutes: 185,
		Bbox:                    []float64{-8.23, 42.60, -8.20, 42.63},
	}
	if len(page.Body.Items) != 1 {
		t.Fatalf("%d items, want 1", len(page.Body.Items))
	}
	got, err := page.Body.Items[0].AsManualRouteSummary()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("item =\n%+v, %v\nwant\n%+v", got, err, want)
	}
}

var secondID = uuid.MustParse("7f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")

// syncedSummaryRecord is summaryRecord with a source's text in place of the
// manual one.
func syncedSummaryRecord(id uuid.UUID, text publicroute.SyncedText) publicroute.SummaryRecord {
	r := summaryRecord(id)
	r.NameGL, r.ShortDescriptionGL = "", ""
	r.NameES, r.ShortDescriptionES, r.SpanishReviewStatus = nil, nil, nil
	r.Synced = &text
	return r
}

func TestListRoutesMapsSyncedSummariesToTheContract(t *testing.T) {
	lister := stubLister{records: []publicroute.SummaryRecord{
		syncedSummaryRecord(routeID, publicroute.NewSyncedText(publicroute.SourceName{Text: "Sigüeiro-Santiago", Lang: "und"}, "xunta", "0049/e05", nil)),
		syncedSummaryRecord(secondID, publicroute.NewSyncedText(
			publicroute.SourceName{Text: "Ruta da Pedra", Lang: "gl"}, "osm", "relation/1", ptr("Ruta por muíños."),
		)),
	}}

	response, err := listHandlerFor(lister).ListRoutes(context.Background(), api.ListRoutesRequestObject{})
	page, ok := response.(api.ListRoutes200JSONResponse)
	if err != nil || !ok || len(page.Body.Items) != 2 {
		t.Fatalf("response = %+v, %v; want two items", response, err)
	}
	want := []api.SyncedRouteSummary{
		{Id: routeID, Name: api.SourceName{Text: "Sigüeiro-Santiago", Lang: api.Und}, DisplayName: "Sigüeiro – Santiago", Camino: ptr(api.Ingles)},
		{Id: secondID, Name: api.SourceName{Text: "Ruta da Pedra", Lang: api.Gl}, DisplayName: "Ruta da Pedra", ShortDescription: &api.LocalizedText{Gl: "Ruta por muíños."}},
	}
	for i, item := range page.Body.Items {
		want[i].Origin = api.SyncedRouteSummaryOriginSynced
		want[i].DistanceMeters, want[i].AscentMeters, want[i].IntendedDurationMinutes = 1234.5, 80, 185
		want[i].Bbox = []float64{-8.23, 42.60, -8.20, 42.63}
		got, err := item.AsSyncedRouteSummary()
		if err != nil || !reflect.DeepEqual(got, want[i]) {
			t.Fatalf("item %d =\n%+v, %v\nwant\n%+v", i, got, err, want[i])
		}
	}
}

func TestListRoutesAnswersAnEmptyFinalPage(t *testing.T) {
	response, err := listHandlerFor(stubLister{}).ListRoutes(context.Background(), api.ListRoutesRequestObject{})
	page, ok := response.(api.ListRoutes200JSONResponse)
	if err != nil || !ok || page.Body.Items == nil || len(page.Body.Items) != 0 || page.Body.NextCursor != nil {
		t.Fatalf("response = %+v, %v; want empty non-nil items and no continuation", response, err)
	}
}

func TestListRoutesPassesTheRequestToTheUseCase(t *testing.T) {
	var query publicroute.ListQuery
	params := api.ListRoutesParams{Limit: ptr(7), Bbox: &[]float64{-9.3, 41.8, -6.7, 43.8}, MaxDurationMinutes: ptr(int32(240))}
	if _, err := listHandlerFor(stubLister{query: &query}).ListRoutes(context.Background(), api.ListRoutesRequestObject{Params: params}); err != nil {
		t.Fatalf("list routes: %v", err)
	}
	want := publicroute.ListQuery{Limit: 8, Area: &publicroute.Area{West: -9.3, South: 41.8, East: -6.7, North: 43.8}, MaxDurationMinutes: ptr(240)}
	if !reflect.DeepEqual(query, want) {
		t.Fatalf("query = %+v, want %+v", query, want)
	}
}

func TestListRoutesAnswersTheDocumentedInvalidRequest(t *testing.T) {
	cases := map[string]api.ListRoutesParams{
		"use-case rejection": {Limit: ptr(0)},
		"three coordinates":  {Bbox: &[]float64{-9.3, 41.8, -6.7}},
		"five coordinates":   {Bbox: &[]float64{-9.3, 41.8, -6.7, 43.8, 0}},
		"malformed cursor":   {Cursor: ptr("not-a-cursor")},
	}
	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			reads := 0
			lister := stubLister{read: func(context.Context) error { reads++; return nil }}
			response, err := listHandlerFor(lister).ListRoutes(context.Background(), api.ListRoutesRequestObject{Params: params})
			want := api.ListRoutes400JSONResponse{InvalidRequestJSONResponse: api.InvalidRequestJSONResponse{
				Body:    api.ApiError{Code: api.ApiErrorCodeInvalidRequest},
				Headers: api.InvalidRequestResponseHeaders{CacheControl: "no-store"},
			}}
			if err != nil || !reflect.DeepEqual(response, want) || reads != 0 {
				t.Fatalf("response = %+v, %v after %d reads; want the shared 400 before reading", response, err, reads)
			}
		})
	}
}

func TestListRoutesReturnsOtherFailuresToTheTransport(t *testing.T) {
	broken := summaryRecord(routeID)
	broken.EditorialAscentMeters = nil
	unencodable := summaryRecord(routeID)
	unencodable.DistanceMeters = math.NaN()
	for name, lister := range map[string]stubLister{
		"storage failure": {err: errors.New("connection reset")},
		"corrupt data":    {records: []publicroute.SummaryRecord{broken}},
		"unencodable":     {records: []publicroute.SummaryRecord{unencodable}},
	} {
		t.Run(name, func(t *testing.T) {
			response, err := listHandlerFor(lister).ListRoutes(context.Background(), api.ListRoutesRequestObject{})
			if err == nil || response != nil {
				t.Fatalf("response %+v, err %v; want only an error", response, err)
			}
		})
	}
}

func TestListRoutesBoundsTheReadAndReleasesItsContext(t *testing.T) {
	var readContext context.Context
	before := time.Now()
	lister := stubLister{read: func(ctx context.Context) error {
		readContext = ctx
		deadline, ok := ctx.Deadline()
		if !ok || deadline.After(time.Now().Add(5*time.Second)) || deadline.Before(before.Add(5*time.Second)) {
			t.Fatalf("read deadline = %v, present = %v; want a five-second budget", deadline, ok)
		}
		return nil
	}}
	if _, err := listHandlerFor(lister).ListRoutes(context.Background(), api.ListRoutesRequestObject{}); err != nil {
		t.Fatalf("list routes: %v", err)
	}
	if !errors.Is(readContext.Err(), context.Canceled) {
		t.Fatalf("completed read context = %v, want canceled", readContext.Err())
	}
}

func TestListRoutesPreservesAnEarlierDeadlineAndClientCancellation(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		if canceled {
			cancel()
			ctx, cancel = context.WithCancel(context.Background())
			cancel()
		}
		want := ctx.Err()
		lister := stubLister{read: func(readCtx context.Context) error {
			<-readCtx.Done()
			return readCtx.Err()
		}}
		response, err := listHandlerFor(lister).ListRoutes(ctx, api.ListRoutesRequestObject{})
		cancel()
		if response != nil || !errors.Is(err, want) {
			t.Fatalf("response = %v, error = %v; want only %v", response, err, want)
		}
	}
}

// serveList answers target through the production API composition: the
// generated router and binding, the contract validator and the real list use
// case over lister.
func serveList(t *testing.T, lister publicroute.Lister, target string) *httptest.ResponseRecorder {
	t.Helper()
	handler := app.NewHandler(nil, nil, publicroute.NewListUseCase(lister, time.Now))
	server, err := httpserver.New("", handler, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	return response
}

func TestListRoutesOverHTTPForwardsTheMaximumDuration(t *testing.T) {
	cases := map[string]struct {
		query string
		want  *int
	}{
		"omitted":                   {"", nil},
		"undeclared key ignored":    {"?unrelated=1", nil},
		"one minute":                {"?maxDurationMinutes=1", ptr(1)},
		"below the boundary":        {"?maxDurationMinutes=239", ptr(239)},
		"boundary":                  {"?maxDurationMinutes=240", ptr(240)},
		"above the boundary":        {"?maxDurationMinutes=241", ptr(241)},
		"int32 maximum":             {"?maxDurationMinutes=2147483647", ptr(math.MaxInt32)},
		"leading zero":              {"?maxDurationMinutes=0240", ptr(240)},
		"percent-encoded digits":    {"?maxDurationMinutes=%32%34%30", ptr(240)},
		"encoded parameter name":    {"?%6DaxDurationMinutes=240", ptr(240)},
		"malformed unrelated value": {"?unrelated=%ZZ&maxDurationMinutes=240", ptr(240)},
		"unrelated semicolon":       {"?unrelated=1;2&maxDurationMinutes=240", ptr(240)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var query publicroute.ListQuery
			response := serveList(t, stubLister{query: &query}, "/api/v1/routes"+c.query)
			if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("response = %d %v %q, want a no-store 200", response.Code, response.Header(), response.Body.String())
			}
			if !reflect.DeepEqual(query.MaxDurationMinutes, c.want) || query.Limit != 21 {
				t.Fatalf("query = %+v, want maximum %v and the default page", query, c.want)
			}
		})
	}
}

func TestListRoutesOverHTTPRefusesAMalformedMaximumDurationBeforeReading(t *testing.T) {
	queries := map[string]string{
		"invalid escape":              "maxDurationMinutes=%ZZ",
		"truncated escape":            "maxDurationMinutes=%2",
		"repeated invalid escape":     "maxDurationMinutes=240&maxDurationMinutes=%ZZ",
		"invalid first occurrence":    "maxDurationMinutes=%ZZ&maxDurationMinutes=240",
		"encoded name invalid escape": "%6DaxDurationMinutes=%ZZ",
		"semicolon":                   "maxDurationMinutes=240;ignored=1",
		"empty value":                 "maxDurationMinutes=",
		"bare parameter":              "maxDurationMinutes",
		"repeated identically":        "maxDurationMinutes=240&maxDurationMinutes=240",
		"repeated differently":        "maxDurationMinutes=240&maxDurationMinutes=241",
		"plus sign":                   "maxDurationMinutes=%2B240",
		"form-encoded space":          "maxDurationMinutes=+240",
		"minus sign":                  "maxDurationMinutes=-240",
		"leading space":               "maxDurationMinutes=%20240",
		"trailing space":              "maxDurationMinutes=240%20",
		"decimal":                     "maxDurationMinutes=240.0",
		"exponent":                    "maxDurationMinutes=2.4e2",
		"non-ASCII digits":            "maxDurationMinutes=%D9%A2%D9%A4%D9%A0",
		"non-numeric":                 "maxDurationMinutes=four",
		"zero":                        "maxDurationMinutes=0",
		"zeros only":                  "maxDurationMinutes=000",
		"above int32":                 "maxDurationMinutes=2147483648",
		"far above int64":             "maxDurationMinutes=99999999999999999999",
		"beside a valid limit":        "maxDurationMinutes=x&limit=5",
		"hexadecimal":                 "maxDurationMinutes=0xF0",
		"digit-separated value":       "maxDurationMinutes=2_40",
	}
	for name, query := range queries {
		t.Run(name, func(t *testing.T) {
			reads := 0
			lister := stubLister{read: func(context.Context) error { reads++; return nil }}
			response := serveList(t, lister, "/api/v1/routes?"+query)
			if response.Code != http.StatusBadRequest || response.Body.String() != "{\"code\":\"invalid_request\"}\n" || reads != 0 {
				t.Fatalf("response = %d %q after %d reads, want the generic 400 before reading", response.Code, response.Body.String(), reads)
			}
			if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("unsafe refusal headers: %v", response.Header())
			}
		})
	}
}
