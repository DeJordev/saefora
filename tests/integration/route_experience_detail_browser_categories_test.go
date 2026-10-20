//go:build integration

package integration_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRouteExperienceDetailSmokeCandidateCategories(t *testing.T) {
	const probe = "SAEFORA_DETAIL_CATEGORY_PROBE"
	if category := os.Getenv(probe); category != "" {
		served := detailCategoryExpectations()
		index := 0
		if category == "favorable" {
			index = 11
		}
		served[index].Category = category
		expectedDetailSmokeCandidates(t, served)
		return
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, category := range []string{"unfavorable", "favorable"} {
		t.Run("reject changed category "+category, func(t *testing.T) {
			cmd := exec.Command(binary, "-test.run=^TestRouteExperienceDetailSmokeCandidateCategories$", "-test.timeout=10s")
			cmd.Env = append(os.Environ(), probe+"="+category)
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), "candidate ") {
				t.Fatalf("wrong legal category %s was not rejected as a candidate mismatch: %v\n%s", category, err, output)
			}
		})
	}
	// Positive proof includes all 40 independently classified fixture windows.
	got := expectedDetailSmokeCandidates(t, detailCategoryExpectations())
	if len(got) != 40 {
		t.Fatalf("got %d candidates, want 40", len(got))
	}
}

// Fixture rows 0–10 are June 1 at 06–16 UTC; rows 23–34 are June 2 at
// 05–16 UTC. Their four-hour windows fit inside 04:59–20:08 sunlight.
// Every other row reaches beyond the 30-minute daylight margin or next date.
func detailCategoryExpectations() []detailSmokeCandidate {
	var candidates []detailSmokeCandidate
	for i, start := range detailSmokeCandidateStarts() {
		category := "unfavorable"
		if i <= 10 || (i >= 23 && i <= 34) {
			category = "favorable"
		}
		candidates = append(candidates, detailSmokeCandidate{Start: start, End: start.Add(4 * time.Hour), Category: category})
	}
	return candidates
}
