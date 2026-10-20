//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// detailCancellationOutput signals the owner when its log reaches a named
// live phase. Combined stdout/stderr use one writer and one copying goroutine.
type detailCancellationOutput struct {
	buffer  bytes.Buffer
	command *exec.Cmd
	phase   string
	sent    bool
	err     error
}

func (o *detailCancellationOutput) Write(p []byte) (int, error) {
	n, err := o.buffer.Write(p)
	if !o.sent && strings.Contains(o.buffer.String(), o.phase) {
		o.sent = true
		o.err = o.command.Process.Signal(os.Interrupt)
	}
	return n, err
}

func TestRouteExperienceDetailBrowserCancellation(t *testing.T) {
	for _, phase := range []string{"Detail smoke generation starting", "Detail smoke browser starting"} {
		t.Run(phase, func(t *testing.T) {
			f := newStagingFixture(t)
			requireDetailSmokeReservations(t, f.pool)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			previous := promotedRunID(t, ctx, f.pool)
			runCancelledDetailSmoke(t, ctx, phase)
			absent := uuid.Nil
			verifyDetailSmokeCleanup(t, f.pool, &absent)
			if current := promotedRunID(t, ctx, f.pool); !sameRunPointer(current, previous) {
				t.Fatalf("cancelled owner left pointer %v, want %v", current, previous)
			}
		})
	}
}

func runCancelledDetailSmoke(t *testing.T, ctx context.Context, phase string) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, binary, "-test.v", "-test.run=^TestRouteExperienceDetailBrowserSmoke$", "-test.timeout=110s")
	output := &detailCancellationOutput{command: cmd, phase: phase}
	cmd.Stdout, cmd.Stderr = output, output
	err = cmd.Run()
	if ctx.Err() != nil || err == nil || !output.sent || output.err != nil {
		t.Fatalf("cancel detail owner at %s: exit=%v signal=%v sent=%v deadline=%v; cleanup unconfirmed\n%s", phase, err, output.err, output.sent, ctx.Err(), output.buffer.String())
	}
	t.Logf("cancelled owner output:\n%s", output.buffer.String())
}
