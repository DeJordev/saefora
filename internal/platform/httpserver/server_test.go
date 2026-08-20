package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
)

func TestNewConfiguresBoundedHTTPServer(t *testing.T) {
	server := New("127.0.0.1:8080", strictFailureHandler{}, slog.Default())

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
	server := New("", strictFailureHandler{}, logger)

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

type strictFailureHandler struct{}

func (strictFailureHandler) GetLiveness(context.Context, api.GetLivenessRequestObject) (api.GetLivenessResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (strictFailureHandler) GetReadiness(context.Context, api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}
