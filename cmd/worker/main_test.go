package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunPrintsHelpWithoutArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run(nil, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "worker") {
		t.Fatalf("expected worker help, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "forecast") {
		t.Fatalf("expected forecast command in help, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "--help") {
		t.Fatalf("expected --help in help output, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
}

func TestRunPrintsHelpForHelpFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run([]string{"--help"}, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "worker") {
		t.Fatalf("expected worker help, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
}

func TestRunRejectsUnsupportedPositionalArgument(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run([]string{"sync"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unsupported command") {
		t.Fatalf("expected unsupported-command error, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "worker") {
		t.Fatalf("expected help with error, got %q", stderr.String())
	}
}

func TestRunRejectsUnsupportedOption(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run([]string{"--unknown"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unsupported command") {
		t.Fatalf("expected unsupported-command error, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "worker") {
		t.Fatalf("expected help with error, got %q", stderr.String())
	}
}

func TestRunRejectsShortHelpFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run([]string{"-h"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unsupported command") {
		t.Fatalf("expected unsupported-command error, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "worker") {
		t.Fatalf("expected help with error, got %q", stderr.String())
	}
}

func TestRunDispatchesForecastSyncHelpWithoutConfiguration(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("METEOSIX_API_KEY", "")
	var stdout, stderr bytes.Buffer
	status := run([]string{"forecast", "sync", "--help"}, &stdout, &stderr)
	if status != 0 || !strings.Contains(stdout.String(), "worker forecast sync") || stderr.Len() != 0 {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestRunDispatchesForecastPruneHelpWithoutConfiguration(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("METEOSIX_API_KEY", "")
	var stdout, stderr bytes.Buffer
	status := run([]string{"forecast", "prune", "--help"}, &stdout, &stderr)
	if status != 0 || !strings.Contains(stdout.String(), "DATABASE_URL only") || stderr.Len() != 0 {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestRunForecastHelpListsPrune(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run([]string{"forecast", "--help"}, &stdout, &stderr)
	if status != 0 || !strings.Contains(stdout.String(), "prune") || stderr.Len() != 0 {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestRunForecastPruneDoesNotRequireProviderCredential(t *testing.T) {
	t.Setenv("DATABASE_URL", "://not-a-database-url")
	t.Setenv("METEOSIX_API_KEY", "")
	var stdout, stderr bytes.Buffer
	status := run([]string{"forecast", "prune"}, &stdout, &stderr)
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"failure_category":"persistence"`) || strings.Contains(stderr.String(), "METEOSIX_API_KEY") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}
