package meteosix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryableProviderErrorClassifiesKinds(t *testing.T) {
	testCases := []struct {
		name       string
		kind       ErrorKind
		statusCode int
		want       bool
	}{
		{name: "transport is retryable", kind: ErrorTransport, want: true},
		{name: "http status 429 is retryable", kind: ErrorHTTPStatus, statusCode: http.StatusTooManyRequests, want: true},
		{name: "http status 500 is retryable", kind: ErrorHTTPStatus, statusCode: http.StatusInternalServerError, want: true},
		{name: "http status 599 is retryable", kind: ErrorHTTPStatus, statusCode: 599, want: true},
		{name: "http status 400 is not retryable", kind: ErrorHTTPStatus, statusCode: http.StatusBadRequest, want: false},
		{name: "http status 401 is not retryable", kind: ErrorHTTPStatus, statusCode: http.StatusUnauthorized, want: false},
		{name: "http status 404 is not retryable", kind: ErrorHTTPStatus, statusCode: http.StatusNotFound, want: false},
		{name: "canceled is not retryable", kind: ErrorCanceled, want: false},
		{name: "deadline exceeded is not retryable", kind: ErrorDeadlineExceeded, want: false},
		{name: "response read is not retryable", kind: ErrorResponseRead, want: false},
		{name: "response too large is not retryable", kind: ErrorResponseTooLarge, want: false},
		{name: "invalid response is not retryable", kind: ErrorInvalidResponse, want: false},
		{name: "provider exception is not retryable", kind: ErrorProviderException, want: false},
		{name: "invalid input is not retryable", kind: ErrorInvalidInput, want: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := newNumericError(testCase.kind, 1, testCase.statusCode)
			if got := retryableProviderError(err); got != testCase.want {
				t.Errorf("retryableProviderError(%s/%d) = %v, want %v", testCase.kind, testCase.statusCode, got, testCase.want)
			}
		})
	}

	if retryableProviderError(nil) {
		t.Error("expected a nil error to be non-retryable")
	}
}

func TestRetryWaitSelectsBackoffOrRetryAfter(t *testing.T) {
	testCases := []struct {
		name          string
		attempt       int
		retryAfter    time.Duration
		hasRetryAfter bool
		want          time.Duration
	}{
		{name: "first retry uses the 1s default", attempt: 1, want: time.Second},
		{name: "second retry uses the 2s default", attempt: 2, want: 2 * time.Second},
		{name: "a present Retry-After overrides the default", attempt: 1, retryAfter: 5 * time.Second, hasRetryAfter: true, want: 5 * time.Second},
		{name: "Retry-After of zero retries immediately", attempt: 1, retryAfter: 0, hasRetryAfter: true, want: 0},
		{name: "a Retry-After above the cap is capped at 30s", attempt: 1, retryAfter: 90 * time.Second, hasRetryAfter: true, want: 30 * time.Second},
		{name: "Retry-After exactly at the cap is unchanged", attempt: 2, retryAfter: 30 * time.Second, hasRetryAfter: true, want: 30 * time.Second},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := retryWait(testCase.attempt, testCase.retryAfter, testCase.hasRetryAfter)
			if got != testCase.want {
				t.Errorf("retryWait(%d, %s, %v) = %s, want %s", testCase.attempt, testCase.retryAfter, testCase.hasRetryAfter, got, testCase.want)
			}
		})
	}
}

func TestParseRetryAfterAcceptsOnlyDeltaSeconds(t *testing.T) {
	testCases := []struct {
		name   string
		header string
		want   time.Duration
		wantOK bool
	}{
		{name: "absent header", header: "", wantOK: false},
		{name: "zero seconds", header: "0", want: 0, wantOK: true},
		{name: "positive seconds", header: "120", want: 120 * time.Second, wantOK: true},
		{name: "negative seconds is invalid", header: "-1", wantOK: false},
		{name: "non-numeric value is invalid", header: "soon", wantOK: false},
		{name: "an HTTP-date is not parsed as delta-seconds", header: "Wed, 21 Oct 2026 07:28:00 GMT", wantOK: false},
		{name: "a decimal value is invalid", header: "1.5", wantOK: false},
		{name: "surrounding whitespace is invalid", header: " 5 ", wantOK: false},
		{name: "a value large enough to overflow the second-to-nanosecond conversion is capped, not negative", header: "9223372037", want: maximumRetryWait, wantOK: true},
		{name: "a value that would wrap to a small positive duration is capped", header: "18446744073", want: maximumRetryWait, wantOK: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			header := make(http.Header)
			if testCase.header != "" || testCase.name == "zero seconds" {
				header.Set("Retry-After", testCase.header)
			}

			got, ok := parseRetryAfter(header)
			if ok != testCase.wantOK {
				t.Fatalf("parseRetryAfter(%q) ok = %v, want %v", testCase.header, ok, testCase.wantOK)
			}
			if ok && got != testCase.want {
				t.Errorf("parseRetryAfter(%q) = %s, want %s", testCase.header, got, testCase.want)
			}
		})
	}
}

// recordingSleep is a non-blocking wait stub: it records every requested wait
// and returns immediately (or the context's error, if already done), so a
// normal retry test never depends on the wall clock.
func recordingSleep(waits *[]time.Duration) func(context.Context, time.Duration) error {
	return func(ctx context.Context, wait time.Duration) error {
		*waits = append(*waits, wait)
		return ctx.Err()
	}
}

// noWaitSleep is the shared wait stub for test clients whose fixed response
// is retryable only incidentally to what they exercise, so a case built
// around a status or transport failure never depends on the wall clock.
func noWaitSleep(ctx context.Context, _ time.Duration) error {
	return ctx.Err()
}

func TestRetryEventuallySucceedsWithinThreeAttempts(t *testing.T) {
	fixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	var attempts atomic.Int32
	client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(sequencedResponses(&attempts,
		&http.Response{StatusCode: http.StatusServiceUnavailable, Header: make(http.Header), Body: newStubbedBody(nil)},
		&http.Response{StatusCode: http.StatusBadGateway, Header: make(http.Header), Body: newStubbedBody(nil)},
		&http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: newStubbedBody(fixture)},
	)), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	var waits []time.Duration
	client.sleep = recordingSleep(&waits)

	batches, err := client.FetchNumeric(context.Background(), numericRequestForTest())
	if err != nil {
		t.Fatalf("fetch numeric forecast: %v", err)
	}
	if len(batches) != 1 || !bytes.Equal(batches[0].RawResponse, fixture) {
		t.Fatal("expected the third attempt's successful body")
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("expected exactly 3 attempts, got %d", got)
	}
	if want := []time.Duration{time.Second, 2 * time.Second}; !reflect.DeepEqual(waits, want) {
		t.Fatalf("expected waits %v, got %v", want, waits)
	}
	if got := client.Retries(); got != 2 {
		t.Fatalf("expected 2 counted retries, got %d", got)
	}
}

// sequencedResponses answers the n-th request with responses[n-1], counting
// requests in attempts, and fails any request beyond them.
func sequencedResponses(attempts *atomic.Int32, responses ...*http.Response) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		n := int(attempts.Add(1))
		if n > len(responses) {
			return nil, fmt.Errorf("unexpected attempt %d", n)
		}
		return responses[n-1], nil
	}
}

func TestRetryExhaustsAttemptsAndReturnsFinalError(t *testing.T) {
	var attempts atomic.Int32
	client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
		n := attempts.Add(1)
		if n > 3 {
			return nil, fmt.Errorf("unexpected attempt %d", n)
		}
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Header: make(http.Header), Body: newStubbedBody(nil)}, nil
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	var waits []time.Duration
	client.sleep = recordingSleep(&waits)

	_, err = client.FetchNumeric(context.Background(), numericRequestForTest())
	assertNumericErrorKind(t, err, ErrorHTTPStatus)

	var numericError *ProviderError
	if !errors.As(err, &numericError) || numericError.StatusCode != http.StatusServiceUnavailable || numericError.BatchNumber != 1 {
		t.Fatalf("unexpected final error: %v", err)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("expected exactly 3 attempts, got %d", got)
	}
	if want := []time.Duration{time.Second, 2 * time.Second}; !reflect.DeepEqual(waits, want) {
		t.Fatalf("expected waits %v, got %v", want, waits)
	}
	if got := client.Retries(); got != 2 {
		t.Fatalf("expected 2 counted retries, got %d", got)
	}
}

func TestRetrySkipsNonRetryableStatus(t *testing.T) {
	var attempts atomic.Int32
	client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
		attempts.Add(1)
		return &http.Response{StatusCode: http.StatusBadRequest, Header: make(http.Header), Body: newStubbedBody(nil)}, nil
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	var waits []time.Duration
	client.sleep = recordingSleep(&waits)

	_, err = client.FetchNumeric(context.Background(), numericRequestForTest())
	assertNumericErrorKind(t, err, ErrorHTTPStatus)
	if got := attempts.Load(); got != 1 {
		t.Fatalf("expected exactly one attempt, got %d", got)
	}
	if len(waits) != 0 {
		t.Fatalf("expected no wait for a non-retryable status, got %v", waits)
	}
	if got := client.Retries(); got != 0 {
		t.Fatalf("expected no counted retry for a non-retryable status, got %d", got)
	}
}

func TestRetryHonorsRetryAfterHeader(t *testing.T) {
	fixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	var attempts atomic.Int32
	client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
		if attempts.Add(1) == 1 {
			header := make(http.Header)
			header.Set("Retry-After", "5")
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: header, Body: newStubbedBody(nil)}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: newStubbedBody(fixture)}, nil
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	var waits []time.Duration
	client.sleep = recordingSleep(&waits)

	_, err = client.FetchNumeric(context.Background(), numericRequestForTest())
	if err != nil {
		t.Fatalf("fetch numeric forecast: %v", err)
	}
	if want := []time.Duration{5 * time.Second}; !reflect.DeepEqual(waits, want) {
		t.Fatalf("expected the Retry-After wait %v, got %v", want, waits)
	}
	if got := client.Retries(); got != 1 {
		t.Fatalf("expected 1 counted retry, got %d", got)
	}
}

func TestRetryCancellationDuringWaitStopsPromptly(t *testing.T) {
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
		_, fetchErr := client.FetchNumeric(ctx, numericRequestForTest())
		result <- fetchErr
	}()
	<-started
	cancel()

	fetchErr := <-result
	assertNumericErrorKind(t, fetchErr, ErrorCanceled)
	if !errors.Is(fetchErr, context.Canceled) {
		t.Fatal("expected cancellation during a retry wait to remain detectable")
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("expected exactly one attempt before the cancelled wait, got %d", got)
	}
	if got := client.Retries(); got != 0 {
		t.Fatalf("expected an interrupted wait not to count as a retry, got %d", got)
	}
}

func TestRetryDeadlineDuringWaitStopsPromptly(t *testing.T) {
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
	baseCtx, cancel := context.WithCancel(context.Background())
	ctx := deadlineContext{Context: baseCtx}
	client.sleep = func(waitCtx context.Context, _ time.Duration) error {
		close(started)
		<-waitCtx.Done()
		return waitCtx.Err()
	}

	result := make(chan error, 1)
	go func() {
		_, fetchErr := client.FetchNumeric(ctx, numericRequestForTest())
		result <- fetchErr
	}()
	<-started
	cancel()

	fetchErr := <-result
	assertNumericErrorKind(t, fetchErr, ErrorDeadlineExceeded)
	if !errors.Is(fetchErr, context.DeadlineExceeded) {
		t.Fatal("expected a deadline during a retry wait to remain detectable")
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("expected exactly one attempt before the expired wait, got %d", got)
	}
}

func TestRetriesAccumulateAcrossNumericAndSolarOperations(t *testing.T) {
	numericFixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}
	solarFixture, err := os.ReadFile("testdata/solar.json")
	if err != nil {
		t.Fatalf("read solar fixture: %v", err)
	}

	var attempts atomic.Int32
	client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
		fixture := numericFixture
		if request.URL.Path == solarPath {
			fixture = solarFixture
		}
		if attempts.Add(1)%2 == 1 {
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Header: make(http.Header), Body: newStubbedBody(nil)}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: newStubbedBody(fixture)}, nil
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}
	client.sleep = noWaitSleep

	if _, err := client.FetchNumeric(context.Background(), numericRequestForTest()); err != nil {
		t.Fatalf("fetch numeric forecast: %v", err)
	}
	if _, err := client.FetchSolar(context.Background(), validSolarRequestForTest()); err != nil {
		t.Fatalf("fetch solar information: %v", err)
	}
	if got := client.Retries(); got != 2 {
		t.Fatalf("expected one numeric and one solar retry in a single total, got %d", got)
	}
}
