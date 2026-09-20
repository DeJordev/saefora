package meteosix

import (
	"net/http"
	"testing"
	"time"
)

func TestRetryableNumericErrorClassifiesKinds(t *testing.T) {
	testCases := []struct {
		name       string
		kind       NumericErrorKind
		statusCode int
		want       bool
	}{
		{name: "transport is retryable", kind: NumericErrorTransport, want: true},
		{name: "http status 429 is retryable", kind: NumericErrorHTTPStatus, statusCode: http.StatusTooManyRequests, want: true},
		{name: "http status 500 is retryable", kind: NumericErrorHTTPStatus, statusCode: http.StatusInternalServerError, want: true},
		{name: "http status 599 is retryable", kind: NumericErrorHTTPStatus, statusCode: 599, want: true},
		{name: "http status 400 is not retryable", kind: NumericErrorHTTPStatus, statusCode: http.StatusBadRequest, want: false},
		{name: "http status 401 is not retryable", kind: NumericErrorHTTPStatus, statusCode: http.StatusUnauthorized, want: false},
		{name: "http status 404 is not retryable", kind: NumericErrorHTTPStatus, statusCode: http.StatusNotFound, want: false},
		{name: "canceled is not retryable", kind: NumericErrorCanceled, want: false},
		{name: "deadline exceeded is not retryable", kind: NumericErrorDeadlineExceeded, want: false},
		{name: "response read is not retryable", kind: NumericErrorResponseRead, want: false},
		{name: "response too large is not retryable", kind: NumericErrorResponseTooLarge, want: false},
		{name: "invalid response is not retryable", kind: NumericErrorInvalidResponse, want: false},
		{name: "provider exception is not retryable", kind: NumericErrorProviderException, want: false},
		{name: "invalid input is not retryable", kind: NumericErrorInvalidInput, want: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := newNumericError(testCase.kind, 1, testCase.statusCode)
			if got := retryableNumericError(err); got != testCase.want {
				t.Errorf("retryableNumericError(%s/%d) = %v, want %v", testCase.kind, testCase.statusCode, got, testCase.want)
			}
		})
	}

	if retryableNumericError(nil) {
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
