//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// requestDeadline expires only when its owning test reaches the intended
// stage. Derived production contexts propagate DeadlineExceeded normally;
// there is no wall-clock timer that can expire during setup.
type requestDeadline struct{ done chan struct{} }

func (c *requestDeadline) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *requestDeadline) Done() <-chan struct{}       { return c.done }
func (c *requestDeadline) Value(any) any               { return nil }
func (c *requestDeadline) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func newRequestDeadline(t *testing.T) (*requestDeadline, func()) {
	t.Helper()
	ctx := &requestDeadline{done: make(chan struct{})}
	var once sync.Once
	expire := func() { once.Do(func() { close(ctx.done) }) }
	t.Cleanup(expire)
	return ctx, expire
}

func assertDeadlineAt(t *testing.T, f stagingFixture, start time.Time, stage interruptionStage, routeID uuid.UUID) {
	t.Helper()
	requestCtx, expire := newRequestDeadline(t)
	reached := false
	stages := stagesFor(t, f, stage, routeID, func(ctx context.Context) {
		if err := ctx.Err(); err != nil {
			t.Fatalf("deadline at %s reached after interruption: %v", stage.name, err)
		}
		reached = true
		expire()
		<-ctx.Done()
	})
	var logs bytes.Buffer
	recorder := httptest.NewRecorder()
	request := serveEvaluationWithin(requestCtx, stagedEvaluationAPI(t, f.pool, start, nil, stages, &logs), routeID, recorder)
	if !reached {
		t.Fatalf("deadline at %s never reached its intended stage", stage.name)
	}
	wantEvaluations := 1
	if stage.retry {
		wantEvaluations = 2
	}
	if len(stages.evaluations) != wantEvaluations {
		t.Errorf("deadline at %s: %d evaluations, want %d with no work after expiry", stage.name, len(stages.evaluations), wantEvaluations)
	}
	assertGenericDeadlineError(t, "deadline at "+stage.name, request, recorder, &logs)
	if stages.checks != stage.checks {
		t.Errorf("deadline at %s: %d final checks, want %d", stage.name, stages.checks, stage.checks)
	}
}
