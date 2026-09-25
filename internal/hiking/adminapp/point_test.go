package adminapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	"github.com/DeJordev/saefora/internal/hiking"
)

type fakePointQuery struct {
	result pointquery.Result
	err    error
	calls  int
}

func (f *fakePointQuery) Query(context.Context, forecast.Point) (pointquery.Result, error) {
	f.calls++
	return f.result, f.err
}

func TestRunCoordinatePrintsCenterAndClosesQuery(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	q := &fakePointQuery{result: pointquery.Result{Model: "WRF", Grid: "1km", ModelRun: now.Add(-time.Hour),
		Center: forecast.Point{Latitude: 42.701, Longitude: -8.701},
		Values: []forecast.NumericValue{{Variable: forecast.VariableAirTemperature, ValidInstant: now.Add(time.Hour), Value: 12}},
	}}
	closed := false
	var stdout, stderr bytes.Buffer
	status := runCoordinate(context.Background(), hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceCoordinate,
		Coordinate: hiking.Coordinate{Latitude: 42.7, Longitude: -8.7}}}}, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) { return q, func() { closed = true }, nil }, func() time.Time { return now })
	if status != 0 || q.calls != 1 || !closed || stderr.Len() != 0 || !strings.Contains(stdout.String(), "cell_center=42.701,-8.701") || !strings.Contains(stdout.String(), "policy=hiking-v1") || strings.Contains(stdout.String(), "42.7,-8.7") {
		t.Fatalf("status=%d calls=%d closed=%v stdout=%q stderr=%q", status, q.calls, closed, stdout.String(), stderr.String())
	}
}

func TestRunCoordinateReportsSafeFailures(t *testing.T) {
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.7, Longitude: -8.7}}}}
	for _, tc := range []struct {
		err  error
		code int
		text string
	}{
		{config.MissingVariableError{Variable: "METEOSIX_API_KEY"}, 2, "METEOSIX_API_KEY"},
		{errInvalidProviderConfig, 2, "provider configuration"},
		{errInvalidPointDatabaseURL, 2, "DATABASE_URL"},
		{errors.New("postgres://secret-host"), 1, "hiking evaluation failed"},
	} {
		var stdout, stderr bytes.Buffer
		status := runCoordinate(context.Background(), request, &stdout, &stderr,
			func(context.Context) (pointQueryer, func(), error) { return nil, nil, tc.err }, time.Now)
		if status != tc.code || stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.text) || strings.Contains(stderr.String(), "secret-host") {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
		}
	}

}

func TestRunCoordinateReportsSafeQueryFailures(t *testing.T) {
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.7, Longitude: -8.7}}}}
	q := &fakePointQuery{err: errors.New("https://secret-provider/42.7,-8.7")}
	var stdout, stderr bytes.Buffer
	status := runCoordinate(context.Background(), request, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) { return q, func() {}, nil }, time.Now)
	if status != 1 || stdout.Len() != 0 || strings.Contains(stderr.String(), "secret-provider") {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	q.err = nil
	stderr.Reset()
	status = runCoordinate(context.Background(), request, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) { return q, func() {}, nil }, time.Now)
	if status != 1 || !strings.Contains(stderr.String(), "no_usable_run") {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
}

func TestRunCoordinateMapsInvalidPointAndCancellation(t *testing.T) {
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.7, Longitude: -8.7}}}}
	q := &fakePointQuery{err: forecast.ErrInvalidPoint}
	var stdout, stderr bytes.Buffer
	status := runCoordinate(context.Background(), request, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) { return q, func() {}, nil }, time.Now)
	if status != 2 || !strings.Contains(stderr.String(), "point") || stdout.Len() != 0 {
		t.Fatalf("invalid point status=%d stderr=%q", status, stderr.String())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	stderr.Reset()
	status = runCoordinate(ctx, request, &stdout, &stderr,
		func(context.Context) (pointQueryer, func(), error) { return nil, nil, ctx.Err() }, time.Now)
	if status != 1 || !strings.Contains(stderr.String(), "hiking evaluation failed") {
		t.Fatalf("cancellation status=%d stderr=%q", status, stderr.String())
	}
}

func TestConnectPointRequiresProviderKeyAndRejectsMalformedDatabaseURL(t *testing.T) {
	client := &http.Client{Timeout: time.Second}
	t.Setenv("DATABASE_URL", "postgres://user@127.0.0.1:1/saefora")
	t.Setenv("METEOSIX_API_KEY", "")
	_, _, err := connectPoint(context.Background(), meteosix.OfficialNumericEndpoint, meteosix.OfficialSolarEndpoint, client)
	var missing config.MissingVariableError
	if !errors.As(err, &missing) || missing.Variable != "METEOSIX_API_KEY" {
		t.Fatalf("missing key error = %v", err)
	}
	t.Setenv("METEOSIX_API_KEY", "test-only-key")
	t.Setenv("DATABASE_URL", "postgres://secret-host/%")
	_, _, err = connectPoint(context.Background(), meteosix.OfficialNumericEndpoint, meteosix.OfficialSolarEndpoint, client)
	if !errors.Is(err, errInvalidPointDatabaseURL) || strings.Contains(err.Error(), "secret-host") {
		t.Fatalf("malformed URL error = %v", err)
	}
}
