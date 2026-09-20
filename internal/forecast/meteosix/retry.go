package meteosix

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"
)

const (
	// maximumAttempts bounds a single batch to at most three total attempts.
	maximumAttempts = 3
	// maximumRetryWait caps every wait, whether from the default backoff or a
	// provider-supplied Retry-After, so a retried batch stays bounded.
	maximumRetryWait = 30 * time.Second
)

// defaultBackoff holds the increasing wait before the second and third
// attempts of a batch, indexed by the number of attempts already made.
var defaultBackoff = [...]time.Duration{time.Second, 2 * time.Second}

// retryableNumericError reports whether a failed attempt may be retried:
// transport failures and HTTP 429/5xx responses. Every other category,
// including cancellation, a failed body read and another 4xx status, is
// terminal after one attempt.
func retryableNumericError(err *NumericError) bool {
	if err == nil {
		return false
	}

	switch err.Kind {
	case NumericErrorTransport:
		return true
	case NumericErrorHTTPStatus:
		return err.StatusCode == http.StatusTooManyRequests || (err.StatusCode >= 500 && err.StatusCode <= 599)
	default:
		return false
	}
}

// retryWait picks the wait before the next attempt. attemptsMade is the
// number of attempts already made (1 or 2, since a third failure is
// terminal). A present Retry-After overrides the default backoff step; every
// result is capped at maximumRetryWait regardless of its source.
func retryWait(attemptsMade int, retryAfter time.Duration, hasRetryAfter bool) time.Duration {
	wait := defaultBackoff[attemptsMade-1]
	if hasRetryAfter {
		wait = retryAfter
	}
	if wait > maximumRetryWait {
		wait = maximumRetryWait
	}

	return wait
}

// maximumConvertibleRetryAfterSeconds is the largest delta-seconds value that
// can be multiplied by time.Second without overflowing time.Duration's int64
// nanosecond range. A larger value is reported as the already-bounded
// maximumRetryWait instead of being converted, since retryWait would cap it
// to that value anyway — this only avoids computing the overflowing product.
const maximumConvertibleRetryAfterSeconds = int64(math.MaxInt64) / int64(time.Second)

// parseRetryAfter reads a delta-seconds Retry-After value. Only a
// non-negative integer is accepted; an HTTP-date or any other unparseable
// value is treated as absent so the default backoff applies.
func parseRetryAfter(header http.Header) (time.Duration, bool) {
	raw := header.Get("Retry-After")
	if raw == "" {
		return 0, false
	}

	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 0 {
		return 0, false
	}
	if int64(seconds) > maximumConvertibleRetryAfterSeconds {
		return maximumRetryWait, true
	}

	return time.Duration(seconds) * time.Second, true
}

// defaultSleep waits for the given duration or returns the context's error as
// soon as it is done, whichever happens first, so a pending retry stops
// promptly on cancellation or deadline instead of outliving its caller.
func defaultSleep(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
