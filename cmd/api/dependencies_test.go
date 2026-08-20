package main_test

import (
	"os/exec"
	"strings"
	"testing"
)

// The API binary must not link an OpenAPI parsing library. The contract is
// validated ahead of generation by ./api/generation/validate, so embedding the
// specification in the binary would only add weight and attack surface to a
// deployed process that never reads it.
func TestAPICommandDoesNotLinkOpenAPIParser(t *testing.T) {
	output, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v: %s", err, output)
	}

	for _, dependency := range strings.Fields(string(output)) {
		if strings.Contains(dependency, "kin-openapi") {
			t.Fatalf("cmd/api must not depend on %s", dependency)
		}
	}
}
