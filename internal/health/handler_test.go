package health

import (
	"context"
	"errors"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
)

func TestGetLivenessReportsLiveWithoutCheckingDependencies(t *testing.T) {
	checker := checkerFunc(func(context.Context) error {
		t.Fatal("liveness must not check dependencies")
		return nil
	})

	response, err := NewHandler(checker).GetLiveness(t.Context(), api.GetLivenessRequestObject{})

	if err != nil {
		t.Fatalf("expected no handler error, got %v", err)
	}
	live, ok := response.(api.GetLiveness200JSONResponse)
	if !ok {
		t.Fatalf("expected a live response, got %T", response)
	}
	if live.Body.Status != api.Live {
		t.Errorf("expected status %q, got %q", api.Live, live.Body.Status)
	}
	if live.Headers.CacheControl != cacheControlNoStore {
		t.Errorf("expected Cache-Control %q, got %q", cacheControlNoStore, live.Headers.CacheControl)
	}
}

func TestGetReadinessReportsReadyWithinTwoSecondBound(t *testing.T) {
	var remaining time.Duration
	checker := checkerFunc(func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("readiness check must have a deadline")
		}
		remaining = time.Until(deadline)
		return nil
	})

	response, err := NewHandler(checker).GetReadiness(t.Context(), api.GetReadinessRequestObject{})

	if err != nil {
		t.Fatalf("expected no handler error, got %v", err)
	}
	ready, ok := response.(api.GetReadiness200JSONResponse)
	if !ok {
		t.Fatalf("expected a ready response, got %T", response)
	}
	if ready.Body.Status != api.Ready {
		t.Errorf("expected status %q, got %q", api.Ready, ready.Body.Status)
	}
	if ready.Headers.CacheControl != cacheControlNoStore {
		t.Errorf("expected Cache-Control %q, got %q", cacheControlNoStore, ready.Headers.CacheControl)
	}
	if remaining <= 0 || remaining > readinessTimeout {
		t.Errorf("expected a deadline within %s, got %s", readinessTimeout, remaining)
	}
}

func TestGetReadinessReportsUnavailableWithoutSurfacingTheCause(t *testing.T) {
	checker := checkerFunc(func(context.Context) error {
		return errors.New("database at private.internal is unavailable")
	})

	response, err := NewHandler(checker).GetReadiness(t.Context(), api.GetReadinessRequestObject{})

	// A nil error keeps a normal dependency failure away from the strict
	// boundary, which would otherwise log it and answer with the generic error.
	if err != nil {
		t.Fatalf("expected no handler error for a dependency failure, got %v", err)
	}
	assertUnavailable(t, response)
}

func TestGetReadinessReportsUnavailableWhenTheCheckExceedsItsBound(t *testing.T) {
	const graceBeyondBound = time.Second
	checker := checkerFunc(func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(readinessTimeout + graceBeyondBound):
			return nil
		}
	})

	start := time.Now()
	response, err := NewHandler(checker).GetReadiness(t.Context(), api.GetReadinessRequestObject{})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("expected no handler error, got %v", err)
	}
	assertUnavailable(t, response)
	if elapsed >= readinessTimeout+graceBeyondBound {
		t.Fatalf("expected readiness to abort at its %s bound, got %s", readinessTimeout, elapsed)
	}
}

func assertUnavailable(t *testing.T, response api.GetReadinessResponseObject) {
	t.Helper()

	unavailable, ok := response.(api.GetReadiness503JSONResponse)
	if !ok {
		t.Fatalf("expected an unavailable response, got %T", response)
	}
	if unavailable.Body.Status != api.Unavailable {
		t.Errorf("expected status %q, got %q", api.Unavailable, unavailable.Body.Status)
	}
	if unavailable.Headers.CacheControl != cacheControlNoStore {
		t.Errorf("expected Cache-Control %q, got %q", cacheControlNoStore, unavailable.Headers.CacheControl)
	}
}

type checkerFunc func(context.Context) error

func (check checkerFunc) Ready(ctx context.Context) error {
	return check(ctx)
}
