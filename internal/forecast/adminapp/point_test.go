package adminapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
)

type pointQueryFunc func(context.Context, forecast.Point) (pointquery.Result, error)

func (f pointQueryFunc) Query(ctx context.Context, point forecast.Point) (pointquery.Result, error) {
	return f(ctx, point)
}

var forecastTestInstant = time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC)

func TestForecastPointHelpAndInvalidInputAvoidConnection(t *testing.T) {
	connect := func(context.Context) (pointQueryer, func(), error) {
		t.Fatal("point query must not connect for help or invalid input")
		return nil, nil, nil
	}
	for _, args := range [][]string{{"--help"}, {"--latitude", "91", "--longitude", "-8"}, {"--latitude", "42"}} {
		var stdout, stderr bytes.Buffer
		status := runPoint(context.Background(), args, &stdout, &stderr, connect)
		if args[0] == "--help" {
			if status != 0 || !strings.Contains(stdout.String(), "--latitude") || stderr.Len() != 0 {
				t.Fatalf("help status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
			continue
		}
		if status != exitUsage || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", args, status, stdout.String(), stderr.String())
		}
	}
}

func TestForecastPointParseErrorDoesNotEchoCoordinate(t *testing.T) {
	const canary = "42.123456"
	var stdout, stderr bytes.Buffer
	status := runPoint(context.Background(), []string{"--latitude", canary, "--longitude", "-8.654321", canary}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) {
			t.Fatal("invalid point arguments must not connect")
			return nil, nil, nil
		})
	if status != exitUsage || stdout.Len() != 0 || strings.Contains(stderr.String(), canary) {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastPointUnparseableFlagValueDoesNotEchoCoordinate(t *testing.T) {
	const canary = "42.123456x"
	var stdout, stderr bytes.Buffer
	status := runPoint(context.Background(), []string{"--latitude", canary, "--longitude", "-8"}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) {
			t.Fatal("unparseable point flags must not connect")
			return nil, nil, nil
		})
	if status != exitUsage || stdout.Len() != 0 || strings.Contains(stderr.String(), "42.123456") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastPointUnprojectableInputIsUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := runPoint(context.Background(), []string{"--latitude", "42.123456", "--longitude", "-8.654321"}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) {
			return pointQueryFunc(func(context.Context, forecast.Point) (pointquery.Result, error) {
				return pointquery.Result{}, fmt.Errorf("forecast point query: normalize point failed: %w", forecast.ErrInvalidPoint)
			}), func() {}, nil
		})
	if status != exitUsage || stdout.Len() != 0 || !strings.Contains(stderr.String(), "cannot be normalized") ||
		strings.Count(stderr.String(), `"msg":"forecast point finished"`) != 1 ||
		strings.Contains(stderr.String(), "42.123456") || strings.Contains(stderr.String(), "-8.654321") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastPointConnectionFailureIsSafeOperationalFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := runPoint(context.Background(), []string{"--latitude", "42", "--longitude", "-8"}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) {
			return nil, nil, errors.New("secret provider detail")
		})
	if status != exitFailure || stdout.Len() != 0 || strings.Contains(stderr.String(), "secret") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastPointPrintsResultAndKeepsCoordinatesOffStderr(t *testing.T) {
	center := forecast.Point{Latitude: 42.001, Longitude: -8.001}
	earlier := forecastTestInstant.Add(-2 * time.Hour)
	result := pointquery.Result{
		Model: "WRF", Grid: "1km", ModelRun: forecastTestInstant,
		Center: center,
		Values: []forecast.NumericValue{
			{Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 12, ValidInstant: forecastTestInstant, EffectivePoint: center},
			{Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 10, ValidInstant: earlier, EffectivePoint: center},
		},
		Absences: []forecast.NumericAbsence{{Cause: forecast.CauseSourceAbsent, SourceField: "snow_level", ValidInstant: forecastTestInstant}},
		Summary:  pointquery.Summary{Outcome: pointquery.OutcomeCacheFilled, Model: "WRF", Grid: "1km", ModelRun: forecastTestInstant, NumericValues: 1},
	}
	var stdout, stderr bytes.Buffer
	status := runPoint(context.Background(), []string{"--latitude", "42.000001", "--longitude", "-8.000001"}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) {
			return pointQueryFunc(func(_ context.Context, point forecast.Point) (pointquery.Result, error) {
				if point.Latitude != 42.000001 || point.Longitude != -8.000001 {
					t.Fatalf("query received wrong coordinate: %+v", point)
				}
				return result, nil
			}), func() {}, nil
		})
	if status != exitSuccess || !strings.Contains(stdout.String(), "air_temperature") || !strings.Contains(stdout.String(), "42.001000,-8.001000") ||
		!strings.Contains(stdout.String(), "horizon=2026-09-23T10:00:00Z..2026-09-23T12:00:00Z") || !strings.Contains(stdout.String(), "cause=source_absent") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	// Neither the input coordinates nor the cell centre or effective point
	// may reach stderr.
	assertStderrOmits(t, stderr.String(), "42.000001", "-8.000001", "42.001", "-8.001")
	if strings.Count(stderr.String(), "\n") != 1 || !strings.Contains(stderr.String(), `"outcome":"cache_filled"`) {
		t.Fatalf("expected one safe structured event, got %q", stderr.String())
	}
}

// assertStderrOmits fails when stderr contains any of fragments.
func assertStderrOmits(t *testing.T, stderr string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if strings.Contains(stderr, fragment) {
			t.Fatalf("stderr leaked %q: %q", fragment, stderr)
		}
	}
}

func TestForecastPointOperationalFailureIsSafe(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := runPoint(context.Background(), []string{"--latitude", "42", "--longitude", "-8"}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) {
			return pointQueryFunc(func(context.Context, forecast.Point) (pointquery.Result, error) {
				return pointquery.Result{}, errors.New("secret database URL")
			}), func() {}, nil
		})
	if status != exitFailure || stdout.Len() != 0 || strings.Contains(stderr.String(), "secret") || !strings.Contains(stderr.String(), "forecast point query failed") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastPointUncachedOutcomesAreSuccessful(t *testing.T) {
	for _, outcome := range []pointquery.Outcome{
		pointquery.OutcomeCacheHit, pointquery.OutcomeCacheFilled, pointquery.OutcomeUncachedNoRun,
		pointquery.OutcomeUncachedStaleRun, pointquery.OutcomeUncachedSolarFail,
	} {
		t.Run(string(outcome), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := runPoint(context.Background(), []string{"--latitude", "42", "--longitude", "-8"}, &stdout, &stderr,
				func(context.Context) (pointQueryer, func(), error) {
					return pointQueryFunc(func(context.Context, forecast.Point) (pointquery.Result, error) {
						return pointquery.Result{Summary: pointquery.Summary{Outcome: outcome}}, nil
					}), func() {}, nil
				})
			if status != exitSuccess || !strings.Contains(stdout.String(), "outcome: "+string(outcome)) || strings.Contains(stderr.String(), "error:") {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestForecastPointMissingConfigurationAndCancellation(t *testing.T) {
	var stdout, stderr bytes.Buffer
	missing := runPoint(context.Background(), []string{"--latitude", "42", "--longitude", "-8"}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) {
			return nil, nil, config.MissingVariableError{Variable: "METEOSIX_API_KEY"}
		})
	if missing != exitUsage || !strings.Contains(stderr.String(), "METEOSIX_API_KEY") || strings.Contains(stderr.String(), "test-key") {
		t.Fatalf("missing configuration status=%d stderr=%q", missing, stderr.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	stdout.Reset()
	stderr.Reset()
	status := runPoint(ctx, []string{"--latitude", "42.123456", "--longitude", "-8.654321"}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) {
			return pointQueryFunc(func(ctx context.Context, _ forecast.Point) (pointquery.Result, error) {
				return pointquery.Result{}, ctx.Err()
			}), func() {}, nil
		})
	if status != exitFailure || !strings.Contains(stderr.String(), `"failure_category":"canceled"`) || strings.Contains(stderr.String(), "42.123456") || strings.Contains(stderr.String(), "-8.654321") {
		t.Fatalf("canceled query status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastPointMalformedDatabaseURLIsUsageError(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://saefora:secret-password@localhost:not-a-port/saefora")
	t.Setenv("METEOSIX_API_KEY", "fc29-test-key")
	var stdout, stderr bytes.Buffer
	status := runPoint(context.Background(), []string{"--latitude", "42", "--longitude", "-8"}, &stdout, &stderr,
		func(ctx context.Context) (pointQueryer, func(), error) {
			return connectPostgresPoint(ctx, meteosix.OfficialNumericEndpoint, meteosix.OfficialSolarEndpoint, &http.Client{Timeout: time.Second})
		})
	if status != exitUsage || stdout.Len() != 0 || strings.Contains(stderr.String(), "secret-password") ||
		strings.Contains(stderr.String(), "fc29-test-key") || !strings.Contains(stderr.String(), "DATABASE_URL") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}
