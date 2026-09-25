package adminapp

import (
	"bytes"
	"context"
	"errors"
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
}

func (f *fakeCurrentReader) ReadCurrent(_ context.Context, _, _ string, _ []forecast.TargetRevisionID) (reads.Snapshot, error) {
	f.calls++
	return f.snapshot, f.err
}

func TestEvaluateRejectsArgumentsBeforeConnection(t *testing.T) {
	for _, args := range [][]string{{"--duration", "2"}, {"--duration", "0", "--target-revision", "1"}, {"--duration", "2", "--target-revision", "1", "--target-revision", "1"}} {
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
