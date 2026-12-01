package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/health"

	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

func TestForecastStatusFailsClosedWithoutArchive(t *testing.T) {
	server, err := httpserver.New("", NewHandler(readyChecker{}, nil, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/forecast-status", nil))
	if response.Code != http.StatusInternalServerError || response.Header().Get("Cache-Control") != "no-store" ||
		strings.TrimSpace(response.Body.String()) != `{"status":"error"}` {
		t.Fatalf("got %d %v %s", response.Code, response.Header(), response.Body.String())
	}
}

func TestForecastStatusReportsArchiveIndependentlyOfReadiness(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	exact := now.Add(-36 * time.Hour)
	old := exact.Add(-time.Second)
	for _, tc := range []struct {
		name      string
		run       *time.Time
		readErr   error
		check     health.DependencyChecker
		wantReady int
		wantCode  int
		wantBody  string
	}{
		{"exact threshold", &exact, nil, readyChecker{}, 200, 200, `{"promotedRun":{"referenceTime":"2026-11-30T00:00:00Z","stale":false}}`},
		{"older than threshold", &old, nil, readyChecker{}, 200, 200, `{"promotedRun":{"referenceTime":"2026-11-29T23:59:59Z","stale":true}}`},
		{"no promoted run", nil, nil, readyChecker{}, 200, 200, `{"promotedRun":null}`},
		{"archive failure", nil, errors.New("private database failure"), readyChecker{}, 200, 500, `{"status":"error"}`},
		{"readiness failure", &exact, nil, &fakeChecker{}, 503, 200, `{"promotedRun":{"referenceTime":"2026-11-30T00:00:00Z","stale":false}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := promotedRunReaderFunc(func(_ context.Context, model, grid string) (*time.Time, error) {
				if model != "WRF" || grid != "1km" {
					t.Fatalf("read %s/%s", model, grid)
				}
				return tc.run, tc.readErr
			})
			handler := NewHandler(tc.check, nil, nil, WithForecastStatus(reader, func() time.Time { return now }))
			server, err := httpserver.New("", handler, nil)
			if err != nil {
				t.Fatal(err)
			}
			ready := httptest.NewRecorder()
			server.Handler.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/api/v1/health/ready", nil))
			if ready.Code != tc.wantReady {
				t.Fatalf("readiness = %d, want %d", ready.Code, tc.wantReady)
			}
			status := httptest.NewRecorder()
			server.Handler.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/v1/forecast-status", nil))
			if status.Code != tc.wantCode || status.Header().Get("Cache-Control") != "no-store" ||
				strings.TrimSpace(status.Body.String()) != tc.wantBody {
				t.Fatalf("forecast status = %d %v %s", status.Code, status.Header(), status.Body.String())
			}
		})
	}
}

type promotedRunReaderFunc func(context.Context, string, string) (*time.Time, error)

func (f promotedRunReaderFunc) PromotedRunTime(ctx context.Context, model, grid string) (*time.Time, error) {
	return f(ctx, model, grid)
}
