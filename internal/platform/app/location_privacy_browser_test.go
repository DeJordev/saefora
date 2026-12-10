//go:build integration

package app

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Values the browser proof types or carries. They must match
// web/tests/e2e/location-privacy-scenarios.mjs; the report check compares
// the bodies Chromium actually sent, so a divergence fails the run.
const (
	browserFailingSearch = "Fonte privada caída"
	browserCookie        = "privacy-browser-cookie"
	browserUserAgent     = "privacy-browser-agent"
	receiverControlPath  = "/privacy-receiver-control"
	// receiverStylePath is the generated pages' configured IGN style path.
	receiverStylePath = "/files/styles/mapaBase_scn_color1_CNIG.json"
)

// receiverStyle is a minimal style whose IGN-hosted vector tiles are really
// requested; the hosts resolve to the receiver only inside the proof's Chromium.
const receiverStyle = `{"version":8,"name":"privacy-fixture","sources":{"base":{"type":"vector",` +
	`"tiles":["https://vt-mapabase.idee.es/1.0.0/mapabase/{z}/{x}/{y}.pbf"],"maxzoom":14}},"layers":[` +
	`{"id":"background","type":"background","paint":{"background-color":"#e8efe0"}},` +
	`{"id":"water","type":"fill","source":"base","source-layer":"water","paint":{"fill-color":"#9ec9e8"}}]}`

// receivedRequest is one cross-origin request as the network delivered it.
type receivedRequest struct {
	url       string
	referer   string
	cookie    string
	userAgent string
}

// privacyReceiver is a real cross-origin TLS loopback server standing in for
// every external host the location pages contact: the IGN style and tiles
// and the attribution destinations. It answers each with a controlled body.
type privacyReceiver struct {
	server *httptest.Server
	mu     sync.Mutex
	seen   []receivedRequest
}

func startPrivacyReceiver(t *testing.T) *privacyReceiver {
	t.Helper()
	receiver := &privacyReceiver{}
	receiver.server = httptest.NewUnstartedServer(http.HandlerFunc(receiver.serve))
	// Handshake diagnostics go to the test log, not to the captured process logs.
	receiver.server.Config.ErrorLog = log.New(io.Discard, "", 0)
	receiver.server.StartTLS()
	t.Cleanup(receiver.server.Close)
	return receiver
}

func (r *privacyReceiver) serve(w http.ResponseWriter, request *http.Request) {
	r.mu.Lock()
	r.seen = append(r.seen, receivedRequest{url: "https://" + request.Host + request.URL.RequestURI(),
		referer: request.Header.Get("Referer"), cookie: request.Header.Get("Cookie"), userAgent: request.UserAgent()})
	r.mu.Unlock()
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case request.URL.Path == receiverStylePath:
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, receiverStyle)
	case strings.HasSuffix(request.URL.Path, ".pbf"):
		w.Header().Set("Content-Type", "application/x-protobuf")
	default:
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<!doctype html><title>Controlled external destination</title>")
	}
}

func (r *privacyReceiver) port() string {
	_, port, _ := net.SplitHostPort(r.server.Listener.Addr().String())
	return port
}

func (r *privacyReceiver) received() []receivedRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seen)
}

// assertMatches requires the positive control to arrive with a referrer from
// origin, every other delivery to be one the report accounts for, without
// referrer, cookie or forbidden value, and the reported style and navigation
// requests to have actually arrived along with tiles.
func (r *privacyReceiver) assertMatches(t *testing.T, report privacyBrowserReport, origin string, forbidden []string) {
	t.Helper()
	reported := reportedExternal(report)
	delivered := map[string]bool{}
	control := false
	for _, request := range r.received() {
		delivered[request.url] = true
		if strings.HasSuffix(request.url, receiverControlPath) {
			control = control || strings.HasPrefix(request.referer, origin)
			continue
		}
		if !reported[request.url] || request.referer != "" || request.cookie != "" || request.userAgent != browserUserAgent {
			t.Errorf("receiver got unaccounted or identifying request %s (referer=%t cookie=%t)", request.url, request.referer != "", request.cookie != "")
		}
		assertNoLeak(t, "external request "+request.url, request.url, forbidden)
	}
	if !control {
		t.Error("receiver did not observe the positive control with its referrer")
	}
	assertReportedDelivered(t, reported, delivered)
}

// assertReportedDelivered requires each reported request except a tile to
// have arrived, since MapLibre may cancel a tile before sending it, and the
// style host, a tile and the navigation destination to be among the arrivals.
func assertReportedDelivered(t *testing.T, reported, delivered map[string]bool) {
	t.Helper()
	arrived := map[string]bool{}
	for address := range reported {
		kind := requestKind(address)
		if delivered[address] {
			arrived[kind] = true
		} else if kind != "tile" {
			t.Errorf("reported request %q never reached the receiver", address)
		}
	}
	for _, kind := range []string{"tile", "vt-mapabase.idee.es", "www.scne.es"} {
		if !arrived[kind] {
			t.Errorf("no delivered %s request", kind)
		}
	}
}

func reportedExternal(report privacyBrowserReport) map[string]bool {
	reported := map[string]bool{}
	for _, scenario := range report.Scenarios {
		for _, call := range scenario.External {
			reported[call.URL] = true
		}
	}
	return reported
}

// requestKind is "tile" for a vector tile, otherwise the request's host;
// an unparsable address has no kind.
func requestKind(address string) string {
	parsed, err := url.Parse(address)
	switch {
	case err != nil:
		return ""
	case strings.HasSuffix(parsed.Path, ".pbf"):
		return "tile"
	}
	return parsed.Host
}

// browserNameReplies answers the controlled official name sources: the
// failing search text meets a hostile failure, every other request the usable
// fixture whose one candidate resolves through the population lookup.
func browserNameReplies(request *http.Request) upstreamReply {
	for _, values := range request.URL.Query() {
		if slices.Contains(values, browserFailingSearch) {
			return upstreamReply{status: http.StatusBadGateway, body: hostileBody}
		}
	}
	return routed(upstreamReply{status: http.StatusOK, body: "[" + providerPopulationReply + "]"},
		upstreamReply{status: http.StatusOK, body: providerPopulationReply}, upstreamReply{status: http.StatusOK, body: providerItemReply})(request)
}

// In one owned run, Chromium drives the generated gl/es pages through real
// Caddy, the production API, controlled sources and the real database; the
// request report, external deliveries, source requests, logs and storage
// must all show the same private request path.
func TestLocationExperiencePrivacyBrowserKeepsRequestPathPrivate(t *testing.T) {
	api, site, _ := startPrivacyProxy(t)
	api.names.answer(browserNameReplies)
	receiver := startPrivacyReceiver(t)
	before := takeSnapshot(t, api.pool)
	run := privacyBrowserRun{origin: site.BaseURL, receiverPort: receiver.port(),
		report: filepath.Join(t.TempDir(), "report.json"), runID: newPrivacyRunID(t)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	output, err := runPrivacyBrowser(ctx, t, run)
	t.Logf("proof output:\n%s", output)
	report, readErr := readBrowserReport(run.report)
	if err != nil || readErr != nil || !report.Complete {
		t.Fatalf("browser proof: %v; report: %v, complete=%t", err, readErr, report.Complete)
	}
	assertNoBrowserProcess(t, run.runID)
	// A complete report's findings do not stop the remaining evidence checks.
	if problems := checkBrowserReport(report, run.runID); len(problems) != 0 {
		t.Errorf("browser report rejected:\n%s", strings.Join(problems, "\n"))
	}
	assertBrowserBodies(t, report)

	assertUnchangedExcept(t, before, takeSnapshot(t, api.pool), api.ownedCacheRows(t))
	typed := coordinateForms(interiorInput, exteriorInput)
	visitor := []string{browserCookie, browserUserAgent}
	private := append(append(slices.Clone(typed), visitor...), sentinelName, browserFailingSearch)
	receiver.assertMatches(t, report, site.BaseURL, append(slices.Clone(typed), sentinelName, browserFailingSearch, "San Martiño"))
	api.assertBrowserSources(t, typed, visitor)
	cache, payloads := api.ownedCacheText(t)
	if payloads == 0 {
		t.Fatal("the accepted consultations stored no raw response")
	}
	assertNoLeak(t, "owned cache", cache, private)

	forbidden := append(private, privateValues...)
	forbidden = append(forbidden, hostileWeatherDetail, privacyForecastKey, os.Getenv("DATABASE_URL"))
	logs, proxy := api.logs.String(), site.Output.String()
	for _, event := range []string{"msg=location.search", `"serving initial configuration"`} {
		if !strings.Contains(logs+proxy, event) {
			t.Fatalf("captures missed %q", event)
		}
	}
	assertNoLeak(t, "application logs", logs, forbidden)
	assertNoLeak(t, "proxy output", proxy, forbidden)
}

// assertBrowserBodies requires the API bodies Chromium sent to be the
// proof's typed values, so Go and the proof agree on every sentinel.
func assertBrowserBodies(t *testing.T, report privacyBrowserReport) {
	t.Helper()
	for _, scenario := range report.Scenarios {
		var bodies strings.Builder
		for _, call := range scenario.API {
			bodies.WriteString(call.Body)
		}
		for _, value := range []string{sentinelName, browserFailingSearch, `"latitude":42.8806137`, `"longitude":-6.5980271`} {
			if !strings.Contains(bodies.String(), value) {
				t.Errorf("%s: no API body carried %q", scenario.Name, value)
			}
		}
	}
}

// assertBrowserSources requires the name sources to receive the search text
// only as a CartoCiudad candidate query, and no source request to carry a
// typed coordinate or the visitor's cookie, agent or referrer.
func (a *privacyAPI) assertBrowserSources(t *testing.T, typed, visitor []string) {
	t.Helper()
	searched := false
	for _, request := range a.names.upstream.recorded() {
		text := request.URL.String() + " " + headerText(request.Header)
		if !strings.Contains(request.URL.Path, "/find") && !strings.Contains(request.URL.Path, "/items/") {
			searched = searched || strings.Contains(request.URL.RawQuery, url.QueryEscape(sentinelName))
			text = strings.ReplaceAll(strings.ReplaceAll(text, url.QueryEscape(sentinelName), ""), url.QueryEscape(browserFailingSearch), "")
		}
		assertNoLeak(t, "name source request", text, append(append(slices.Clone(typed), visitor...), sentinelName, browserFailingSearch))
		if request.Header.Get("Referer") != "" {
			t.Error("a name source request carried a referrer")
		}
	}
	if !searched {
		t.Fatal("the search text never reached the candidate source")
	}
	if len(a.weather.recorded()) == 0 {
		t.Fatal("no weather source request was observed")
	}
	for _, request := range a.weather.recorded() {
		assertNoLeak(t, "weather source request", request.url.String()+" "+headerText(request.header), append(slices.Clone(typed), visitor...))
	}
	if cell := a.cell(t, interiorInput); !slices.ContainsFunc(a.weather.recorded(), func(request sourceRequest) bool {
		centre, _ := requestedCentre(request.url.Query().Get("coords"))
		return centre == cell.Center
	}) {
		t.Fatal("the manual point was not consulted at its cell centre")
	}
}

func headerText(header http.Header) string {
	var text strings.Builder
	for name, values := range header {
		text.WriteString(name + ": " + strings.Join(values, ",") + "\n")
	}
	return text.String()
}

// validBrowserReport is a synthetic complete report the checker accepts.
func validBrowserReport(runID string) privacyBrowserReport {
	report := privacyBrowserReport{Complete: true, RunID: runID}
	report.Control.URL, report.Control.Referer = "https://www.ign.es"+receiverControlPath, "http://127.0.0.1:1/control"
	bodies := map[string]string{geographicNameSearchesPath: `{"text":"a"}`, geographicNameResolutionsPath: `{"source":"ngbe","id":"1"}`,
		locationEvaluationsPath: `{"latitude":43,"longitude":-8,"durationHours":2}`}
	for _, name := range privacyBrowserScenarios {
		scenario := privacyBrowserScenario{Name: name, Steps: slices.Clone(privacyBrowserSteps), External: []privacyExternalCall{
			{URL: "https://vt-mapabase.idee.es/t.pbf", Phase: "map"}, {URL: "https://www.scne.es/", Phase: "navigation"}}}
		for path, calls := range map[string]int{geographicNameSearchesPath: 2, geographicNameResolutionsPath: 1, locationEvaluationsPath: 3} {
			for range calls {
				scenario.API = append(scenario.API, privacyBrowserCall{Method: http.MethodPost, Path: path, Body: bodies[path]})
			}
		}
		report.Scenarios = append(report.Scenarios, scenario)
	}
	return report
}

// The report check accepts only a complete run: each shortfall a proof
// could report is rejected, so its silence is evidence.
func TestLocationExperiencePrivacyBrowserReportCheckRejectsShortfalls(t *testing.T) {
	if problems := checkBrowserReport(validBrowserReport("lp-1"), "lp-1"); len(problems) != 0 {
		t.Fatalf("valid report rejected: %v", problems)
	}
	for name, spoil := range map[string]func(*privacyBrowserReport){
		"incomplete":          func(r *privacyBrowserReport) { r.Complete = false },
		"other run":           func(r *privacyBrowserReport) { r.RunID = "lp-2" },
		"no control":          func(r *privacyBrowserReport) { r.Control.Referer = "" },
		"zero scenarios":      func(r *privacyBrowserReport) { r.Scenarios = nil },
		"missing scenario":    func(r *privacyBrowserReport) { r.Scenarios = r.Scenarios[:3] },
		"skipped step":        func(r *privacyBrowserReport) { r.Scenarios[1].Steps = r.Scenarios[1].Steps[1:] },
		"reported problem":    func(r *privacyBrowserReport) { r.Scenarios[2].Problems = []string{"console error"} },
		"broadened body":      func(r *privacyBrowserReport) { r.Scenarios[0].API[0].Body = `{"text":"a","url":"b"}` },
		"query string":        func(r *privacyBrowserReport) { r.Scenarios[0].API[0].Query = "?text=a" },
		"extra evaluation":    func(r *privacyBrowserReport) { r.Scenarios[3].API = append(r.Scenarios[3].API, r.Scenarios[3].API[5]) },
		"external referrer":   func(r *privacyBrowserReport) { r.Scenarios[0].External[0].Referer = "http://127.0.0.1:1/" },
		"external cookie":     func(r *privacyBrowserReport) { r.Scenarios[0].External[1].Cookie = "visitor=a" },
		"request outside map": func(r *privacyBrowserReport) { r.Scenarios[0].External[0].Phase = "other" },
		"no navigation":       func(r *privacyBrowserReport) { r.Scenarios[0].External = r.Scenarios[0].External[:1] },
	} {
		report := validBrowserReport("lp-1")
		spoil(&report)
		if problems := checkBrowserReport(report, "lp-1"); len(problems) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}
