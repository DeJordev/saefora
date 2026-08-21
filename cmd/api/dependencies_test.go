package main_test

import (
	"os/exec"
	"path"
	"strings"
	"testing"
)

const openAPIParser = "github.com/getkin/kin-openapi"

// The API binary validates every documented request against the embedded
// contract before it reaches a handler, so it links an OpenAPI parser on
// purpose. Asserting it keeps the cost visible and fails loudly if runtime
// validation is ever dropped without a decision.
func TestAPICommandLinksOpenAPIParser(t *testing.T) {
	if !linksOpenAPIParser(t, ".") {
		t.Fatalf("expected cmd/api to link %s for runtime contract validation", openAPIParser)
	}
}

// A command that does not serve the contract never reads the specification, so
// it must not carry a parser. Keeping the embedded specification in its own
// package instead of internal/generated is what makes that possible.
func TestNonServingCommandsDoNotLinkOpenAPIParser(t *testing.T) {
	commands := nonServingCommands(t)
	if len(commands) == 0 {
		t.Skip("no non-serving command exists yet; Task 8 adds cmd/worker and cmd/admin")
	}

	for _, command := range commands {
		t.Run(path.Base(command), func(t *testing.T) {
			if linksOpenAPIParser(t, command) {
				t.Fatalf("expected %s not to link %s", command, openAPIParser)
			}
		})
	}
}

func linksOpenAPIParser(t *testing.T, pattern string) bool {
	t.Helper()

	output, err := exec.Command("go", "list", "-deps", pattern).CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps %s: %v: %s", pattern, err, output)
	}

	for _, dependency := range strings.Fields(string(output)) {
		if strings.HasPrefix(dependency, openAPIParser) {
			return true
		}
	}
	return false
}

// nonServingCommands returns every command package under cmd/ except this one.
func nonServingCommands(t *testing.T) []string {
	t.Helper()

	output, err := exec.Command("go", "list", "-f", "{{if eq .Name \"main\"}}{{.ImportPath}}{{end}}", "../...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list ../...: %v: %s", err, output)
	}

	var commands []string
	for _, command := range strings.Fields(string(output)) {
		if path.Base(command) != "api" {
			commands = append(commands, command)
		}
	}
	return commands
}
