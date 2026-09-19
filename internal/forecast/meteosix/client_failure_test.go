package meteosix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNumericClientClassifiesFailures(t *testing.T) {
	fixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	providerDetail := strings.Join([]string{"provider", "failure", "detail"}, "-")
	testCases := []struct {
		name       string
		client     *Client
		wantKind   NumericErrorKind
		wantStatus int
	}{
		{
			name:       "authentication status",
			client:     newStubbedClient(t, http.StatusUnauthorized, newStubbedBody([]byte(providerDetail))),
			wantKind:   NumericErrorHTTPStatus,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "other HTTP status",
			client:     newStubbedClient(t, http.StatusBadGateway, newStubbedBody(fixture)),
			wantKind:   NumericErrorHTTPStatus,
			wantStatus: http.StatusBadGateway,
		},
		{
			name:     "transport failure",
			client:   newFailureClient(fmt.Errorf("transport failed for %s", testEndpoint)),
			wantKind: NumericErrorTransport,
		},
		{
			name:     "response read failure",
			client:   newStubbedClient(t, http.StatusOK, &stubbedBody{readErr: fmt.Errorf("read failed for %s", providerDetail)}),
			wantKind: NumericErrorResponseRead,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := testCase.client.FetchNumeric(context.Background(), numericRequestForTest())
			assertNumericErrorKind(t, err, testCase.wantKind)

			var numericError *NumericError
			if !errors.As(err, &numericError) {
				t.Fatal("expected typed numeric error")
			}
			if numericError.BatchNumber != 1 || numericError.StatusCode != testCase.wantStatus {
				t.Fatalf("unexpected error context: batch=%d status=%d", numericError.BatchNumber, numericError.StatusCode)
			}
			assertErrorChainExcludes(t, err, apiKeyForTest().Reveal(), testEndpoint, "API_KEY", providerDetail)
		})
	}
}

func TestNumericClientHonorsCancellation(t *testing.T) {
	t.Run("pre-cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		client := newFailureClient(context.Canceled)
		_, err := client.FetchNumeric(ctx, numericRequestForTest())

		assertNumericErrorKind(t, err, NumericErrorCanceled)
		if !errors.Is(err, context.Canceled) {
			t.Fatal("expected cancellation to remain detectable")
		}
	})

	t.Run("in-flight cancellation", func(t *testing.T) {
		started := make(chan struct{})
		client, err := NewClient(testEndpoint, newTestHTTPClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
			close(started)
			<-request.Context().Done()
			return nil, request.Context().Err()
		})), apiKeyForTest())
		if err != nil {
			t.Fatalf("construct client: %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		result := make(chan error, 1)
		go func() {
			_, fetchErr := client.FetchNumeric(ctx, numericRequestForTest())
			result <- fetchErr
		}()
		<-started
		cancel()

		fetchErr := <-result
		assertNumericErrorKind(t, fetchErr, NumericErrorCanceled)
		if !errors.Is(fetchErr, context.Canceled) {
			t.Fatal("expected in-flight cancellation to remain detectable")
		}
	})

	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 0)
		defer cancel()

		client := newFailureClient(context.DeadlineExceeded)
		_, err := client.FetchNumeric(ctx, numericRequestForTest())

		assertNumericErrorKind(t, err, NumericErrorDeadlineExceeded)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("expected deadline to remain detectable")
		}
	})
}

func TestNumericBatchesStopAfterFailure(t *testing.T) {
	fixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	var attempts atomic.Int32
	client, err := NewClient(testEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
		switch attempts.Add(1) {
		case 1:
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(fixture))}, nil
		case 2:
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader("provider body"))}, nil
		default:
			return nil, fmt.Errorf("unexpected third request")
		}
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	batches, err := client.FetchNumeric(context.Background(), NumericRequest{
		Points:    distinctPointsForTest(41),
		Variables: []Variable{"temperature"},
	})
	assertNumericErrorKind(t, err, NumericErrorHTTPStatus)
	if batches != nil {
		t.Fatal("expected no partial batches after a later failure")
	}
	var numericError *NumericError
	if !errors.As(err, &numericError) || numericError.BatchNumber != 2 || numericError.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unexpected batch failure context: %v", err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("expected exactly two attempts and no third request, got %d", got)
	}
}

func newFailureClient(failure error) *Client {
	client, err := NewClient(testEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, failure
	})), apiKeyForTest())
	if err != nil {
		panic(err)
	}

	return client
}
