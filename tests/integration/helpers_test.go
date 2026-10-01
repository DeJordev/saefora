//go:build integration

package integration_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/DeJordev/saefora/db/migrations"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/database"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

const (
	livePath  = "/api/v1/health/live"
	readyPath = "/api/v1/health/ready"

	liveBody        = `{"status":"live"}`
	readyBody       = `{"status":"ready"}`
	unavailableBody = `{"status":"unavailable"}`
)

// unavailableResponseHeaders is the complete set of headers the generated 503
// carries in process. Asserting the exact set is stronger than a denylist of
// forbidden substrings: it fails on any header a future change introduces,
// whatever that header happens to be called.
var unavailableResponseHeaders = []string{"Cache-Control", "Content-Type"}

func silentLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func expectedVersion(t *testing.T) int64 {
	t.Helper()

	version, err := migrations.ExpectedVersion()
	if err != nil {
		t.Fatalf("resolve expected migration version: %v", err)
	}
	return version
}

func newHealthHandler(t *testing.T, databaseURL string, version int64) http.Handler {
	t.Helper()

	pool, err := database.NewPool(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("create API database pool: %v", err)
	}
	checker := database.NewForPool(pool, version)
	t.Cleanup(checker.Close)
	store := postgres.NewStore(pool)
	routes := publicroute.NewUseCase(store, time.Now)
	list := publicroute.NewListUseCase(store, time.Now)

	server, err := httpserver.New("", app.NewHandler(checker, routes, list), silentLogger())
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	return server.Handler
}

// reserveClosedAddr returns a loopback address that nothing is listening on.
// Another process could claim the port between Close and use; the window is tiny
// and the suite is local-only, so the race is accepted deliberately. Callers that
// start a process on the address must detect an early exit rather than blaming a
// timeout.
func reserveClosedAddr(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve loopback address: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release reserved address: %v", err)
	}
	return addr
}

func unreachableDatabaseURL(t *testing.T) string {
	t.Helper()

	return "postgres://saefora:development-only@" + reserveClosedAddr(t) + "/saefora?sslmode=disable"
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

// assertUnavailable asserts the full contractual shape of a 503, including that
// it carries no header beyond the documented set.
func assertUnavailable(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()

	assertHealthResponse(t, response, http.StatusServiceUnavailable, unavailableBody)
	assertExactHeaders(t, response.Header(), unavailableResponseHeaders)
}

func assertExactHeaders(t *testing.T, header http.Header, want []string) {
	t.Helper()

	got := make([]string, 0, len(header))
	for name := range header {
		got = append(got, name)
	}
	sort.Strings(got)

	wantSorted := slices.Clone(want)
	sort.Strings(wantSorted)

	if !slices.Equal(got, wantSorted) {
		t.Fatalf("expected headers %v, got %v", wantSorted, got)
	}
}
