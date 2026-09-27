package adminapp

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRun_HelpWithoutArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := Run(context.Background(), nil, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "admin route") {
		t.Fatalf("expected admin route in help, got %q", out)
	}
	if !strings.Contains(out, "import") || !strings.Contains(out, "inspect") {
		t.Fatalf("expected import and inspect commands advertised, got %q", out)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr, got %q", stderr.String())
	}
}

func TestRun_HelpAdvertisesEveryCommand(t *testing.T) {
	var stdout bytes.Buffer
	printRouteHelp(&stdout)
	for name := range routeCommands {
		if !strings.Contains(stdout.String(), "\n  "+name+" ") {
			t.Errorf("route help does not advertise %q: %q", name, stdout.String())
		}
	}
}

func TestRun_HelpFlags(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, "Usage: admin route <command>"},
		{[]string{"import", "--help"}, "Usage: admin route import --gpx <file> --source <description>"},
		{[]string{"inspect", "--help"}, "Usage: admin route inspect --route-id <UUID> --revision <number>"},
	} {
		var stdout, stderr bytes.Buffer
		status := Run(context.Background(), tc.args, &stdout, &stderr)
		if status != 0 {
			t.Fatalf("args=%v expected status 0, got %d; stderr=%q", tc.args, status, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.want) {
			t.Fatalf("args=%v expected stdout to contain %q, got %q", tc.args, tc.want, stdout.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("args=%v expected no stderr, got %q", tc.args, stderr.String())
		}
	}
}

func TestRun_UnsupportedCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := Run(context.Background(), []string{"unknown"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unsupported route command") {
		t.Fatalf("expected unsupported route command in stderr, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "Usage: admin route <command>") {
		t.Fatalf("expected usage in stderr, got %q", stderr.String())
	}
}

func assertContainsSubstrings(t *testing.T, s string, subs []string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Fatalf("expected output to contain %q, got %q", sub, s)
		}
	}
}

func assertForbiddenSubstrings(t *testing.T, s string, subs []string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Fatalf("forbidden substring %q leaked in output: %q", sub, s)
		}
	}
}

// connectWith returns a connectFunc that serves svc without a database.
func connectWith(svc services) connectFunc {
	return func(context.Context) (services, func(), error) {
		return svc, func() {}, nil
	}
}
