//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const gpxAdminValid = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Sendeiro do Monte Pindo</name>
    <trkseg>
      <trkpt lat="42.8805" lon="-8.5456"><ele>260.0</ele></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>275.0</ele></trkpt>
      <trkpt lat="42.8815" lon="-8.5465"><ele>290.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`

func buildAdminBinary(t *testing.T) string {
	t.Helper()
	binaryPath := filepath.Join(t.TempDir(), "admin")
	build := exec.Command("go", "build", "-o", binaryPath, "./cmd/admin")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/admin: %v\n%s", err, out)
	}
	return binaryPath
}

func runAdminCommand(
	t *testing.T,
	bin string,
	env []string,
	args ...string,
) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	if env != nil {
		cmd.Env = env
	} else {
		cmd.Env = os.Environ()
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return outBuf.String(), errBuf.String(), exitErr.ExitCode()
		}
		t.Fatalf("execute %v: %v", args, err)
	}
	return outBuf.String(), errBuf.String(), 0
}

func TestRouteCatalogAdminProcessImportAndInspect(t *testing.T) {
	pool := routeCatalogPool(t)
	adminBin := buildAdminBinary(t)

	tmpDir := t.TempDir()
	gpxPath := filepath.Join(tmpDir, "route.gpx")
	if err := os.WriteFile(gpxPath, []byte(gpxAdminValid), 0o600); err != nil {
		t.Fatalf("write gpx file: %v", err)
	}

	sourceDesc := "Federación Galega de Montañismo — Proba Oficial"
	routeID := importTestDraft(t, adminBin, gpxPath, sourceDesc)
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, routeID) })

	assertDraftUnpublished(t, pool, routeID)
	inspectTestDraft(t, adminBin, routeID.String(), sourceDesc)

	assertInspectNotFound(t, adminBin, routeID.String(), "99")
	assertInspectNotFound(t, adminBin, uuid.New().String(), "1")
}

func importTestDraft(t *testing.T, bin, gpxPath, source string) uuid.UUID {
	t.Helper()
	stdout, stderr, exitCode := runAdminCommand(t, bin, nil, "route", "import", "--gpx", gpxPath, "--source", source)
	if exitCode != 0 {
		t.Fatalf("expected import exit code 0, got %d; stderr=%q", exitCode, stderr)
	}
	if stderr != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}

	routeIDRe := regexp.MustCompile(`(?m)^route_id:\s*([0-9a-fA-F-]+)$`)
	match := routeIDRe.FindStringSubmatch(stdout)
	if len(match) < 2 {
		t.Fatalf("missing route_id in import stdout: %q", stdout)
	}
	routeID, err := uuid.Parse(match[1])
	if err != nil {
		t.Fatalf("invalid route UUID in output: %q", match[1])
	}

	assertContainsString(t, stdout, "revision_number: 1")
	assertContainsString(t, stdout, "revision_id:")
	assertForbiddenStrings(t, stdout, []string{"42.8805", "-8.5456", "<gpx", "<trk", "/api/"})
	return routeID
}

func assertDraftUnpublished(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) {
	t.Helper()
	var currentPubRevID *int64
	err := pool.QueryRow(context.Background(), `SELECT current_public_revision_id FROM routes WHERE id = $1`, routeID).Scan(&currentPubRevID)
	if err != nil {
		t.Fatalf("query route publication state: %v", err)
	}
	if currentPubRevID != nil {
		t.Fatalf("expected route to be unpublished (current_public_revision_id IS NULL), got %d", *currentPubRevID)
	}
}

func inspectTestDraft(t *testing.T, bin, routeIDStr, source string) {
	t.Helper()
	stdout, stderr, exitCode := runAdminCommand(t, bin, nil, "route", "inspect", "--route-id", routeIDStr, "--revision", "1")
	if exitCode != 0 {
		t.Fatalf("expected inspect exit code 0, got %d; stderr=%q", exitCode, stderr)
	}
	if stderr != "" {
		t.Fatalf("expected empty stderr on inspect, got %q", stderr)
	}

	assertContainsString(t, stdout, "route_id: "+routeIDStr)
	assertContainsString(t, stdout, "revision_number: 1")
	assertContainsString(t, stdout, "status: draft")
	assertContainsString(t, stdout, "source: "+source)
	assertContainsString(t, stdout, "distance_m:")
	assertContainsString(t, stdout, "calculated_ascent_m: 30.0")
	assertContainsString(t, stdout, "track_points: 3")
	assertContainsString(t, stdout, "created_at:")
	assertForbiddenStrings(t, stdout, []string{"42.8805", "-8.5456", "<gpx", "/api/"})
}

func assertInspectNotFound(t *testing.T, bin, routeIDStr, revStr string) {
	t.Helper()
	_, stderr, exitCode := runAdminCommand(t, bin, nil, "route", "inspect", "--route-id", routeIDStr, "--revision", revStr)
	if exitCode != 2 {
		t.Fatalf("expected exit code 2, got %d", exitCode)
	}
	assertContainsString(t, stderr, "route draft not found")
}

func assertContainsString(t *testing.T, s, sub string) {
	t.Helper()
	if !strings.Contains(s, sub) {
		t.Fatalf("expected output to contain %q, got %q", sub, s)
	}
}

func assertForbiddenStrings(t *testing.T, s string, subs []string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Fatalf("forbidden substring %q leaked in output: %q", sub, s)
		}
	}
}

func TestRouteCatalogAdminProcessValidationAndErrors(t *testing.T) {
	adminBin := buildAdminBinary(t)
	tmpDir := t.TempDir()

	malformedPath := filepath.Join(tmpDir, "malformed.gpx")
	if err := os.WriteFile(malformedPath, []byte("broken gpx"), 0o600); err != nil {
		t.Fatalf("write malformed gpx: %v", err)
	}

	_, stderr, exitCode := runAdminCommand(t, adminBin, nil, "route", "import", "--gpx", malformedPath, "--source", "Fed")
	if exitCode != 2 {
		t.Fatalf("expected exit code 2 for malformed GPX, got %d", exitCode)
	}
	assertContainsString(t, stderr, "GPX XML is malformed or has an invalid root")

	cleanEnv := []string{"PATH=" + os.Getenv("PATH")}
	_, stderr, exitCode = runAdminCommand(t, adminBin, cleanEnv, "route", "import", "--gpx", malformedPath, "--source", "Fed")
	if exitCode != 2 {
		t.Fatalf("expected exit code 2 for missing DATABASE_URL, got %d", exitCode)
	}
	assertContainsString(t, stderr, "DATABASE_URL is required and must not be blank")
}
