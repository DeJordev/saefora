package publicroute_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

var galicia = publicroute.Area{West: -9.3, South: 41.8, East: -6.7, North: 43.8}

type fakeLister struct {
	records []publicroute.SummaryRecord
	err     error
	calls   int
	query   publicroute.ListQuery
	at      time.Time
}

func (f *fakeLister) ListPublicRoutes(_ context.Context, query publicroute.ListQuery, at time.Time) ([]publicroute.SummaryRecord, error) {
	f.calls++
	f.query, f.at = query, at
	return f.records, f.err
}

func summaryRecord(id uuid.UUID) publicroute.SummaryRecord {
	return publicroute.SummaryRecord{
		RouteID:                 id,
		NameGL:                  "Ruta do Tambre",
		ShortDescriptionGL:      "Ruta pola beira do río.",
		DistanceMeters:          1234.5,
		CalculatedAscentMeters:  ptr(120.0),
		IntendedDurationMinutes: 185,
		Extent:                  publicroute.Area{West: -8.22, South: 42.60, East: -8.20, North: 42.62},
	}
}

// records returns n summaries whose route ids ascend from 1.
func records(n int) []publicroute.SummaryRecord {
	out := make([]publicroute.SummaryRecord, n)
	for i := range out {
		out[i] = summaryRecord(idNumber(i + 1))
	}
	return out
}

func idNumber(n int) uuid.UUID {
	var id uuid.UUID
	id[15] = byte(n)
	return id
}

func listWith(lister *fakeLister, request publicroute.ListRequest) (publicroute.Page, error) {
	return publicroute.NewListUseCase(lister, func() time.Time { return requestInstant }).List(context.Background(), request)
}

func TestListDefaultsToTwentyAndAsksForOneExtraAtOneInstant(t *testing.T) {
	lister := &fakeLister{}
	calls := 0
	clock := func() time.Time { calls++; return requestInstant }

	page, err := publicroute.NewListUseCase(lister, clock).List(context.Background(), publicroute.ListRequest{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	want := publicroute.ListQuery{Limit: 21}
	if !reflect.DeepEqual(lister.query, want) || calls != 1 || !lister.at.Equal(requestInstant) {
		t.Fatalf("query %+v at %v after %d clock calls, want %+v at %v once", lister.query, lister.at, calls, want, requestInstant)
	}
	if page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
		t.Fatalf("empty catalogue page = %+v, want empty items and no cursor", page)
	}
}

func TestListAcceptsLimitsFromOneToOneHundred(t *testing.T) {
	for _, limit := range []int{1, 100} {
		lister := &fakeLister{}
		if _, err := listWith(lister, publicroute.ListRequest{Limit: ptr(limit)}); err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if lister.query.Limit != limit+1 {
			t.Fatalf("limit %d asked for %d records, want %d", limit, lister.query.Limit, limit+1)
		}
	}
}

func TestListRejectsInvalidRequestsBeforeReading(t *testing.T) {
	cases := []struct {
		name    string
		request publicroute.ListRequest
	}{
		{"limit zero", publicroute.ListRequest{Limit: ptr(0)}},
		{"limit above maximum", publicroute.ListRequest{Limit: ptr(101)}},
		{"negative limit", publicroute.ListRequest{Limit: ptr(-1)}},
		{"NaN", areaRequest(math.NaN(), 42, -8, 43)},
		{"infinite", areaRequest(-9, 42, math.Inf(1), 43)},
		{"longitude below range", areaRequest(-180.5, 42, -8, 43)},
		{"longitude above range", areaRequest(-9, 42, 180.5, 43)},
		{"latitude below range", areaRequest(-9, -90.5, -8, 43)},
		{"latitude above range", areaRequest(-9, 42, -8, 90.5)},
		{"reversed longitude", areaRequest(-8, 42, -9, 43)},
		{"reversed latitude", areaRequest(-9, 43, -8, 42)},
		{"degenerate longitude", areaRequest(-8, 42, -8, 43)},
		{"degenerate latitude", areaRequest(-9, 42, -8, 42)},
		{"wraps the antimeridian", areaRequest(170, -10, -170, 10)},
		{"maximum duration zero", publicroute.ListRequest{MaxDurationMinutes: ptr(0)}},
		{"negative maximum duration", publicroute.ListRequest{MaxDurationMinutes: ptr(-1)}},
	}
	if math.MaxInt > math.MaxInt32 {
		cases = append(cases, struct {
			name    string
			request publicroute.ListRequest
		}{"maximum duration above int32", publicroute.ListRequest{MaxDurationMinutes: ptr(math.MaxInt32 + 1)}})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lister := &fakeLister{}
			_, err := listWith(lister, tc.request)
			if !errors.Is(err, publicroute.ErrInvalidRequest) || lister.calls != 0 {
				t.Fatalf("err = %v after %d reads, want ErrInvalidRequest before reading", err, lister.calls)
			}
		})
	}
}

func areaRequest(west, south, east, north float64) publicroute.ListRequest {
	return publicroute.ListRequest{Area: &publicroute.Area{West: west, South: south, East: east, North: north}}
}

func TestListAcceptsTheWholeCoordinateRange(t *testing.T) {
	lister := &fakeLister{}
	request := areaRequest(-180, -90, 180, 90)
	if _, err := listWith(lister, request); err != nil {
		t.Fatalf("list: %v", err)
	}
	if lister.query.Area == nil || *lister.query.Area != *request.Area {
		t.Fatalf("area = %v, want %v", lister.query.Area, *request.Area)
	}
}

func TestListForwardsAnyValidMaximumDuration(t *testing.T) {
	for _, minutes := range []int{1, 240, math.MaxInt32} {
		lister := &fakeLister{}
		if _, err := listWith(lister, publicroute.ListRequest{MaxDurationMinutes: ptr(minutes), Area: &galicia}); err != nil {
			t.Fatalf("maximum %d: %v", minutes, err)
		}
		want := publicroute.ListQuery{Area: &galicia, MaxDurationMinutes: ptr(minutes), Limit: 21}
		if !reflect.DeepEqual(lister.query, want) {
			t.Fatalf("query = %+v, want %+v", lister.query, want)
		}
	}
}

func TestListContinuesOnlyWhenAnExtraEligibleRecordExists(t *testing.T) {
	cases := []struct {
		name       string
		available  int
		wantItems  int
		wantCursor bool
	}{
		{"fewer than the limit", 2, 2, false},
		{"exactly the limit", 3, 3, false},
		{"one more than the limit", 4, 3, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page, err := listWith(&fakeLister{records: records(tc.available)}, publicroute.ListRequest{Limit: ptr(3)})
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			if len(page.Items) != tc.wantItems || (page.NextCursor != nil) != tc.wantCursor {
				t.Fatalf("%d items, cursor %v; want %d items, cursor %v", len(page.Items), page.NextCursor, tc.wantItems, tc.wantCursor)
			}
		})
	}
}

func TestListContinuesAfterTheLastReturnedRouteWithTheSameFilter(t *testing.T) {
	first, err := listWith(&fakeLister{records: records(3)}, publicroute.ListRequest{Limit: ptr(2), Area: &galicia})
	if err != nil || first.NextCursor == nil {
		t.Fatalf("first page = %+v, %v; want a continuation", first, err)
	}

	lister := &fakeLister{}
	if _, err := listWith(lister, publicroute.ListRequest{Limit: ptr(2), Area: &galicia, Cursor: first.NextCursor}); err != nil {
		t.Fatalf("continue: %v", err)
	}
	want := publicroute.ListQuery{After: ptr(idNumber(2)), Area: &galicia, Limit: 3}
	if !reflect.DeepEqual(lister.query, want) {
		t.Fatalf("continuation query = %+v, want %+v", lister.query, want)
	}
}

func TestListContinuesWithTheSameMaximumDuration(t *testing.T) {
	request := publicroute.ListRequest{Limit: ptr(2), Area: &galicia, MaxDurationMinutes: ptr(240)}
	first, err := listWith(&fakeLister{records: records(3)}, request)
	if err != nil || first.NextCursor == nil {
		t.Fatalf("first page = %+v, %v; want a continuation", first, err)
	}

	lister := &fakeLister{}
	request.Cursor = first.NextCursor
	if _, err := listWith(lister, request); err != nil {
		t.Fatalf("continue: %v", err)
	}
	want := publicroute.ListQuery{After: ptr(idNumber(2)), Area: &galicia, MaxDurationMinutes: ptr(240), Limit: 3}
	if !reflect.DeepEqual(lister.query, want) {
		t.Fatalf("continuation query = %+v, want %+v", lister.query, want)
	}
}

// legacyCursor is a literal version-1 token, issued before the duration
// filter existed, continuing after route 6f1d2c1e-… with the default page
// size and no area.
const legacyCursor = "AW8dLB6KjExHn2FdHIwqaxAUAA"

func TestListAcceptsALegacyCursorOnlyWithoutMaximumDuration(t *testing.T) {
	lister := &fakeLister{}
	if _, err := listWith(lister, publicroute.ListRequest{Cursor: ptr(legacyCursor)}); err != nil {
		t.Fatalf("unrestricted legacy continuation: %v", err)
	}
	want := publicroute.ListQuery{After: ptr(uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")), Limit: 21}
	if !reflect.DeepEqual(lister.query, want) {
		t.Fatalf("legacy continuation query = %+v, want %+v", lister.query, want)
	}

	lister = &fakeLister{}
	request := publicroute.ListRequest{Cursor: ptr(legacyCursor), MaxDurationMinutes: ptr(240)}
	if _, err := listWith(lister, request); !errors.Is(err, publicroute.ErrInvalidRequest) || lister.calls != 0 {
		t.Fatalf("legacy cursor with a maximum: err = %v after %d reads, want ErrInvalidRequest", err, lister.calls)
	}
}

func TestListRejectsACursorForAnotherMaximumDuration(t *testing.T) {
	cases := []struct {
		name       string
		first, now *int
	}{
		{"added", nil, ptr(240)},
		{"removed", ptr(240), nil},
		{"changed", ptr(240), ptr(241)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first, err := listWith(&fakeLister{records: records(3)}, publicroute.ListRequest{Limit: ptr(2), MaxDurationMinutes: tc.first})
			if err != nil || first.NextCursor == nil {
				t.Fatalf("first page = %+v, %v; want a continuation", first, err)
			}
			lister := &fakeLister{}
			request := publicroute.ListRequest{Limit: ptr(2), MaxDurationMinutes: tc.now, Cursor: first.NextCursor}
			if _, err := listWith(lister, request); !errors.Is(err, publicroute.ErrInvalidRequest) || lister.calls != 0 {
				t.Fatalf("err = %v after %d reads, want ErrInvalidRequest", err, lister.calls)
			}
		})
	}
}

func TestListTreatsEquivalentRequestsAsTheSameFilter(t *testing.T) {
	first, _ := listWith(&fakeLister{records: records(21)}, publicroute.ListRequest{Area: &publicroute.Area{West: 0, South: 42, East: 1, North: 43}})
	negativeZero := math.Copysign(0, -1)
	request := publicroute.ListRequest{Limit: ptr(20), Area: &publicroute.Area{West: negativeZero, South: 42.0, East: 1, North: 43}, Cursor: first.NextCursor}

	if _, err := listWith(&fakeLister{}, request); err != nil {
		t.Fatalf("explicit default limit and -0 west: %v", err)
	}
}

func TestListRejectsACursorForAnotherFilterOrPageSize(t *testing.T) {
	first, _ := listWith(&fakeLister{records: records(3)}, publicroute.ListRequest{Limit: ptr(2), Area: &galicia})
	other := galicia
	other.North = 43.9
	cases := []struct {
		name    string
		request publicroute.ListRequest
	}{
		{"another limit", publicroute.ListRequest{Limit: ptr(3), Area: &galicia}},
		{"absent limit", publicroute.ListRequest{Area: &galicia}},
		{"another area", publicroute.ListRequest{Limit: ptr(2), Area: &other}},
		{"no area", publicroute.ListRequest{Limit: ptr(2)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lister := &fakeLister{}
			tc.request.Cursor = first.NextCursor
			if _, err := listWith(lister, tc.request); !errors.Is(err, publicroute.ErrInvalidRequest) || lister.calls != 0 {
				t.Fatalf("err = %v after %d reads, want ErrInvalidRequest", err, lister.calls)
			}
		})
	}

	unfiltered, _ := listWith(&fakeLister{records: records(3)}, publicroute.ListRequest{Limit: ptr(2)})
	lister := &fakeLister{}
	if _, err := listWith(lister, publicroute.ListRequest{Limit: ptr(2), Area: &galicia, Cursor: unfiltered.NextCursor}); !errors.Is(err, publicroute.ErrInvalidRequest) {
		t.Fatalf("adding an area to an unfiltered continuation: err = %v, want ErrInvalidRequest", err)
	}
}

func TestListPresentsSummariesWithThePublicRules(t *testing.T) {
	spanish := summaryRecord(idNumber(1))
	spanish.NameES, spanish.ShortDescriptionES, spanish.SpanishReviewStatus = ptr("Ruta del Tambre"), ptr("Ruta por la orilla."), ptr("reviewed")
	spanish.CalculatedAscentMeters, spanish.EditorialAscentMeters = nil, ptr(300.0)
	pending := summaryRecord(idNumber(2))
	pending.NameES, pending.ShortDescriptionES, pending.SpanishReviewStatus = ptr("Ruta del Tambre"), ptr("Ruta por la orilla."), ptr("pending")
	pending.EditorialAscentMeters = ptr(300.0)

	page, err := listWith(&fakeLister{records: []publicroute.SummaryRecord{spanish, pending}}, publicroute.ListRequest{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	want := []publicroute.Summary{
		{
			ID:                      idNumber(1),
			Name:                    publicroute.Text{GL: "Ruta do Tambre", ES: ptr("Ruta del Tambre")},
			ShortDescription:        publicroute.Text{GL: "Ruta pola beira do río.", ES: ptr("Ruta por la orilla.")},
			DistanceMeters:          1234.5,
			AscentMeters:            300,
			IntendedDurationMinutes: 185,
			Extent:                  spanish.Extent,
		},
		{
			ID:                      idNumber(2),
			Name:                    publicroute.Text{GL: "Ruta do Tambre"},
			ShortDescription:        publicroute.Text{GL: "Ruta pola beira do río."},
			DistanceMeters:          1234.5,
			AscentMeters:            120,
			IntendedDurationMinutes: 185,
			Extent:                  pending.Extent,
		},
	}
	if !reflect.DeepEqual(page.Items, want) {
		t.Fatalf("items =\n%+v\nwant\n%+v", page.Items, want)
	}
}

func TestListRejectsASummaryWithoutAscent(t *testing.T) {
	broken := summaryRecord(idNumber(1))
	broken.CalculatedAscentMeters = nil
	_, err := listWith(&fakeLister{records: []publicroute.SummaryRecord{broken}}, publicroute.ListRequest{})
	if !errors.Is(err, publicroute.ErrCorruptData) {
		t.Fatalf("err = %v, want ErrCorruptData", err)
	}
}

func TestListReportsStorageFailure(t *testing.T) {
	_, err := listWith(&fakeLister{err: errors.New("connection reset")}, publicroute.ListRequest{})
	if !errors.Is(err, publicroute.ErrStorageFailure) || errors.Is(err, publicroute.ErrInvalidRequest) {
		t.Fatalf("err = %v, want ErrStorageFailure only", err)
	}
}

func TestListPreservesTheReaderCancellationCause(t *testing.T) {
	_, err := listWith(&fakeLister{err: context.Canceled}, publicroute.ListRequest{MaxDurationMinutes: ptr(240)})
	if !errors.Is(err, publicroute.ErrStorageFailure) || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want ErrStorageFailure wrapping context.Canceled", err)
	}
}
