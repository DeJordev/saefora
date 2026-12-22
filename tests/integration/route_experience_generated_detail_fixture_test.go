//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Track slots owned by the generated route page proofs.
const (
	generatedDetailSlotCurrent = 50 + iota
	generatedDetailSlotReplaced
	generatedDetailSlotWithdrawn
	generatedDetailSlotExpiring
	generatedDetailSlotNew
)

// routePagesTimeout bounds one route page generation, which runs the whole
// Nuxt build.
const routePagesTimeout = 5 * time.Minute

// buildRoutePages runs the web client's route page generation against the
// local API at apiAddr into output and returns its combined output. It never
// receives the signing key.
func buildRoutePages(t *testing.T, apiBase, output string) (string, error) {
	t.Helper()
	return buildRoutePagesContext(t, context.Background(), apiBase, output)
}

// buildRoutePagesContext lets an owning smoke cancel generation before releasing its API and files.
func buildRoutePagesContext(t *testing.T, parent context.Context, apiBase, output string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, routePagesTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "web/scripts/build-routes.mjs", "--api-base", apiBase, "--output", output)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = browserSmokeStopDelay
	cmd.Dir = filepath.Join("..", "..")
	var combined bytes.Buffer
	cmd.Stdout, cmd.Stderr = &combined, &combined
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) || (ctx.Err() != nil && cmd.ProcessState != nil && !cmd.ProcessState.Exited()) {
		err = fmt.Errorf("route generation forced to stop; process cleanup is unconfirmed: %w", err)
	}
	return combined.String(), err
}

func mustBuildRoutePages(t *testing.T, apiBase, output string) string {
	t.Helper()
	return mustBuildRoutePagesContext(t, context.Background(), apiBase, output)
}

func mustBuildRoutePagesContext(t *testing.T, ctx context.Context, apiBase, output string) string {
	t.Helper()
	log, err := buildRoutePagesContext(t, ctx, apiBase, output)
	if err != nil {
		t.Fatalf("build route pages: %v\n%s", err, log)
	}
	release, err := filepath.EvalSymlinks(filepath.Join(output, "current"))
	if err != nil {
		t.Fatalf("resolve active release: %v", err)
	}
	return release
}

// publicName reads routeID's Galician and Spanish display names from the API.
func publicName(t *testing.T, apiAddr string, routeID uuid.UUID) (string, string) {
	t.Helper()
	response, err := http.Get("http://" + apiAddr + "/api/v1/routes/" + routeID.String())
	if err != nil {
		t.Fatalf("read route %s: %v", routeID, err)
	}
	defer func() { _ = response.Body.Close() }()
	var detail struct {
		Name struct{ GL, ES string } `json:"name"`
	}
	if err := json.NewDecoder(response.Body).Decode(&detail); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("decode route %s: %d %v", routeID, response.StatusCode, err)
	}
	if detail.Name.ES == "" {
		detail.Name.ES = detail.Name.GL
	}
	return detail.Name.GL, detail.Name.ES
}

// releaseFiles returns every file of a release by slash path.
func releaseFiles(t *testing.T, release string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(release, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(release, path)
		files[filepath.ToSlash(relative)] = string(content)
		return err
	})
	if err != nil {
		t.Fatalf("read release %s: %v", release, err)
	}
	return files
}

// Nuxt stamps every build with a random build id and every prerendered page
// with its prerender instant; nothing else may differ between releases built
// from the same input.
// The instant is a Unix millisecond count; no route value has 13 digits.
var nuxtPrerenderedAt = regexp.MustCompile(`\b\d{13}\b`)

func normalizedBuild(content, buildID string) string {
	content = strings.ReplaceAll(content, buildID, "BUILD")
	return nuxtPrerenderedAt.ReplaceAllString(content, "PRERENDERED")
}

func buildIDOf(t *testing.T, files map[string]string) string {
	t.Helper()
	id := regexp.MustCompile(`buildId:"([^"]+)"`).FindStringSubmatch(files["public/index.html"])
	if id == nil {
		t.Fatal("release index has no Nuxt build id")
	}
	return id[1]
}

func assertSameRelease(t *testing.T, first, second map[string]string) {
	t.Helper()
	firstID, secondID := buildIDOf(t, first), buildIDOf(t, second)
	if len(first) != len(second) {
		t.Fatalf("releases hold %d and %d files", len(first), len(second))
	}
	for path, content := range first {
		other, ok := second[path]
		if !ok {
			t.Errorf("second release lacks %s", path)
			continue
		}
		if normalizedBuild(content, firstID) != normalizedBuild(other, secondID) {
			t.Errorf("%s differs beyond the Nuxt build id and prerender instant", path)
		}
	}
}

// catalogueListings are the public directories whose page and payload list
// every generated route by id and name.
var catalogueListings = []string{"rutas/", "es/rutas/", "en/routes/", "fr/itineraires/", "de/routen/"}

// withoutPublicRoutes returns files except those that disclose route ids by
// design: the sitemap and the page and payload of each catalogue.
func withoutPublicRoutes(files map[string]string) map[string]string {
	rest := maps.Clone(files)
	delete(rest, "public/sitemap.xml")
	for _, catalogue := range catalogueListings {
		delete(rest, "public/"+catalogue+"index.html")
		delete(rest, "public/"+catalogue+"_payload.json")
	}
	return rest
}

// assertListed fails unless every catalogue page links the route.
func assertListed(t *testing.T, files map[string]string, routeID uuid.UUID) {
	t.Helper()
	for _, catalogue := range catalogueListings {
		if link := `href="/` + catalogue + routeID.String() + `/"`; !strings.Contains(files["public/"+catalogue+"index.html"], link) {
			t.Errorf("%s lacks the link %s", catalogue, link)
		}
	}
}

// assertNoRouteData fails when any public, shell or error file of release
// carries one of the given route values.
func assertNoRouteData(t *testing.T, files map[string]string, values ...string) {
	t.Helper()
	for path, content := range files {
		if strings.HasPrefix(path, "artifacts/routes/") {
			continue
		}
		for _, value := range values {
			if strings.Contains(content, value) {
				t.Errorf("%s carries route data %q", path, value)
			}
		}
	}
}
