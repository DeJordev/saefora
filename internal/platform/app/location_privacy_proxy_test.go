//go:build integration

package app

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/deploy/caddy/caddytest"
	"github.com/DeJordev/saefora/internal/forecast"
)

// generatedPublicRoot is the static site the web build leaves in web/dist.
// The proof serves those files rather than a fixture, so a missing build is
// an incomplete check, never a pass.
func generatedPublicRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "web", "dist"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "localizacions", "index.html")); err != nil {
		t.Fatal("generated location pages are missing; run make build first")
	}
	return root
}

// startPrivacyProxy puts the pinned Caddy local site in front of the privacy
// API. The returned API sends every request through Caddy; Caddy stops before
// the API because its cleanup is registered later.
func startPrivacyProxy(t *testing.T) (*privacyAPI, caddytest.Site, string) {
	t.Helper()
	api := startPrivacyAPI(t)
	root := generatedPublicRoot(t)
	site, err := caddytest.StartLocationPrivacy(t, strings.TrimPrefix(api.baseURL, "http://"), root)
	if err != nil {
		t.Fatal(err)
	}
	proxied := *api
	proxied.baseURL = site.BaseURL
	return &proxied, site, root
}

// The site serves the generated pages unchanged, with their own referrer
// policy, and reaches the application.
func TestLocationExperiencePrivacyProxyServesGeneratedPages(t *testing.T) {
	_, site, root := startPrivacyProxy(t)
	for path, file := range map[string]string{"/localizacions/": "localizacions", "/es/localizaciones/": "es/localizaciones"} {
		generated, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file), "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		page := caddytest.Send(t, site.BaseURL, http.MethodGet, path, nil)
		if page.Status != http.StatusOK || page.Body != string(generated) ||
			!strings.Contains(page.Body, `<meta name="referrer" content="same-origin">`) {
			t.Errorf("%s = %d, want the generated page with its same-origin referrer policy", path, page.Status)
		}
	}
	if live := caddytest.Send(t, site.BaseURL, http.MethodGet, "/api/v1/health/live", nil); live.Status != http.StatusOK {
		t.Fatalf("health through the proxy = %d, want 200", live.Status)
	}
}

// Search, resolution and consultation crossing real Caddy keep safe no-store
// answers, reach only the controlled sources, store only the owned technical
// cache, and leave application and proxy output free of every forbidden value
// while both captures demonstrably record events.
func TestLocationExperiencePrivacyProxyKeepsDiagnosticsClean(t *testing.T) {
	api, site, _ := startPrivacyProxy(t)
	cell := api.cell(t, interiorInput)
	before := takeSnapshot(t, api.pool)

	api.sendProxiedNameSteps(t)
	api.assertAcceptedAt(t, interiorInput, cell.Center, 2)
	sameCell := forecast.Point{Longitude: cell.Center.Longitude + 0.00031234, Latitude: cell.Center.Latitude - 0.00027119}
	if other := api.cell(t, sameCell); other.EastingIndex != cell.EastingIndex || other.NorthingIndex != cell.NorthingIndex {
		t.Fatal("fixture inputs do not share a cell")
	}
	api.assertAcceptedAt(t, sameCell, cell.Center, 6)
	if got := api.weather.numeric.Load(); got != 1 {
		t.Fatalf("numeric requests = %d, want one miss reused by the same cell", got)
	}
	api.assertRefusals(t)
	api.weather.fail(true)
	status, body := api.post(t, locationEvaluationsPath, locationBody(failureInput, 4))
	api.weather.fail(false)
	if status != http.StatusOK || !strings.Contains(body, `"status":"temporary_failure"`) {
		t.Fatalf("failing source = %d %s, want a temporary failure", status, body)
	}

	assertUnchangedExcept(t, before, takeSnapshot(t, api.pool), api.ownedCacheRows(t))
	api.assertNameRequests(t)
	forbidden := append(coordinateForms(interiorInput, sameCell, failureInput, exteriorInput), visitorValues()...)
	api.assertWeatherRequests(t, []forecast.Point{cell.Center, api.cell(t, failureInput).Center}, forbidden)
	forbidden = append(forbidden, privateValues...)
	forbidden = append(forbidden, hostileWeatherDetail, privacyForecastKey, os.Getenv("DATABASE_URL"))
	logs, proxy := api.logs.String(), site.Output.String()
	for _, event := range []string{"msg=location.search", "location forecast evaluation temporarily failed"} {
		if !strings.Contains(logs, event) {
			t.Fatalf("application capture missed %q", event)
		}
	}
	if !strings.Contains(proxy, `"serving initial configuration"`) {
		t.Fatal("proxy capture missed its startup event")
	}
	assertNoLeak(t, "application logs", logs, forbidden)
	assertNoLeak(t, "proxy output", proxy, forbidden)
}

// sendProxiedNameSteps exercises name search and resolution outcomes,
// including malformed and query-bearing requests, through the proxy.
func (a *privacyAPI) sendProxiedNameSteps(t *testing.T) {
	t.Helper()
	search := `{"text":"` + sentinelName + `"}`
	found := routed(upstreamReply{status: http.StatusOK, body: "[" + providerPopulationReply + "]"}, upstreamReply{}, upstreamReply{})
	hostile := routed(upstreamReply{status: http.StatusBadGateway, body: hostileBody}, upstreamReply{status: http.StatusBadGateway, body: hostileBody},
		upstreamReply{status: http.StatusBadGateway, body: hostileBody})
	steps := []struct {
		name, path, body string
		reply            func(*http.Request) upstreamReply
		status           int
	}{
		{"search found", geographicNameSearchesPath, search, found, http.StatusOK},
		{"population", geographicNameResolutionsPath, populationSelected, healthySources(), http.StatusOK},
		{"ngbe item", geographicNameResolutionsPath, itemSelected, healthySources(), http.StatusOK},
		{"search failing", geographicNameSearchesPath, search, hostile, http.StatusServiceUnavailable},
		{"resolution failing", geographicNameResolutionsPath, privateItemSelected, hostile, http.StatusServiceUnavailable},
		{"invalid json", geographicNameSearchesPath, `{"text":"` + sentinelName, healthySources(), http.StatusBadRequest},
		{"extra field", geographicNameResolutionsPath, `{"source":"ngbe","id":"` + sentinelItemID + `","text":"` + sentinelName + `"}`,
			healthySources(), http.StatusBadRequest},
		{"search query", geographicNameSearchesPath + "?text=" + url.QueryEscape(sentinelName), search, healthySources(), http.StatusBadRequest},
		{"resolution query", geographicNameResolutionsPath + "?id=" + sentinelItemID, privateItemSelected, healthySources(), http.StatusBadRequest},
	}
	forbidden := append(slices.Clone(privateValues), visitorValues()...)
	for _, step := range steps {
		a.names.answer(step.reply)
		status, body := a.post(t, step.path, step.body)
		if status != step.status || (step.name == "search found" && !strings.Contains(body, "San Martiño")) {
			t.Fatalf("%s through the proxy = %d %s, want %d", step.name, status, body, step.status)
		}
		if status != http.StatusOK {
			assertNoLeak(t, step.name+" answer", body, forbidden)
		}
	}
	if got := len(a.weather.recorded()); got != 0 {
		t.Fatalf("name operations reached the weather source %d times", got)
	}
}
