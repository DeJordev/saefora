//go:build integration

package integration_test

import (
	"encoding/json"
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
// both routes in the band and only the 220-minute one within four hours.
func TestRouteExperienceCatalogueBrowserSmoke(t *testing.T) {
	f := newStagingFixture(t)
	now := time.Now()
	api := publicAPI(t, f, &now)
	manifest := ownCatalogueSmokeRoutes(t, f, api)
	short, long := manifest.Routes[0], manifest.Routes[1]

	for _, tc := range []struct {
		name, maximum string
		want          []uuid.UUID
	}{
		{"any duration", "", sortedIDs(short.ID, long.ID)},
		{"four hours", "240", []uuid.UUID{short.ID}},
	} {
		page := durationPage(t, api, durationQuery(20, catalogueBrowserSmokeBand, tc.maximum))
		if got := page.ids(); !slices.Equal(got, tc.want) || page.NextCursor != nil {
			t.Fatalf("%s: served %v (cursor %v), want %v and no continuation", tc.name, got, page.NextCursor, tc.want)
		}
	}

	path := writeCatalogueSmokeManifest(t, manifest)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read smoke manifest: %v", err)
	}
	var written catalogueSmokeManifest
	if err := json.Unmarshal(body, &written); err != nil || !reflect.DeepEqual(written, manifest) {
		t.Fatalf("smoke manifest %s does not round-trip (%v)", body, err)
	}
}
