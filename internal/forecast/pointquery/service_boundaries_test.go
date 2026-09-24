package pointquery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

var boundaryCenter = forecast.Point{Longitude: -8.5, Latitude: 43.2}

func boundaryNumeric() forecast.NumericForecast {
	return forecast.NumericForecast{Model: "WRF", Grid: "1km", ModelRun: time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC), RawResponse: []byte(`{}`)}
}

// assertSafeOperation checks err is the sanitized failure of operation.
func assertSafeOperation(t *testing.T, err error, operation string) {
	t.Helper()
	var safe interface{ Operation() string }
	if !errors.As(err, &safe) || safe.Operation() != operation {
		t.Fatalf("expected safe %q failure, got %v", operation, err)
	}
}

func TestQueryRejectsAnUnusableServiceOrContext(t *testing.T) {
	configured := NewService(&gridFake{}, &numericFake{}, &solarFake{}, &observerFake{}, &cacheFake{}, time.Now)
	unconfigured := NewService(nil, &numericFake{}, &solarFake{}, &observerFake{}, &cacheFake{}, time.Now)
	var missing *Service
	cases := []struct {
		name    string
		service *Service
		ctx     context.Context
		want    string
	}{
		{"nil context", configured, nil, "context is required"},
		{"missing dependency", unconfigured, context.Background(), "dependencies are not configured"},
		{"nil service", missing, context.Background(), "dependencies are not configured"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.service.Query(tc.ctx, boundaryCenter)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestQuerySanitizesNormalizationFailures(t *testing.T) {
	gridErr := errors.New("postgis detail")
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		name string
		ctx  context.Context
		grid *gridFake
		want error
	}{
		{"normalizer error", context.Background(), &gridFake{err: gridErr}, gridErr},
		{"canceled during normalization", canceled, &gridFake{cell: forecast.PointGridCell{Center: boundaryCenter}}, context.Canceled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			numeric := &numericFake{}
			service := NewService(tc.grid, numeric, &solarFake{}, &observerFake{}, &cacheFake{}, time.Now)

			_, err := service.Query(tc.ctx, boundaryCenter)
			assertSafeOperation(t, err, "normalize point")
			if !errors.Is(err, tc.want) || numeric.calls != 0 {
				t.Fatalf("expected cause %v before any fetch, got %v after %d fetches", tc.want, err, numeric.calls)
			}
		})
	}
}

func TestQueryRejectsAnUnsupportedProviderRun(t *testing.T) {
	response := boundaryNumeric()
	response.Grid = "4km"
	observer := &observerFake{}
	service := NewService(&gridFake{cell: forecast.PointGridCell{Center: boundaryCenter}}, &numericFake{response: response}, &solarFake{}, observer, &cacheFake{}, time.Now)

	_, err := service.Query(context.Background(), boundaryCenter)
	if err == nil || !strings.Contains(err.Error(), "unsupported run identity") || observer.calls != 0 {
		t.Fatalf("expected unsupported identity before observation, got %v after %d observations", err, observer.calls)
	}
}

func TestQueryStopsWhenObservationFails(t *testing.T) {
	observeErr := errors.New("observer detail")
	cases := []struct {
		name     string
		observer func(cancel context.CancelFunc) *observerFake
		check    func(t *testing.T, err error)
	}{
		{"observer error", func(context.CancelFunc) *observerFake { return &observerFake{err: observeErr} }, func(t *testing.T, err error) {
			assertSafeOperation(t, err, "observe forecast run")
			if !errors.Is(err, observeErr) {
				t.Fatalf("expected observer cause, got %v", err)
			}
		}},
		{"canceled during observation", func(cancel context.CancelFunc) *observerFake {
			return &observerFake{afterCall: cancel, observation: forecast.PointRunObservation{CandidateRunID: 2, ObservedRunID: 2}}
		}, func(t *testing.T, err error) {
			assertSafeOperation(t, err, "observe forecast run")
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
		}},
		{"invalid observed run", func(context.CancelFunc) *observerFake {
			return &observerFake{observation: forecast.PointRunObservation{CandidateRunID: 0, ObservedRunID: 2}}
		}, func(t *testing.T, err error) {
			if err == nil || !strings.Contains(err.Error(), "observed run identity is invalid") {
				t.Fatalf("expected invalid identity, got %v", err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			solar, cache := &solarFake{}, &cacheFake{}
			service := NewService(&gridFake{cell: forecast.PointGridCell{Center: boundaryCenter}}, &numericFake{response: boundaryNumeric()}, solar, tc.observer(cancel), cache, time.Now)

			_, err := service.Query(ctx, boundaryCenter)
			tc.check(t, err)
			if solar.calls != 0 || len(cache.filled) != 0 {
				t.Fatalf("expected no solar fetch or fill, got %d fetches and %d fills", solar.calls, len(cache.filled))
			}
		})
	}
}
