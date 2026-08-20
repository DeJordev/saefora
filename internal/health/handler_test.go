package health

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

func TestHTTPHandlerLivenessDoesNotCheckDependencies(t *testing.T) {
	checker := checkerFunc(func(context.Context) error {
		t.Fatal("liveness must not check dependencies")
		return nil
	})

	response := serve(t, newHTTPHandler(NewHandler(checker)), "/api/v1/health/live")

	assertHealthResponse(t, response, http.StatusOK, `{"status":"live"}`)
}

func TestHTTPHandlerReadinessReturnsReadyWithinTwoSecondBound(t *testing.T) {
	var remaining time.Duration
	checker := checkerFunc(func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("readiness check must have a deadline")
		}
		remaining = time.Until(deadline)
		return nil
	})

	response := serve(t, newHTTPHandler(NewHandler(checker)), "/api/v1/health/ready")

	assertHealthResponse(t, response, http.StatusOK, `{"status":"ready"}`)
	if remaining <= 0 || remaining > 2*time.Second {
		t.Fatalf("expected readiness deadline within two seconds, got %s", remaining)
	}
}

func TestHTTPHandlerReadinessHidesDependencyFailure(t *testing.T) {
	checker := checkerFunc(func(context.Context) error {
		return errors.New("database at private.internal is unavailable")
	})

	response := serve(t, newHTTPHandler(NewHandler(checker)), "/api/v1/health/ready")

	assertHealthResponse(t, response, http.StatusServiceUnavailable, `{"status":"unavailable"}`)
}

func TestHTTPHandlerReadinessDoesNotLogDependencyFailure(t *testing.T) {
	var logs bytes.Buffer
	checker := checkerFunc(func(context.Context) error {
		return errors.New("database at private.internal is unavailable")
	})
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := httpserver.New("", NewHandler(checker), logger).Handler

	response := serve(t, handler, "/api/v1/health/ready")

	assertHealthResponse(t, response, http.StatusServiceUnavailable, `{"status":"unavailable"}`)
	if logs.Len() != 0 {
		t.Fatalf("expected no log records for a dependency failure, got %s", logs.String())
	}
}

func TestHTTPHandlerHidesStrictHandlerFailure(t *testing.T) {
	response := serve(t, newHTTPHandler(failingHandler{}), "/api/v1/health/live")

	assertHealthResponse(t, response, http.StatusInternalServerError, `{"status":"error"}`)
}

func TestHTTPHandlerHidesInvalidStrictResponse(t *testing.T) {
	response := serve(t, newHTTPHandler(invalidResponseHandler{}), "/api/v1/health/live")

	assertHealthResponse(t, response, http.StatusInternalServerError, `{"status":"error"}`)
}

func newHTTPHandler(handler api.StrictServerInterface) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return httpserver.New("", handler, logger).Handler
}

func serve(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}

func assertHealthResponse(t *testing.T, response *httptest.ResponseRecorder, wantStatus int, wantBody string) {
	t.Helper()

	if response.Code != wantStatus {
		t.Fatalf("expected status %d, got %d", wantStatus, response.Code)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control no-store, got %q", got)
	}
	if got := response.Body.String(); got != wantBody+"\n" {
		t.Fatalf("expected body %s, got %s", wantBody, got)
	}
}

type checkerFunc func(context.Context) error

func (check checkerFunc) Ready(ctx context.Context) error {
	return check(ctx)
}

type failingHandler struct{}

func (failingHandler) GetLiveness(context.Context, api.GetLivenessRequestObject) (api.GetLivenessResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (failingHandler) GetReadiness(context.Context, api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

type invalidResponseHandler struct{}

func (invalidResponseHandler) GetLiveness(context.Context, api.GetLivenessRequestObject) (api.GetLivenessResponseObject, error) {
	return invalidLivenessResponse{}, nil
}

func (invalidResponseHandler) GetReadiness(context.Context, api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

type invalidLivenessResponse struct{}

func (invalidLivenessResponse) VisitGetLivenessResponse(http.ResponseWriter) error {
	return errors.New("private invalid response")
}

func TestHTTPHandlerReadinessBecomesUnavailableWhenCheckExceedsBound(t *testing.T) {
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
	response := serve(t, newHTTPHandler(NewHandler(checker)), "/api/v1/health/ready")
	elapsed := time.Since(start)

	assertHealthResponse(t, response, http.StatusServiceUnavailable, `{"status":"unavailable"}`)
	if elapsed >= readinessTimeout+graceBeyondBound {
		t.Fatalf("expected readiness to abort at its %s bound, got %s", readinessTimeout, elapsed)
	}
}
