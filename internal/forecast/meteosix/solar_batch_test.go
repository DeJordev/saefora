package meteosix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSolarBatchesSplitAtTwenty(t *testing.T) {
	fixture, err := os.ReadFile("testdata/solar.json")
	if err != nil {
		t.Fatalf("read solar fixture: %v", err)
	}

	testCases := []struct {
		name       string
		pointCount int
		wantRanges [][2]int
	}{
		{name: "one point fills one batch", pointCount: 1, wantRanges: [][2]int{{0, 1}}},
		{name: "twenty points stay in one batch", pointCount: 20, wantRanges: [][2]int{{0, 20}}},
		{name: "twenty-one points split into twenty and one", pointCount: 21, wantRanges: [][2]int{{0, 20}, {20, 1}}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			points := distinctPointsForTest(testCase.pointCount)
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

			batches, err := client.FetchSolar(context.Background(), SolarRequest{
				Points:    points,
				StartDate: CivilDate{Year: 2026, Month: 3, Day: 7},
				EndDate:   CivilDate{Year: 2026, Month: 3, Day: 7},
			})
			if err != nil {
				t.Fatalf("fetch solar information: %v", err)
			}

			if len(batches) != len(testCase.wantRanges) {
				t.Fatalf("expected %d batches, got %d", len(testCase.wantRanges), len(batches))
			}
			for index, wantRange := range testCase.wantRanges {
				if batches[index].FirstPointIndex != wantRange[0] || batches[index].PointCount != wantRange[1] {
					t.Errorf("batch %d: expected range first=%d count=%d, got first=%d count=%d",
						index+1, wantRange[0], wantRange[1], batches[index].FirstPointIndex, batches[index].PointCount)
				}
			}

			recorded := recorder.recorded()
			if len(recorded) != len(testCase.wantRanges) {
				t.Fatalf("expected %d requests, got %d", len(testCase.wantRanges), len(recorded))
			}
			for index, coords := range recorded {
				if sent := len(strings.Split(coords, ";")); sent > maximumBatchSize {
					t.Errorf("request %d carried %d points, above the %d-point maximum", index+1, sent, maximumBatchSize)
				}
			}
		})
	}
}

func TestSolarClientValidatesResponseEnvelope(t *testing.T) {
	testCases := []struct {
		name     string
		body     string
		wantKind ErrorKind
	}{
		{name: "valid data envelope", body: validNumericEnvelope},
		{name: "empty body", body: "", wantKind: ErrorInvalidResponse},
		{name: "malformed json", body: `{"type":"FeatureCollection","features":`, wantKind: ErrorInvalidResponse},
		{name: "missing features", body: `{"type":"FeatureCollection"}`, wantKind: ErrorInvalidResponse},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				if _, err := writer.Write([]byte(testCase.body)); err != nil {
					t.Errorf("write body: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
			if err != nil {
				t.Fatalf("construct client: %v", err)
			}

			batches, err := client.FetchSolar(context.Background(), validSolarRequestForTest())
			if testCase.wantKind != "" {
				assertSolarErrorKind(t, err, testCase.wantKind)
				if batches != nil {
					t.Error("expected no batch alongside a rejected envelope")
				}
				return
			}

			if err != nil {
				t.Fatalf("fetch solar information: %v", err)
			}
			if len(batches) != 1 || string(batches[0].RawResponse) != testCase.body {
				t.Error("accepted body was not returned byte for byte")
			}
		})
	}
}

func TestSolarClientClassifiesProviderException(t *testing.T) {
	providerDetail := strings.Join([]string{"provider", "exception", "detail"}, "-")
	globalException := fmt.Sprintf(`{"exception":{"code":"AuthError","message":%q}}`, providerDetail)
	localizedException := fmt.Sprintf(
		`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"exception":{"code":"NoData","message":%q}}}]}`,
		providerDetail,
	)

	testCases := []struct {
		name     string
		body     string
		wantKind ErrorKind
	}{
		{name: "documented global exception", body: globalException, wantKind: ErrorProviderException},
		{name: "localized feature exception remains data", body: localizedException},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				if _, err := writer.Write([]byte(testCase.body)); err != nil {
					t.Errorf("write body: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
			if err != nil {
				t.Fatalf("construct client: %v", err)
			}

			batches, err := client.FetchSolar(context.Background(), validSolarRequestForTest())
			if testCase.wantKind != "" {
				assertSolarErrorKind(t, err, testCase.wantKind)
				assertErrorChainExcludes(t, err, providerDetail, "AuthError", "exception\":")
				if batches != nil {
					t.Error("expected no batch alongside a provider exception")
				}
				return
			}

			if err != nil {
				t.Fatalf("fetch solar information: %v", err)
			}
			if len(batches) != 1 || string(batches[0].RawResponse) != testCase.body {
				t.Error("a successful body carrying a localized exception was not returned intact")
			}
		})
	}
}

// TestSolarClientReusesGeneralizedRetry proves FetchSolar shares
// fetchBatchWithRetry with FetchNumeric: a retryable failure recovers within
// three attempts using solar-labeled errors, and a non-retryable failure
// stops after one attempt. The retry policy's own boundary values (backoff,
// Retry-After, attempt cap) are already exhaustively proven once, against
// FetchNumeric, in retry_test.go.
func TestSolarClientReusesGeneralizedRetry(t *testing.T) {
	fixture, err := os.ReadFile("testdata/solar.json")
	if err != nil {
		t.Fatalf("read solar fixture: %v", err)
	}

	t.Run("retryable failure recovers", func(t *testing.T) {
		var attempts atomic.Int32
		client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
			if attempts.Add(1) == 1 {
				return &http.Response{StatusCode: http.StatusServiceUnavailable, Header: make(http.Header), Body: newStubbedBody(nil)}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: newStubbedBody(fixture)}, nil
		})), apiKeyForTest())
		if err != nil {
			t.Fatalf("construct client: %v", err)
		}
		client.sleep = noWaitSleep

		batches, err := client.FetchSolar(context.Background(), validSolarRequestForTest())
		if err != nil {
			t.Fatalf("fetch solar information: %v", err)
		}
		if got := attempts.Load(); got != 2 {
			t.Fatalf("expected exactly 2 attempts, got %d", got)
		}
		if len(batches) != 1 || !bytes.Equal(batches[0].RawResponse, fixture) {
			t.Fatal("expected the second attempt's successful body")
		}
	})

	t.Run("non-retryable failure stops after one attempt", func(t *testing.T) {
		var attempts atomic.Int32
		client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
			attempts.Add(1)
			return &http.Response{StatusCode: http.StatusBadRequest, Header: make(http.Header), Body: newStubbedBody(nil)}, nil
		})), apiKeyForTest())
		if err != nil {
			t.Fatalf("construct client: %v", err)
		}
		client.sleep = noWaitSleep

		_, err = client.FetchSolar(context.Background(), validSolarRequestForTest())
		assertSolarErrorKind(t, err, ErrorHTTPStatus)
		if got := attempts.Load(); got != 1 {
			t.Fatalf("expected exactly one attempt, got %d", got)
		}
	})
}

func TestSolarClientHonorsCancellation(t *testing.T) {
	t.Run("pre-cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, context.Canceled
		})), apiKeyForTest())
		if err != nil {
			t.Fatalf("construct client: %v", err)
		}
		client.sleep = noWaitSleep

		_, err = client.FetchSolar(ctx, validSolarRequestForTest())
		assertSolarErrorKind(t, err, ErrorCanceled)
		if !errors.Is(err, context.Canceled) {
			t.Fatal("expected cancellation to remain detectable")
		}
	})

	t.Run("cancellation during a retry wait stops promptly", func(t *testing.T) {
		var attempts atomic.Int32
		client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
			if attempts.Add(1) > 1 {
				return nil, fmt.Errorf("unexpected second attempt")
			}
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Header: make(http.Header), Body: newStubbedBody(nil)}, nil
		})), apiKeyForTest())
		if err != nil {
			t.Fatalf("construct client: %v", err)
		}

		started := make(chan struct{})
		ctx, cancel := context.WithCancel(context.Background())
		client.sleep = func(waitCtx context.Context, _ time.Duration) error {
			close(started)
			<-waitCtx.Done()
			return waitCtx.Err()
		}

		result := make(chan error, 1)
		go func() {
			_, fetchErr := client.FetchSolar(ctx, validSolarRequestForTest())
			result <- fetchErr
		}()
		<-started
		cancel()

		fetchErr := <-result
		assertSolarErrorKind(t, fetchErr, ErrorCanceled)
		if !errors.Is(fetchErr, context.Canceled) {
			t.Fatal("expected cancellation during a retry wait to remain detectable")
		}
		if got := attempts.Load(); got != 1 {
			t.Fatalf("expected exactly one attempt before the cancelled wait, got %d", got)
		}
	})
}
