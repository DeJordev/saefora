package publicapi_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	api "github.com/DeJordev/saefora/internal/generated"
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
	second := uuid.MustParse("7f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")
	lister := stubLister{records: []publicroute.SummaryRecord{summaryRecord(routeID), summaryRecord(second)}}

	response, err := listHandlerFor(lister).ListRoutes(context.Background(), api.ListRoutesRequestObject{Params: api.ListRoutesParams{Limit: ptr(1)}})
	if err != nil {
		t.Fatalf("list routes: %v", err)
	}
	page, ok := response.(api.ListRoutes200JSONResponse)
	if !ok || page.Headers.CacheControl != "no-store" || page.Body.NextCursor == nil {
		t.Fatalf("response = %+v, want a no-store 200 with a continuation", response)
	}
	want := []api.RouteSummary{{
		Id:                      routeID,
		Name:                    api.LocalizedText{Gl: "Ruta do Tambre", Es: ptr("Ruta del Tambre")},
		ShortDescription:        api.LocalizedText{Gl: "Ruta pola beira do río.", Es: ptr("Ruta por la orilla del río.")},
		DistanceMeters:          1234.5,
		AscentMeters:            80,
		IntendedDurationMinutes: 185,
		Bbox:                    []float64{-8.23, 42.60, -8.20, 42.63},
	}}
	if !reflect.DeepEqual(page.Body.Items, want) {
		t.Fatalf("items =\n%+v\nwant\n%+v", page.Body.Items, want)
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
	params := api.ListRoutesParams{Limit: ptr(7), Bbox: &[]float64{-9.3, 41.8, -6.7, 43.8}}
	if _, err := listHandlerFor(stubLister{query: &query}).ListRoutes(context.Background(), api.ListRoutesRequestObject{Params: params}); err != nil {
		t.Fatalf("list routes: %v", err)
	}
	want := publicroute.ListQuery{Limit: 8, Area: &publicroute.Area{West: -9.3, South: 41.8, East: -6.7, North: 43.8}}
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
	for name, lister := range map[string]stubLister{
		"storage failure": {err: errors.New("connection reset")},
		"corrupt data":    {records: []publicroute.SummaryRecord{broken}},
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
