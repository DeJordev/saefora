package contract_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/platform/app"
)

const forecastStatusPath = "/api/v1/forecast-status"

type forecastStatusArchive struct {
	run *time.Time
	err error
}

func (a forecastStatusArchive) PromotedRunTime(context.Context, string, string) (*time.Time, error) {
	return a.run, a.err
}

func TestForecastStatusServesDocumentedResponses(t *testing.T) {
	run := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	now := func() time.Time { return run.Add(36 * time.Hour) }
	for _, tc := range []struct {
		name    string
		archive forecastStatusArchive
		want    int
	}{
		{"promoted", forecastStatusArchive{run: &run}, http.StatusOK},
		{"empty", forecastStatusArchive{}, http.StatusOK},
		{"failure", forecastStatusArchive{err: errors.New("database details")}, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, forecastStatusPath, nil)
			result := serve(t, readyChecker{}, request, app.WithForecastStatus(tc.archive, now))
			if result.Code != tc.want {
				t.Fatalf("got status %d, want %d", result.Code, tc.want)
			}
			if err := validateResponse(t, request, result.Code, result.Header(), result.Body.Bytes()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestForecastStatusContractRejectsIncompleteRunAndInternalFields(t *testing.T) {
	for _, body := range []string{
		`{}`,
		`{"promotedRun":{"referenceTime":"2026-11-30T00:00:00Z"}}`,
		`{"promotedRun":{"referenceTime":"2026-11-30T00:00:00Z","stale":true,"id":42}}`,
	} {
		request := httptest.NewRequest(http.MethodGet, forecastStatusPath, nil)
		if err := validateResponse(t, request, http.StatusOK, contractualHeaders(), []byte(body)); err == nil {
			t.Errorf("contract accepted %s", body)
		}
	}
}
