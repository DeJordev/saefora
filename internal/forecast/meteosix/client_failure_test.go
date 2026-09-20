package meteosix

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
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
		wantKind   ErrorKind
		wantStatus int
	}{
		{
			name:       "authentication status",
			client:     newStubbedClient(t, http.StatusUnauthorized, newStubbedBody([]byte(providerDetail))),
			wantKind:   ErrorHTTPStatus,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "other HTTP status",
			client:     newStubbedClient(t, http.StatusBadGateway, newStubbedBody(fixture)),
			wantKind:   ErrorHTTPStatus,
			wantStatus: http.StatusBadGateway,
		},
		{
			name:     "transport failure",
			client:   newFailureClient(fmt.Errorf("transport failed for %s", testEndpoint)),
			wantKind: ErrorTransport,
		},
		{
			name:     "response read failure",
			client:   newStubbedClient(t, http.StatusOK, &stubbedBody{readErr: fmt.Errorf("read failed for %s", providerDetail)}),
			wantKind: ErrorResponseRead,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := testCase.client.FetchNumeric(context.Background(), numericRequestForTest())
			assertNumericErrorKind(t, err, testCase.wantKind)

			var numericError *ProviderError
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

		assertNumericErrorKind(t, err, ErrorCanceled)
		if !errors.Is(err, context.Canceled) {
			t.Fatal("expected cancellation to remain detectable")
		}
	})

	t.Run("in-flight cancellation", func(t *testing.T) {
		started := make(chan struct{})
		client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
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
		assertNumericErrorKind(t, fetchErr, ErrorCanceled)
		if !errors.Is(fetchErr, context.Canceled) {
			t.Fatal("expected in-flight cancellation to remain detectable")
		}
	})

	t.Run("cancellation while reading response", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		body := newContextBody(ctx)
		client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
		})), apiKeyForTest())
		if err != nil {
			t.Fatalf("construct client: %v", err)
		}

		result := make(chan error, 1)
		go func() {
			_, fetchErr := client.FetchNumeric(ctx, numericRequestForTest())
			result <- fetchErr
		}()
		<-body.started
		cancel()

		fetchErr := <-result
		assertNumericErrorKind(t, fetchErr, ErrorCanceled)
		if !errors.Is(fetchErr, context.Canceled) {
			t.Fatal("expected body-read cancellation to remain detectable")
		}
		if !body.closed.Load() {
			t.Fatal("expected canceled response body to close")
		}
	})

	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 0)
		defer cancel()

		client := newFailureClient(context.DeadlineExceeded)
		_, err := client.FetchNumeric(ctx, numericRequestForTest())

		assertNumericErrorKind(t, err, ErrorDeadlineExceeded)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("expected deadline to remain detectable")
		}
	})

	t.Run("deadline while reading response", func(t *testing.T) {
		baseContext, cancel := context.WithCancel(context.Background())
		ctx := deadlineContext{Context: baseContext}
		body := newContextBody(ctx)
		client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
		})), apiKeyForTest())
		if err != nil {
			t.Fatalf("construct client: %v", err)
		}

		result := make(chan error, 1)
		go func() {
			_, fetchErr := client.FetchNumeric(ctx, numericRequestForTest())
			result <- fetchErr
		}()
		<-body.started
		cancel()

		fetchErr := <-result
		assertNumericErrorKind(t, fetchErr, ErrorDeadlineExceeded)
		if !errors.Is(fetchErr, context.DeadlineExceeded) {
			t.Fatal("expected body-read deadline to remain detectable")
		}
		if !body.closed.Load() {
			t.Fatal("expected canceled response body to close")
		}
	})
}

func TestNumericBatchesStopAfterFailure(t *testing.T) {
	fixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	// Batch 2 fails with a non-retryable status (400) rather than a
	// transient one, so this test keeps proving batch-sequencing — no
	// partial result and no third *batch* request — independently of the
	// retry mechanics FC-06 gives a retryable failure their own tests.
	var attempts atomic.Int32
	firstBody := newStubbedBody(fixture)
	secondBody := newStubbedBody([]byte("provider body"))
	client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
		switch attempts.Add(1) {
		case 1:
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: firstBody}, nil
		case 2:
			return &http.Response{StatusCode: http.StatusBadRequest, Header: make(http.Header), Body: secondBody}, nil
		default:
			return nil, fmt.Errorf("unexpected third request")
		}
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}
	client.sleep = noWaitSleep

	batches, err := client.FetchNumeric(context.Background(), NumericRequest{
		Points:    distinctPointsForTest(41),
		Variables: []Variable{"temperature"},
	})
	assertNumericErrorKind(t, err, ErrorHTTPStatus)
	if batches != nil {
		t.Fatal("expected no partial batches after a later failure")
	}
	var numericError *ProviderError
	if !errors.As(err, &numericError) || numericError.BatchNumber != 2 || numericError.StatusCode != http.StatusBadRequest {
		t.Fatalf("unexpected batch failure context: %v", err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("expected exactly two attempts and no third request, got %d", got)
	}
	if !firstBody.closed.Load() || !secondBody.closed.Load() {
		t.Fatal("expected every acquired batch body to close after failure")
	}
}

// newFailureClient answers every request with the same failure. Its wait is
// stubbed so a retryable failure (a transport error) never sleeps the real
// clock across its retried attempts.
func newFailureClient(failure error) *Client {
	client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, failure
	})), apiKeyForTest())
	if err != nil {
		panic(err)
	}
	client.sleep = noWaitSleep

	return client
}

type contextBody struct {
	ctx     context.Context
	started chan struct{}
	close   sync.Once
	closed  atomic.Bool
}

type deadlineContext struct {
	context.Context
}

func (c deadlineContext) Err() error {
	if c.Context.Err() != nil {
		return context.DeadlineExceeded
	}
	return nil
}

func newContextBody(ctx context.Context) *contextBody {
	return &contextBody{ctx: ctx, started: make(chan struct{})}
}

func (b *contextBody) Read([]byte) (int, error) {
	b.close.Do(func() { close(b.started) })
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b *contextBody) Close() error {
	b.closed.Store(true)
	return nil
}
