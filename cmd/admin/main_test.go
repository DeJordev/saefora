package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRunPrintsHelpWithoutArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), nil, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "admin") {
		t.Fatalf("expected admin help, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "hiking") {
		t.Fatalf("expected hiking command in help, got %q", stdout.String())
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

	status := run(context.Background(), []string{"--help"}, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "admin") {
		t.Fatalf("expected admin help, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
}

func TestRunRejectsUnsupportedPositionalArgument(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), []string{"catalogue"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unsupported command") {
		t.Fatalf("expected unsupported-command error, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "admin") {
		t.Fatalf("expected help with error, got %q", stderr.String())
	}
}

func TestRunRejectsUnsupportedOption(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), []string{"--unknown"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unsupported command") {
		t.Fatalf("expected unsupported-command error, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "admin") {
		t.Fatalf("expected help with error, got %q", stderr.String())
	}
}

func TestRunRejectsShortHelpFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), []string{"-h"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unsupported command") {
		t.Fatalf("expected unsupported-command error, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "admin") {
		t.Fatalf("expected help with error, got %q", stderr.String())
	}
}

func TestRunDelegatesForecastCommandsToAdminApp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), []string{"forecast", "--help"}, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "target register") || !strings.Contains(stdout.String(), "target list") {
		t.Fatalf("expected the forecast target help delegated from adminapp, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
}

func TestRunAdvertisesForecastInTopLevelHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), nil, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "forecast") {
		t.Fatalf("expected the forecast command advertised in top-level help, got %q", stdout.String())
	}
}

func TestRunDelegatesHikingHelpWithoutConfiguration(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, "hiking"},
		{[]string{"hiking", "--help"}, "evaluate"},
		{[]string{"hiking", "evaluate", "--help"}, "--target-revision"},
	} {
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), tc.args, &stdout, &stderr)
		if status != 0 || !strings.Contains(stdout.String(), tc.want) || stderr.Len() != 0 {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", tc.args, status, stdout.String(), stderr.String())
		}
	}
}

func TestRunAdvertisesRouteInTopLevelHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), nil, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "route") {
		t.Fatalf("expected the route command advertised in top-level help, got %q", stdout.String())
	}
}

func TestRunDelegatesRouteHelpWithoutConfiguration(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, "route"},
		{[]string{"route", "--help"}, "import"},
		{[]string{"route", "import", "--help"}, "--gpx"},
		{[]string{"route", "inspect", "--help"}, "--route-id"},
	} {
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), tc.args, &stdout, &stderr)
		if status != 0 || !strings.Contains(stdout.String(), tc.want) || stderr.Len() != 0 {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", tc.args, status, stdout.String(), stderr.String())
		}
	}
}

func TestRunRoutesSyncRoutesToRouteSourcing(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if status := run(context.Background(), []string{"route", "sync-routes", "--help"}, &stdout, &stderr); status != 0 ||
		!strings.HasPrefix(stdout.String(), "Usage: admin route sync-routes [--source osm|xunta]") {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout.String(), stderr.String())
	}
	stdout.Reset()
	if status := run(context.Background(), []string{"route", "sync-routes", "--source", "xunta", "--dataset", "0048"}, &stdout, &stderr); status != 2 ||
		!strings.Contains(stderr.String(), "--dataset must be one of") {
		t.Fatalf("status %d, stderr %q", status, stderr.String())
	}
	stdout.Reset()
	if status := run(context.Background(), []string{"route", "--help"}, &stdout, &stderr); status != 0 ||
		!strings.Contains(stdout.String(), "sync-routes        [--source osm|xunta] [--dataset NNNN] [--max-new N]") {
		t.Fatalf("route help lacks sync-routes: %q", stdout.String())
	}
}
