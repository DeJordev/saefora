package resolve_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// Run the failure path in a child so Fatal and cleanup are exercised without
// failing the parent, and a broken setup cannot hang the full suite.
func TestSharedAdmissionRejectsEarlyExit(t *testing.T) {
	const childMarker = "SAEFORA_TEST_ADMISSION_EARLY_EXIT"
	if os.Getenv(childMarker) == "1" {
		p := serveProviders(t, nil, nil)
		// Invalid text ends both searches before any candidate request.
		holdEverySlot(t, p, searchlimit.New(), locationexperience.SearchText{})
		t.Fatal("setup unexpectedly accepted an early exit")
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-test.run=^TestSharedAdmissionRejectsEarlyExit$", "-test.timeout=5s")
	command.Env = append(os.Environ(), childMarker+"=1")
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("child did not terminate and clean up: %v\n%s", ctx.Err(), output)
	}
	if err == nil || !strings.Contains(string(output), "operation ended before all requests were held") ||
		strings.Contains(string(output), "panic:") || strings.Contains(string(output), "admission cleanup:") {
		t.Fatalf("want explicit early-exit failure with completed cleanup; got %v\n%s", err, output)
	}
}

// A cancelled setup context deterministically exercises the local watchdog's
// failure path without waiting on a real deadline.
func TestSharedAdmissionSetupStopsWhenItsContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h := &slotHolders{errs: make(chan error)}
	if err := h.waitForRequests(ctx, make(chan struct{}), 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("setup error = %v, want the setup context error", err)
	}
}
