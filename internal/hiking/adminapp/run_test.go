package adminapp

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/reads"
)

type fakeCurrentReader struct {
	snapshot reads.Snapshot
	err      error
	calls    int
	ids      []forecast.TargetRevisionID
}

func (f *fakeCurrentReader) ReadCurrent(_ context.Context, _, _ string, ids []forecast.TargetRevisionID) (reads.Snapshot, error) {
	f.calls++
	f.ids = append([]forecast.TargetRevisionID(nil), ids...)
	return f.snapshot, f.err
}

func TestEvaluateRejectsArgumentsBeforeConnection(t *testing.T) {
	for _, args := range [][]string{{"--duration", "2"}, {"--duration", "0", "--target-revision", "1"}, {"--duration", "13", "--target-revision", "1", "--target-revision", "1"}} {
		var stdout, stderr bytes.Buffer
		connected := false
		status := runEvaluate(context.Background(), args, &stdout, &stderr, func(context.Context) (currentReader, func(), error) {
			connected = true
			return nil, nil, nil
		}, time.Now)
		if status != 2 || connected || stdout.Len() != 0 || !strings.Contains(stderr.String(), "Usage:") {
			t.Fatalf("args=%v status=%d connected=%v stdout=%q stderr=%q", args, status, connected, stdout.String(), stderr.String())
		}
	}
}

func TestEvaluateHelpFlagsPrintHelpWithoutConnection(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"--duration", "1", "--help"}} {
		var stdout, stderr bytes.Buffer
		connected := false
		status := runEvaluate(context.Background(), args, &stdout, &stderr, func(context.Context) (currentReader, func(), error) {
			connected = true
			return nil, nil, nil
		}, time.Now)
		if status != 0 || connected || !strings.Contains(stdout.String(), "Usage:") || stderr.Len() != 0 {
			t.Fatalf("args=%v status=%d connected=%v stdout=%q stderr=%q", args, status, connected, stdout.String(), stderr.String())
		}
	}
}

func TestEvaluateMapsReadErrorsWithoutLeakingDetails(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
		text string
	}{
		{reads.ErrUnknownTargetRevision, 2, "unknown_target_revision"},
		{reads.ErrNoPromotedRun, 1, "no_promoted_run"},
		{errors.New("postgres://secret-host/password"), 1, "hiking evaluation failed"},
	} {
		reader := &fakeCurrentReader{err: tc.err}
		closed := false
		var stdout, stderr bytes.Buffer
		status := runEvaluate(context.Background(), []string{"--duration", "1", "--target-revision", "7"}, &stdout, &stderr,
			func(context.Context) (currentReader, func(), error) { return reader, func() { closed = true }, nil }, time.Now)
		if status != tc.code || reader.calls != 1 || !closed || stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.text) || strings.Contains(stderr.String(), "secret-host") {
			t.Fatalf("status=%d calls=%d closed=%v stdout=%q stderr=%q", status, reader.calls, closed, stdout.String(), stderr.String())
		}
	}
}

func TestEvaluatePrintsSuccessfulResultAndClosesReader(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	run := now.Add(-12 * time.Hour)
	reader := &fakeCurrentReader{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run,
		Series: []reads.Series{{TargetRevision: 7, Model: "WRF", Grid: "1km", ModelRun: run,
			RequestedPoint: forecast.Point{Latitude: 42, Longitude: -8},
			Values:         []forecast.NumericValue{{Variable: forecast.VariableAirTemperature, ValidInstant: now.Add(time.Hour), Value: 12}}}}}}
	closed := false
	var stdout, stderr bytes.Buffer
	status := runEvaluate(context.Background(), []string{"--duration", "1", "--target-revision", "7@900"}, &stdout, &stderr,
		func(context.Context) (currentReader, func(), error) { return reader, func() { closed = true }, nil }, func() time.Time { return now })
	if status != 0 || reader.calls != 1 || !closed || stderr.Len() != 0 || !strings.Contains(stdout.String(), "policy=hiking-v1") || !strings.Contains(stdout.String(), "revision=7") || !strings.Contains(stdout.String(), "altitude=900 m") || !strings.Contains(stdout.String(), "category=incomplete") {
		t.Fatalf("status=%d calls=%d closed=%v stdout=%q stderr=%q", status, reader.calls, closed, stdout.String(), stderr.String())
	}
}

func TestEvaluateConfigurationFailureDoesNotLeakURL(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := runEvaluate(context.Background(), []string{"--duration", "1", "--target-revision", "7"}, &stdout, &stderr,
		func(context.Context) (currentReader, func(), error) {
			return nil, nil, errors.New("postgres://secret-host/password")
		}, time.Now)
	if status != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "DATABASE_URL") || strings.Contains(stderr.String(), "secret-host") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestEvaluateAcceptsFiveRevisionsInCallerOrder(t *testing.T) {
	run := time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	reader := &fakeCurrentReader{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run}}
	args := []string{"--duration", "1"}
	for _, id := range []forecast.TargetRevisionID{9, 3, 7, 2, 5} {
		args = append(args, "--target-revision", strconv.FormatInt(int64(id), 10))
		reader.snapshot.Series = append(reader.snapshot.Series, reads.Series{TargetRevision: id, Model: "WRF", Grid: "1km", ModelRun: run})
	}
	var stdout, stderr bytes.Buffer
	status := runEvaluate(context.Background(), args, &stdout, &stderr,
		func(context.Context) (currentReader, func(), error) { return reader, func() {}, nil }, func() time.Time { return run.Add(10 * time.Hour) })
	if status != 0 || reader.calls != 1 || len(reader.ids) != 5 || reader.ids[0] != 9 || reader.ids[4] != 5 || !strings.Contains(stdout.String(), "empty: no_horizon") || stderr.Len() != 0 {
		t.Fatalf("status=%d calls=%d ids=%v stdout=%q stderr=%q", status, reader.calls, reader.ids, stdout.String(), stderr.String())
	}
}

func TestConnectReaderRejectsMalformedDatabaseURLSafely(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://secret-host/%")
	_, _, err := connectReader(context.Background())
	if err == nil || strings.Contains(err.Error(), "secret-host") {
		t.Fatalf("error = %v", err)
	}
}

func TestConnectReaderDoesNotRequireProviderKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user@127.0.0.1:1/saefora")
	t.Setenv("METEOSIX_API_KEY", "")
	reader, closeReader, err := connectReader(context.Background())
	if err != nil || reader == nil {
		t.Fatalf("reader=%v error=%v", reader, err)
	}
	closeReader()
}

func TestEvaluateTreatsConnectionCancellationAsOperationalFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	status := runEvaluate(ctx, []string{"--duration", "1", "--target-revision", "7"}, &stdout, &stderr,
		func(context.Context) (currentReader, func(), error) { return nil, nil, context.Canceled }, time.Now)
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "hiking evaluation failed") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}
