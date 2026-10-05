//go:build integration

package integration_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestRouteExperienceCatalogueBrowserSmoke owns two published routes in its
// band for the real browser smoke of the catalogue. It first proves, through
// the production router and real provider, the list the browser must see:
// both routes with their reviewed names, and only the 220-minute one within
// four hours. It then runs the browser smoke while the routes stay published;
// it needs the generated web output and Chromium, and fails without them.
func TestRouteExperienceCatalogueBrowserSmoke(t *testing.T) {
	f := newStagingFixture(t)
	now := time.Now()
	api := publicAPI(t, f, &now)
	manifest := ownCatalogueSmokeRoutes(t, f, api)
	short, long := manifest.Routes[0], manifest.Routes[1]

	assertCatalogueSmokeList(t, api, "", sortedIDs(short.ID, long.ID))
	assertCatalogueSmokeList(t, api, "240", []uuid.UUID{short.ID})
	assertCatalogueSmokeNames(t, api, manifest)

	path := writeCatalogueSmokeManifest(t, manifest)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read smoke manifest: %v", err)
	}
	var written catalogueSmokeManifest
	if err := json.Unmarshal(body, &written); err != nil || !reflect.DeepEqual(written, manifest) {
		t.Fatalf("smoke manifest %s does not round-trip (%v)", body, err)
	}

	runCatalogueBrowserSmoke(t, path)
}

// assertCatalogueSmokeList requires the band's single page under maximum to
// serve exactly want.
func assertCatalogueSmokeList(t *testing.T, api http.Handler, maximum string, want []uuid.UUID) {
	t.Helper()
	page := durationPage(t, api, durationQuery(20, catalogueBrowserSmokeBand, maximum))
	if got := page.ids(); !slices.Equal(got, want) || page.NextCursor != nil {
		t.Fatalf("maximum %q: served %v (cursor %v), want %v and no continuation", maximum, got, page.NextCursor, want)
	}
}

// assertCatalogueSmokeNames requires every owned route to serve exactly its
// manifest names: Spanish only where it was reviewed.
func assertCatalogueSmokeNames(t *testing.T, api http.Handler, manifest catalogueSmokeManifest) {
	t.Helper()
	served := listRoutesOverHTTP(t, api, listQuery(20, catalogueBrowserSmokeBand))
	if len(served) != 1 || len(served[0].Items) != len(manifest.Routes) {
		t.Fatalf("served pages %+v, want one page with the owned routes", served)
	}
	for _, item := range served[0].Items {
		for _, route := range manifest.Routes {
			if route.ID == item.ID && !maps.Equal(item.Name, route.Name) {
				t.Errorf("route %s serves names %v, want the reviewed %v", item.ID, item.Name, route.Name)
			}
		}
	}
}
