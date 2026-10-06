//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

// The catalogue browser smoke owns list band 15, which no other test
// publishes in. The browser reads it through the real API, so the band must
// be empty before the smoke writes and again after its cleanup; runs within
// the band are never parallel.
const catalogueBrowserSmokeBand = 15

// catalogueSmokeManifest names the routes the smoke published and the facts
// the browser must show. It holds no secret: route ids, the public area,
// editorial durations and public names.
type catalogueSmokeManifest struct {
	Area   string                `json:"area"`
	Routes []catalogueSmokeRoute `json:"routes"`
}

type catalogueSmokeRoute struct {
	ID                      uuid.UUID         `json:"id"`
	IntendedDurationMinutes int               `json:"intendedDurationMinutes"`
	Name                    map[string]string `json:"name"`
}

// catalogueSmokeRoutes are the two owned routes: a bilingual one within a
// four-hour maximum and a Galician-only one beyond it.
var catalogueSmokeRoutes = []struct {
	minutes int
	nameGL  string
	nameES  string
}{
	{minutes: 220, nameGL: "Ruta curta da proba de navegador", nameES: "Ruta corta de la prueba de navegador"},
	{minutes: 250, nameGL: "Ruta longa da proba de navegador"},
}

// catalogueSmokeArea returns the band's area as the bbox query value the
// browser links with.
func catalogueSmokeArea() string {
	area := bandArea(catalogueBrowserSmokeBand)
	return fmt.Sprintf("%g,%g,%g,%g", area.West, area.South, area.East, area.North)
}

// ownCatalogueSmokeRoutes proves the band empty, publishes the owned routes
// with reviewed locale content and returns their manifest. Cleanup removes
// only these routes and their forecast references, then fails the test
// unless the rows are gone and the band is empty again.
func ownCatalogueSmokeRoutes(t *testing.T, f stagingFixture, api http.Handler) catalogueSmokeManifest {
	t.Helper()
	requireEmptyCatalogueSmokeBand(t, f.pool, api)
	manifest := catalogueSmokeManifest{Area: catalogueSmokeArea()}
	// Registered before the routes, so it runs after their own cleanups.
	t.Cleanup(func() { verifyCatalogueSmokeCleanup(t, f.pool, api, manifest.Routes) })

	for i, route := range catalogueSmokeRoutes {
		routeID := f.importListDraft(t, bandTrack(i), catalogueBrowserSmokeBand)
		name := map[string]string{"gl": route.nameGL}
		publish := drafts.EditInput{IntendedDurationMinutes: drafts.Set(route.minutes)}
		names := drafts.EditInput{RouteID: routeID, RevisionNumber: 1, NameGL: drafts.Set(route.nameGL)}
		if route.nameES != "" {
			names.NameES = drafts.Set(route.nameES)
			names.ShortDescriptionES = drafts.Set("Ruta publicada só para a proba de navegador.")
			// Changed Spanish text is pending until a later edit reviews it.
			reviewed := true
			publish.SpanishReviewed = &reviewed
			name["es"] = route.nameES
		}
		if _, err := f.drafts.Edit(context.Background(), names); err != nil {
			t.Fatalf("name smoke route: %v", err)
		}
		f.publishEdited(t, routeID, publish)
		manifest.Routes = append(manifest.Routes, catalogueSmokeRoute{ID: routeID, IntendedDurationMinutes: route.minutes, Name: name})
	}
	return manifest
}

// requireEmptyCatalogueSmokeBand fails, without deleting anything, when the
// public provider serves a route in the band or any revision's track touches
// it, which an interrupted earlier run would leave behind.
func requireEmptyCatalogueSmokeBand(t *testing.T, pool *pgxpool.Pool, api http.Handler) {
	t.Helper()
	if served, _ := durationPages(t, api, durationQuery(20, catalogueBrowserSmokeBand, "")); len(served) > 0 {
		t.Fatalf("catalogue smoke band %d already serves routes %v; review and remove them by id before rerunning", catalogueBrowserSmokeBand, served)
	}
	if routes := catalogueSmokeBandRoutes(t, pool); len(routes) > 0 {
		t.Fatalf("catalogue smoke band %d already holds route revisions of %v; review and remove them by id before rerunning", catalogueBrowserSmokeBand, routes)
	}
}

// catalogueSmokeBandRoutes returns the routes whose revision tracks touch the
// band's area, published or not.
func catalogueSmokeBandRoutes(t *testing.T, pool *pgxpool.Pool) []uuid.UUID {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	area := bandArea(catalogueBrowserSmokeBand)
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT route_id FROM route_revisions
		WHERE track && ST_MakeEnvelope($1, $2, $3, $4, 4326)
		ORDER BY route_id`, area.West, area.South, area.East, area.North)
	if err != nil {
		t.Fatalf("read catalogue smoke band routes: %v", err)
	}
	routes, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatalf("read catalogue smoke band routes: %v", err)
	}
	return routes
}

// verifyCatalogueSmokeCleanup reports, as a failure, any owned route row or
// forecast reference left after cleanup and any route the band still holds.
func verifyCatalogueSmokeCleanup(t *testing.T, pool *pgxpool.Pool, api http.Handler, owned []catalogueSmokeRoute) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, route := range owned {
		var rows, references int
		err := pool.QueryRow(ctx, `
			SELECT
				(SELECT count(*) FROM routes WHERE id = $1),
				(SELECT count(*) FROM forecast_target_references
				 WHERE source_capability = 'route-catalog' AND source_reference LIKE $2)`,
			route.ID, "route/"+route.ID.String()+"/%").Scan(&rows, &references)
		if err != nil {
			t.Errorf("verify cleanup of smoke route %s: %v; its removal is unconfirmed", route.ID, err)
			continue
		}
		if rows != 0 || references != 0 {
			t.Errorf("cleanup left smoke route %s (%d route rows, %d forecast references)", route.ID, rows, references)
		}
	}
	if routes := catalogueSmokeBandRoutes(t, pool); len(routes) > 0 {
		t.Errorf("catalogue smoke band %d still holds routes %v after cleanup", catalogueBrowserSmokeBand, routes)
	}
	if served, _ := durationPages(t, api, durationQuery(20, catalogueBrowserSmokeBand, "")); len(served) > 0 {
		t.Errorf("catalogue smoke band %d still serves routes %v after cleanup", catalogueBrowserSmokeBand, served)
	}
}

// writeCatalogueSmokeManifest writes manifest to a test-owned temporary file
// and returns its path.
func writeCatalogueSmokeManifest(t *testing.T, manifest catalogueSmokeManifest) string {
	t.Helper()
	body, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("encode smoke manifest: %v", err)
	}
	path := filepath.Join(t.TempDir(), "catalogue-smoke-manifest.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("write smoke manifest: %v", err)
	}
	return path
}

// The browser smoke builds the API, starts it with the static proxy and runs
// Chromium; these bound it and its shutdown after an interruption.
const (
	catalogueSmokeTimeout   = 5 * time.Minute
	catalogueSmokeStopDelay = 30 * time.Second
	catalogueSmokeVerified  = "Smoke browser run verified: smoke 2 tests."
)

// runCatalogueBrowserSmoke runs the web E2E runner's internal smoke-only path
// against manifestPath while the owned routes stay published. The runner
// never dispatches Go, so the smoke cannot recurse. On timeout it is
// interrupted so it stops its own processes; if it does not exit in time it
// is killed and their cleanup is reported as unconfirmed.
func runCatalogueBrowserSmoke(t *testing.T, manifestPath string) {
	t.Helper()
	runner, err := filepath.Abs(filepath.Join("..", "..", "web", "scripts", "run-e2e.mjs"))
	if err != nil {
		t.Fatalf("locate the E2E runner: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), catalogueSmokeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", runner, "--smoke-manifest", manifestPath)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = catalogueSmokeStopDelay
	output, err := cmd.CombinedOutput()
	t.Logf("browser smoke output:\n%s", output)
	// Killed after the delay, rather than exiting through its own cleanup.
	forced := errors.Is(err, exec.ErrWaitDelay) || (ctx.Err() != nil && cmd.ProcessState != nil && !cmd.ProcessState.Exited())
	switch {
	case forced:
		t.Fatalf("browser smoke exceeded %s and was killed; cleanup of its API, proxy and browser processes is unconfirmed", catalogueSmokeTimeout)
	case ctx.Err() != nil:
		t.Fatalf("browser smoke exceeded %s and was interrupted: %v", catalogueSmokeTimeout, err)
	case err != nil:
		t.Fatalf("browser smoke failed: %v", err)
	case !strings.Contains(string(output), catalogueSmokeVerified):
		t.Fatalf("browser smoke did not report %q", catalogueSmokeVerified)
	}
}
