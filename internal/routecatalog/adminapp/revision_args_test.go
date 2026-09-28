package adminapp

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// revisionCommand describes one command addressed to an exact revision: the
// extra arguments that make an invocation valid apart from the revision flags.
type revisionCommand struct {
	name  string
	extra []string
}

func revisionCommands(t *testing.T) []revisionCommand {
	t.Helper()
	return []revisionCommand{
		{name: "readiness"},
		{name: "edit", extra: []string{"--file", writeJSONFile(t, `{"name_gl":"x"}`)}},
		{name: "duplicates"},
		{name: "resolve-duplicate", extra: []string{"--actor", "editora", "--decision", writeJSONFile(t, existingRouteDecision())}},
		{name: "validate", extra: []string{"--actor", "editora"}},
		{name: "approve", extra: []string{"--actor", "editora"}},
		{name: "reject", extra: []string{"--actor", "editora", "--reason", "fix attribution"}},
		{name: "correct"},
	}
}

func (c revisionCommand) args(routeID, revision string, more ...string) []string {
	args := []string{c.name}
	if routeID != "" {
		args = append(args, "--route-id", routeID)
	}
	if revision != "" {
		args = append(args, "--revision", revision)
	}
	args = append(args, c.extra...)
	return append(args, more...)
}

func refuseConnect(t *testing.T) connectFunc {
	return func(context.Context) (services, func(), error) {
		t.Fatal("argument errors must not open the database")
		return services{}, nil, nil
	}
}

func TestRevisionCommands_HelpNeedsNoDatabase(t *testing.T) {
	for _, cmd := range revisionCommands(t) {
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), []string{cmd.name, "--help"}, &stdout, &stderr, refuseConnect(t))
		want := "Usage: admin route " + cmd.name + " --route-id <UUID> --revision <number>"
		if status != 0 || !strings.Contains(stdout.String(), want) || stderr.Len() != 0 {
			t.Fatalf("%s help: status=%d stdout=%q stderr=%q", cmd.name, status, stdout.String(), stderr.String())
		}
	}
}

func TestRevisionCommands_InvalidArgumentsPrintUsage(t *testing.T) {
	validID := uuid.New().String()
	tooLarge := fmt.Sprintf("%d", int64(math.MaxInt32)+1)
	for _, cmd := range revisionCommands(t) {
		for _, tc := range []struct {
			name string
			args []string
			want string
		}{
			{"missing route", cmd.args("", "1"), "--route-id and --revision are required"},
			{"missing revision", cmd.args(validID, ""), "--route-id and --revision are required"},
			{"malformed route", cmd.args("not-a-uuid", "1"), "invalid route-id UUID"},
			{"revision text", cmd.args(validID, "abc"), "revision number must be between 1 and 2147483647"},
			{"revision zero", cmd.args(validID, "0"), "revision number must be between 1 and 2147483647"},
			{"revision too large", cmd.args(validID, tooLarge), "revision number must be between 1 and 2147483647"},
			{"unknown flag", cmd.args(validID, "1", "--unknown"), "flag provided but not defined: -unknown"},
			{"missing flag value", cmd.args(validID, "1", "--revision"), "flag needs an argument: -revision"},
			{"positional extra", cmd.args(validID, "1", "extra"), "unexpected positional arguments"},
		} {
			t.Run(cmd.name+"/"+tc.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				status := run(context.Background(), tc.args, &stdout, &stderr, refuseConnect(t))
				if status != 2 || stdout.Len() != 0 {
					t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
				}
				assertContainsSubstrings(t, stderr.String(), []string{
					"error: " + tc.want + "\n",
					"Usage: admin route " + cmd.name + " ",
				})
			})
		}
	}
}

func TestRevisionCommands_UnknownFlagCannotForgeOutputLine(t *testing.T) {
	for _, cmd := range revisionCommands(t) {
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), cmd.args(uuid.NewString(), "1", "--bad\nstate: approved"),
			&stdout, &stderr, refuseConnect(t))
		if status != 2 || stdout.Len() != 0 ||
			!strings.HasPrefix(stderr.String(), "error: flag provided but not defined: -bad\\nstate: approved\n") {
			t.Fatalf("%s: status=%d stdout=%q stderr=%q", cmd.name, status, stdout.String(), stderr.String())
		}
	}
}

func TestRevisionCommands_ConnectionFailureIsOperational(t *testing.T) {
	failing := func(context.Context) (services, func(), error) {
		return services{}, nil, fmt.Errorf("dial postgres://u:secretpw@db-host: %w", errDatabaseConnection)
	}
	for _, cmd := range revisionCommands(t) {
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), cmd.args(uuid.New().String(), "1"), &stdout, &stderr, failing)
		if status != 1 || stderr.String() != "error: could not connect to database\n" || stdout.Len() != 0 {
			t.Fatalf("%s: status=%d stdout=%q stderr=%q", cmd.name, status, stdout.String(), stderr.String())
		}
	}
}

// decisionCommands are the revision commands that record an audited decision.
func decisionCommands(t *testing.T) []revisionCommand {
	t.Helper()
	return []revisionCommand{
		{name: "resolve-duplicate", extra: []string{"--decision", writeJSONFile(t, existingRouteDecision())}},
		{name: "validate"},
		{name: "approve"},
		{name: "reject", extra: []string{"--reason", "fix attribution"}},
	}
}

func TestDecisionCommands_RequireANonblankActor(t *testing.T) {
	validID := uuid.New().String()
	for _, cmd := range decisionCommands(t) {
		for _, tc := range []struct {
			name  string
			actor []string
			want  string
		}{
			{"missing", nil, "--actor is required"},
			{"empty", []string{"--actor", ""}, "--actor is required"},
			{"blank", []string{"--actor", " \t\n"}, "--actor must not be blank"},
		} {
			t.Run(cmd.name+"/"+tc.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				status := run(context.Background(), cmd.args(validID, "1", tc.actor...), &stdout, &stderr, refuseConnect(t))
				if status != 2 || stdout.Len() != 0 {
					t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
				}
				assertContainsSubstrings(t, stderr.String(), []string{"error: " + tc.want + "\n", "Usage: admin route " + cmd.name + " "})
			})
		}
	}
}

func TestResolveDuplicate_RequiresADecisionFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	args := []string{"resolve-duplicate", "--route-id", uuid.New().String(), "--revision", "1", "--actor", "editora"}
	status := run(context.Background(), args, &stdout, &stderr, refuseConnect(t))
	if status != 2 || !strings.Contains(stderr.String(), "error: --decision is required\n") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}
