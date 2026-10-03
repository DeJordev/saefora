package httpserver

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// recordingCheck answers 204 and records the requests the transport hands it.
type recordingCheck struct{ requests []*http.Request }

func (c *recordingCheck) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.requests = append(c.requests, r)
	w.WriteHeader(http.StatusNoContent)
}

func mustNewAvailabilityServer(t *testing.T, check http.Handler, logger *slog.Logger) *http.Server {
	t.Helper()

	server, err := NewWithRouteAvailability("127.0.0.1:8080", healthyHandler{}, check, logger)
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	return server
}

func TestNewWithRouteAvailabilityAcceptsLiteralLoopbackBindings(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8080", "127.0.0.2:8080", "127.0.0.1:0", "[::1]:8080"} {
		t.Run(addr, func(t *testing.T) {
			server, err := NewWithRouteAvailability(addr, healthyHandler{}, &recordingCheck{}, silentLogger())
			if err != nil {
				t.Fatalf("loopback binding rejected: %v", err)
			}
			if server.Addr != addr {
				t.Fatalf("Addr = %q, want %q", server.Addr, addr)
			}
		})
	}
}

func TestNewWithRouteAvailabilityRejectsUnsafeBindings(t *testing.T) {
	for _, addr := range []string{
		"", ":8080", "0.0.0.0:8080", "[::]:8080", "192.0.2.10:8080", "[2001:db8::1]:8080",
		"localhost:8080", "127.0.0.1", "127.0.0.1:http", "127.0.0.1:99999",
	} {
		t.Run(addr, func(t *testing.T) {
			server, err := NewWithRouteAvailability(addr, healthyHandler{}, &recordingCheck{}, silentLogger())
			if err == nil || server != nil {
				t.Fatalf("unsafe binding %q accepted", addr)
			}
		})
	}
}

func TestNewWithRouteAvailabilityKeepsTheTransportLimits(t *testing.T) {
	server := mustNewAvailabilityServer(t, &recordingCheck{}, silentLogger())

	if server.ReadHeaderTimeout != 5*time.Second || server.WriteTimeout != 10*time.Second || server.IdleTimeout != 60*time.Second {
		t.Fatalf("limits = %s/%s/%s, want 5s/10s/60s", server.ReadHeaderTimeout, server.WriteTimeout, server.IdleTimeout)
	}
}

func TestNewWithRouteAvailabilityHandsTheExactPathToTheCheck(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			check := &recordingCheck{}
			var logs bytes.Buffer
			server := mustNewAvailabilityServer(t, check, slog.New(slog.NewJSONHandler(&logs, nil)))
			target := "/internal/route-availability?route=" + validRouteID + "&extra=kept"

			response := httptest.NewRecorder()
			server.Handler.ServeHTTP(response, httptest.NewRequest(method, target, nil))

			if response.Code != http.StatusNoContent || len(check.requests) != 1 {
				t.Fatalf("status %d after %d checks, want the check's 204", response.Code, len(check.requests))
			}
			if got := check.requests[0].URL.RequestURI(); got != target {
				t.Fatalf("check saw %q, want the unaltered %q", got, target)
			}
			if logs.Len() != 0 {
				t.Fatalf("expected no transport log, got %s", logs.String())
			}
		})
	}
}

func TestNewWithRouteAvailabilityAnswersOtherInternalPathsWithNotFound(t *testing.T) {
	for _, path := range []string{
		"/internal", "/internal/", "/internal/route-availability/", "/internal/route-availability/x",
		"/internal/other", "/INTERNAL/route-availability",
	} {
		t.Run(path, func(t *testing.T) {
			check := &recordingCheck{}
			server := mustNewAvailabilityServer(t, check, silentLogger())

			response := httptest.NewRecorder()
			server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path+"?route="+validRouteID, nil))

			if response.Code != http.StatusNotFound || len(check.requests) != 0 {
				t.Fatalf("status %d after %d checks, want 404 without the check", response.Code, len(check.requests))
			}
		})
	}
}

func TestNewWithRouteAvailabilityKeepsPublicContractValidation(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		status int
	}{
		{name: "liveness", path: "/api/v1/health/live", status: http.StatusOK},
		{name: "route list", path: "/api/v1/routes", status: http.StatusOK},
		{name: "documented route 404", path: "/api/v1/routes/" + validRouteID, status: http.StatusNotFound},
		{name: "undocumented path", path: "/api/v1/unknown", status: http.StatusNotFound},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			check := &recordingCheck{}
			server := mustNewAvailabilityServer(t, check, silentLogger())

			response := httptest.NewRecorder()
			server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, testCase.path, nil))

			if response.Code != testCase.status || len(check.requests) != 0 {
				t.Fatalf("status %d after %d checks, want %d without the check", response.Code, len(check.requests), testCase.status)
			}
		})
	}

	t.Run("malformed route id", func(t *testing.T) {
		server := mustNewAvailabilityServer(t, &recordingCheck{}, silentLogger())

		served := httptest.NewRecorder()
		server.Handler.ServeHTTP(served, httptest.NewRequest(http.MethodGet, "/api/v1/routes/not-a-uuid", nil))

		assertInvalidRequest(t, served)
	})
}
