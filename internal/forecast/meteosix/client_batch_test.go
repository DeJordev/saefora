package meteosix

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// distinctPointsForTest returns count Galician points whose latitudes are all
// different, so a case can tell one caller position from another. The step is
// a negative power of two, keeping every coordinate exactly representable and
// its shortest decimal form stable.
func distinctPointsForTest(count int) []Point {
	points := make([]Point, count)
	for index := range points {
		points[index] = Point{Longitude: -8, Latitude: 42 + float64(index)/64}
	}

	return points
}

// expectedCoords restates the contract's coordinate encoding independently of
// the client, so a recorded query can be compared against caller input.
func expectedCoords(points []Point) string {
	pairs := make([]string, len(points))
	for index, point := range points {
		pairs[index] = strconv.FormatFloat(point.Longitude, 'g', -1, 64) + "," + strconv.FormatFloat(point.Latitude, 'g', -1, 64)
	}

	return strings.Join(pairs, ";")
}

// batchRecorder captures each numeric request's coordinates in arrival order
// and reports whether any two requests were ever in flight together.
type batchRecorder struct {
	mutex      sync.Mutex
	coords     []string
	inFlight   atomic.Int32
	overlapped atomic.Bool
}

// record admits one request, noting an overlap when another has not finished.
// The caller must invoke the returned function when the request completes.
func (r *batchRecorder) record(request *http.Request) func() {
	if r.inFlight.Add(1) != 1 {
		r.overlapped.Store(true)
	}

	r.mutex.Lock()
	r.coords = append(r.coords, request.URL.Query().Get("coords"))
	r.mutex.Unlock()

	return func() { r.inFlight.Add(-1) }
}

func (r *batchRecorder) recorded() []string {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	return append([]string(nil), r.coords...)
}

func TestNumericBatchesSplitAtTwenty(t *testing.T) {
	fixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	testCases := []struct {
		name       string
		pointCount int
		wantRanges [][2]int
	}{
		{name: "one point fills one batch", pointCount: 1, wantRanges: [][2]int{{0, 1}}},
		{name: "twenty points stay in one batch", pointCount: 20, wantRanges: [][2]int{{0, 20}}},
		{name: "twenty-one points split into twenty and one", pointCount: 21, wantRanges: [][2]int{{0, 20}, {20, 1}}},
		{name: "forty points split into two full batches", pointCount: 40, wantRanges: [][2]int{{0, 20}, {20, 20}}},
		{name: "forty-one points split into two full batches and one", pointCount: 41, wantRanges: [][2]int{{0, 20}, {20, 20}, {40, 1}}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			points := distinctPointsForTest(testCase.pointCount)
			var recorder batchRecorder
			var arrivals atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				defer recorder.record(request)()

				arrival := int(arrivals.Add(1)) - 1
				if arrival < len(testCase.wantRanges) {
					wantRange := testCase.wantRanges[arrival]
					assertNumericRequest(t, request, numericQueryExpectation{
						coords:    expectedCoords(points[wantRange[0] : wantRange[0]+wantRange[1]]),
						variables: "temperature",
						models:    "WRF",
						grids:     "1km",
					})
				}

				writer.Header().Set("Content-Type", "application/json")
				if _, err := writer.Write(fixture); err != nil {
					t.Errorf("write fixture: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
			if err != nil {
				t.Fatalf("construct client: %v", err)
			}

			batches, err := client.FetchNumeric(context.Background(), NumericRequest{
				Points:    points,
				Variables: []Variable{"temperature"},
			})
			if err != nil {
				t.Fatalf("fetch numeric forecast: %v", err)
			}

			assertBatchRanges(t, batches, testCase.wantRanges, fixture)
			assertRequestsWithinBatchMaximum(t, recorder.recorded(), len(testCase.wantRanges))
		})
	}
}

// assertBatchRanges checks one batch per range, in order, each carrying
// fixture verbatim.
func assertBatchRanges(t *testing.T, batches []NumericBatch, wantRanges [][2]int, fixture []byte) {
	t.Helper()
	if len(batches) != len(wantRanges) {
		t.Fatalf("expected %d batches, got %d", len(wantRanges), len(batches))
	}
	for index, wantRange := range wantRanges {
		if batches[index].FirstPointIndex != wantRange[0] || batches[index].PointCount != wantRange[1] {
			t.Errorf("batch %d: expected range first=%d count=%d, got first=%d count=%d",
				index+1, wantRange[0], wantRange[1], batches[index].FirstPointIndex, batches[index].PointCount)
		}
		if !bytes.Equal(batches[index].RawResponse, fixture) {
			t.Errorf("batch %d: raw response did not match the fixture exactly", index+1)
		}
	}
}

// assertRequestsWithinBatchMaximum checks want requests were sent, none
// above the batch maximum.
func assertRequestsWithinBatchMaximum(t *testing.T, recorded []string, want int) {
	t.Helper()
	if len(recorded) != want {
		t.Fatalf("expected %d requests, got %d", want, len(recorded))
	}
	for index, coords := range recorded {
		if sent := len(strings.Split(coords, ";")); sent > maximumBatchSize {
			t.Errorf("request %d carried %d points, above the %d-point maximum", index+1, sent, maximumBatchSize)
		}
	}
}

func TestNumericBatchesPreserveOrderAndDuplicates(t *testing.T) {
	fixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	// Repeat one point inside the first batch, across the first boundary and
	// in the trailing batch, so duplicates cannot collapse into one position.
	points := distinctPointsForTest(41)
	points[5] = points[0]
	points[20] = points[19]
	points[40] = points[0]

	variables := []Variable{"temperature", "wind"}
	pointsBefore := append([]Point(nil), points...)
	variablesBefore := append([]Variable(nil), variables...)

	var recorder batchRecorder
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer recorder.record(request)()

		writer.Header().Set("Content-Type", "application/json")
		if _, err := writer.Write(fixture); err != nil {
			t.Errorf("write fixture: %v", err)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	batches, err := client.FetchNumeric(context.Background(), NumericRequest{Points: points, Variables: variables})
	if err != nil {
		t.Fatalf("fetch numeric forecast: %v", err)
	}

	if !reflect.DeepEqual(points, pointsBefore) || !reflect.DeepEqual(variables, variablesBefore) {
		t.Error("FetchNumeric mutated caller-owned request slices")
	}
	if recorder.overlapped.Load() {
		t.Error("expected batches to be issued one at a time")
	}

	recorded := recorder.recorded()
	assertBatchesInCallerOrder(t, recorded, batches, points, [][2]int{{0, 20}, {20, 20}, {40, 1}})
	if occurrences := countTransmissions(recorded, expectedCoords(points[0:1])); occurrences != 3 {
		t.Errorf("expected the repeated point to be transmitted 3 times, got %d", occurrences)
	}
}

// assertBatchesInCallerOrder checks each request sent its range of points
// in caller order and each batch starts at that range.
func assertBatchesInCallerOrder(t *testing.T, recorded []string, batches []NumericBatch, points []Point, wantRanges [][2]int) {
	t.Helper()
	if len(recorded) != len(wantRanges) || len(batches) != len(wantRanges) {
		t.Fatalf("expected %d requests and batches, got %d and %d", len(wantRanges), len(recorded), len(batches))
	}
	for index, wantRange := range wantRanges {
		wantCoords := expectedCoords(points[wantRange[0] : wantRange[0]+wantRange[1]])
		if recorded[index] != wantCoords {
			t.Errorf("request %d sent coordinates out of caller order", index+1)
		}
		if batches[index].FirstPointIndex != wantRange[0] {
			t.Errorf("batch %d: expected first point index %d, got %d", index+1, wantRange[0], batches[index].FirstPointIndex)
		}
	}
}

// countTransmissions counts pair across every recorded request. The repeated
// point shares a prefix with its neighbours, so occurrences are counted pair
// by pair rather than over the joined query values.
func countTransmissions(recorded []string, pair string) int {
	occurrences := 0
	for _, coords := range recorded {
		for _, sent := range strings.Split(coords, ";") {
			if sent == pair {
				occurrences++
			}
		}
	}
	return occurrences
}
