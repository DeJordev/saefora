package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	observationapi "github.com/DeJordev/saefora/internal/observationhistory/publicapi"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	statusapi "github.com/DeJordev/saefora/internal/trustandmethodology/publicapi"
)

func TestNewConfiguresBoundedHTTPServer(t *testing.T) {
	server := mustNewServer(t, "127.0.0.1:8080", strictFailureHandler{}, slog.Default())

	if server.ReadHeaderTimeout != 5*time.Second {
		t.Fatalf("expected 5 second header-read timeout, got %s", server.ReadHeaderTimeout)
	}
	if server.WriteTimeout != 10*time.Second {
		t.Fatalf("expected 10 second write timeout, got %s", server.WriteTimeout)
	}
	if server.IdleTimeout != 60*time.Second {
		t.Fatalf("expected 60 second idle timeout, got %s", server.IdleTimeout)
	}
}

func TestNewLogsStrictHandlerFailureOnceAndReturnsSafeResponse(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	server := mustNewServer(t, "", strictFailureHandler{}, logger)

	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health/live", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, response.Code)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control no-store, got %q", got)
	}
	if got := response.Body.String(); got != "{\"status\":\"error\"}\n" {
		t.Fatalf("expected safe error response, got %q", got)
	}
	if bytes.Contains(response.Body.Bytes(), []byte("private strict handler failure")) {
		t.Fatal("response must not expose the strict handler failure")
	}

	logOutput := logs.String()
	decoder := json.NewDecoder(strings.NewReader(logOutput))
	var records []map[string]any
	for decoder.More() {
		var record map[string]any
		if err := decoder.Decode(&record); err != nil {
			t.Fatalf("decode log record: %v", err)
		}
		records = append(records, record)
	}
	if len(records) != 1 {
		t.Fatalf("expected one log record, got %d: %s", len(records), logs.String())
	}
	if got := records[0]["level"]; got != "ERROR" {
		t.Fatalf("expected ERROR log level, got %v", got)
	}
	if strings.Contains(logOutput, "private strict handler failure") {
		t.Fatalf("strict failure log must not expose handler details: %s", logOutput)
	}
}

type strictFailureHandler struct {
	observationapi.Handler
	statusapi.ForecastStatusHandler
}

func (strictFailureHandler) GetLiveness(context.Context, api.GetLivenessRequestObject) (api.GetLivenessResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (strictFailureHandler) GetReadiness(context.Context, api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (strictFailureHandler) GetRoute(context.Context, api.GetRouteRequestObject) (api.GetRouteResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (strictFailureHandler) ListRoutes(context.Context, api.ListRoutesRequestObject) (api.ListRoutesResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func TestStrictErrorResponseMatchesGeneratedContract(t *testing.T) {
	contractResponse := api.InternalErrorJSONResponse{
		Body:    api.ErrorHealth{Status: api.Error},
		Headers: api.InternalErrorResponseHeaders{CacheControl: cacheControlNoStore},
	}
	cases := []struct {
		name     string
		path     string
		contract func(http.ResponseWriter) error
	}{
		{
			name:     "liveness",
			path:     "/api/v1/health/live",
			contract: api.GetLiveness500JSONResponse{InternalErrorJSONResponse: contractResponse}.VisitGetLivenessResponse,
		},
		{
			name:     "readiness",
			path:     "/api/v1/health/ready",
			contract: api.GetReadiness500JSONResponse{InternalErrorJSONResponse: contractResponse}.VisitGetReadinessResponse,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := mustNewServer(t, "", strictFailureHandler{}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
			served := httptest.NewRecorder()
			server.Handler.ServeHTTP(served, httptest.NewRequest(http.MethodGet, testCase.path, nil))

			expected := httptest.NewRecorder()
			if err := testCase.contract(expected); err != nil {
				t.Fatalf("render generated contract response: %v", err)
			}

			if served.Code != expected.Code {
				t.Errorf("expected status %d, got %d", expected.Code, served.Code)
			}
			if got, want := served.Header(), expected.Header(); !maps.EqualFunc(got, want, slices.Equal) {
				t.Errorf("expected headers %v, got %v", want, got)
			}
			if got, want := served.Body.String(), expected.Body.String(); got != want {
				t.Errorf("expected body %q, got %q", want, got)
			}
		})
	}
}

func TestNewHidesInvalidStrictResponse(t *testing.T) {
	var logs bytes.Buffer
	server := mustNewServer(t, "", invalidResponseHandler{}, slog.New(slog.NewJSONHandler(&logs, nil)))

	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health/live", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, response.Code)
	}
	if got := response.Header().Get("Cache-Control"); got != cacheControlNoStore {
		t.Errorf("expected Cache-Control %q, got %q", cacheControlNoStore, got)
	}
	if got := response.Body.String(); got != "{\"status\":\"error\"}\n" {
		t.Errorf("expected safe error response, got %q", got)
	}
	if strings.Contains(logs.String(), "private invalid response") {
		t.Errorf("invalid response log must not expose the failure: %s", logs.String())
	}
}

type invalidResponseHandler struct {
	observationapi.Handler
	statusapi.ForecastStatusHandler
}

func (invalidResponseHandler) GetLiveness(context.Context, api.GetLivenessRequestObject) (api.GetLivenessResponseObject, error) {
	return invalidLivenessResponse{}, nil
}

func (invalidResponseHandler) GetReadiness(context.Context, api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (invalidResponseHandler) GetRoute(context.Context, api.GetRouteRequestObject) (api.GetRouteResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (invalidResponseHandler) ListRoutes(context.Context, api.ListRoutesRequestObject) (api.ListRoutesResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

type invalidLivenessResponse struct{}

func (invalidLivenessResponse) VisitGetLivenessResponse(http.ResponseWriter) error {
	return errors.New("private invalid response")
}

func mustNewServer(t *testing.T, addr string, handler api.StrictServerInterface, logger *slog.Logger) *http.Server {
	t.Helper()

	server, err := New(addr, handler, logger)
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	return server
}
