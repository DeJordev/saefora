// Package caddy_test proves the route guard in route-guard.caddy against the
// Caddy version pinned in tools/caddy/go.mod. A stub replaces the Go
// availability check and fixtures copy the prerendered client's layout, each
// carrying a sentinel so a leaked artifact is detectable in any response.
package caddy_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/deploy/caddy/caddytest"
)

// Route ids, one per availability scenario.
const (
	routeCurrent   = "0b6a4a52-6d0e-4c43-9d7a-1f2b3c4d5e01"
	routeReplaced  = "0b6a4a52-6d0e-4c43-9d7a-1f2b3c4d5e02"
	routeNew       = "0b6a4a52-6d0e-4c43-9d7a-1f2b3c4d5e03"
	routeWithdrawn = "0b6a4a52-6d0e-4c43-9d7a-1f2b3c4d5e04"
	routeFailing   = "0b6a4a52-6d0e-4c43-9d7a-1f2b3c4d5e05"
	routeNoToken   = "0b6a4a52-6d0e-4c43-9d7a-1f2b3c4d5e06"
	routeBadToken  = "0b6a4a52-6d0e-4c43-9d7a-1f2b3c4d5e07"
	routeHanging   = "0b6a4a52-6d0e-4c43-9d7a-1f2b3c4d5e08"
)

// Sentinels that must never appear in any response: superseded or withdrawn
// artifacts, artifacts of routes whose check did not succeed, and route pages
// left in the public site root, which the guard must never consult.
var forbiddenSentinels = []string{
	"OLD-CURRENT", "OLD-REPLACED", "WITHDRAWN-ARTIFACT", "FAILING-ARTIFACT",
	"NO-TOKEN-ARTIFACT", "BAD-TOKEN-ARTIFACT", "LEAKED-SITE-ROOT",
}

var (
	tokenCurrent    = caddytest.PublicationToken("current")
	tokenCurrentOld = caddytest.PublicationToken("current-old")
	tokenReplaced   = caddytest.PublicationToken("replaced-new")
	tokenReplacedV1 = caddytest.PublicationToken("replaced-old")
	tokenNew        = caddytest.PublicationToken("new")
	tokenWithdrawn  = caddytest.PublicationToken("withdrawn")
	tokenFailing    = caddytest.PublicationToken("failing")
	tokenNoToken    = caddytest.PublicationToken("no-token")
	tokenBadToken   = caddytest.PublicationToken("bad-token")
)

func checkRoutes() map[string]checkRoute {
	return map[string]checkRoute{
		routeCurrent:   {answer: answerAvailable, token: tokenCurrent},
		routeReplaced:  {answer: answerAvailable, token: tokenReplaced},
		routeNew:       {answer: answerAvailable, token: tokenNew},
		routeWithdrawn: {answer: answerUnavailable},
		routeFailing:   {answer: answerFailure},
		routeNoToken:   {answer: answerWithoutToken},
		routeBadToken:  {answer: answerInvalidToken, token: tokenBadToken},
		routeHanging:   {answer: answerHang},
	}
}

// siteFiles is the public site root. The route pages in it are traps: a
// correct guard serves route paths only from the artifact root.
func siteFiles() map[string]string {
	return map[string]string{
		"index.html":                                 "HOME",
		"404.html":                                   "GENERIC-NOT-FOUND",
		"rutas/index.html":                           "CATALOGUE-GL",
		"es/rutas/index.html":                        "CATALOGUE-ES",
		"en/routes/index.html":                       "CATALOGUE-EN",
		"fr/itineraires/index.html":                  "CATALOGUE-FR",
		"de/routen/index.html":                       "CATALOGUE-DE",
		"rutas/" + routeCurrent + "/index.html":      "LEAKED-SITE-ROOT current",
		"rutas/" + routeWithdrawn + "/index.html":    "LEAKED-SITE-ROOT withdrawn",
		"es/rutas/" + routeWithdrawn + "/index.html": "LEAKED-SITE-ROOT withdrawn es",
	}
}

func artifactFiles() map[string]string {
	files := map[string]string{
		"shell/index.html":    "LOADING-GL",
		"shell/es/index.html": "LOADING-ES",
	}
	add := func(id, token, sentinel string) {
		files["routes/"+id+"/"+token+"/index.html"] = sentinel + " document gl"
		files["routes/"+id+"/"+token+"/_payload.json"] = sentinel + " payload gl"
		files["routes/es/"+id+"/"+token+"/index.html"] = sentinel + " document es"
		files["routes/es/"+id+"/"+token+"/_payload.json"] = sentinel + " payload es"
	}
	for _, locale := range []string{"en", "fr", "de"} {
		files["shell/"+locale+"/index.html"] = "LOADING-" + strings.ToUpper(locale)
		files["routes/"+locale+"/"+routeCurrent+"/"+tokenCurrent+"/index.html"] = "CURRENT document " + locale
		files["routes/"+locale+"/"+routeCurrent+"/"+tokenCurrent+"/_payload.json"] = "CURRENT payload " + locale
	}
	add(routeCurrent, tokenCurrent, "CURRENT")
	add(routeCurrent, tokenCurrentOld, "OLD-CURRENT")
	add(routeReplaced, tokenReplacedV1, "OLD-REPLACED")
	add(routeWithdrawn, tokenWithdrawn, "WITHDRAWN-ARTIFACT")
	add(routeFailing, tokenFailing, "FAILING-ARTIFACT")
	add(routeNoToken, tokenNoToken, "NO-TOKEN-ARTIFACT")
	add(routeBadToken, tokenBadToken, "BAD-TOKEN-ARTIFACT")

	return files
}

// guardCase is one request and its expected observable outcome. checkedRoute
// names the route the guard must ask about; empty means no check may happen.
type guardCase struct {
	method       string
	path         string
	header       http.Header
	wantStatus   int
	wantBody     string
	wantLocation string
	checkedRoute string
}

func guardCases() map[string]guardCase {
	current := "/rutas/" + routeCurrent
	currentES := "/es/rutas/" + routeCurrent
	withdrawn := "/rutas/" + routeWithdrawn

	cases := map[string]guardCase{
		"current document":           {path: current + "/", wantStatus: 200, wantBody: "CURRENT document gl", checkedRoute: routeCurrent},
		"current index alias":        {path: current + "/index.html", wantStatus: 200, wantBody: "CURRENT document gl", checkedRoute: routeCurrent},
		"current document es":        {path: currentES + "/", wantStatus: 200, wantBody: "CURRENT document es", checkedRoute: routeCurrent},
		"current with selected date": {path: current + "/?date=2026-10-02", wantStatus: 200, wantBody: "CURRENT document gl", checkedRoute: routeCurrent},
		"current payload":            {path: current + "/_payload.json", wantStatus: 200, wantBody: "CURRENT payload gl", checkedRoute: routeCurrent},
		"current payload es":         {path: currentES + "/_payload.json?build=1", wantStatus: 200, wantBody: "CURRENT payload es", checkedRoute: routeCurrent},
		"current head":               {method: http.MethodHead, path: current + "/", wantStatus: 200, checkedRoute: routeCurrent},
		"bare path redirects":        {path: current, wantStatus: 308, wantLocation: current + "/"},
		"bare path keeps query":      {path: currentES + "?date=2026-10-02", wantStatus: 308, wantLocation: currentES + "/?date=2026-10-02"},
		"replaced shows shell":       {path: "/rutas/" + routeReplaced + "/", wantStatus: 200, wantBody: "LOADING-GL", checkedRoute: routeReplaced},
		"replaced shows shell es":    {path: "/es/rutas/" + routeReplaced + "/", wantStatus: 200, wantBody: "LOADING-ES", checkedRoute: routeReplaced},
		"replaced old payload":       {path: "/rutas/" + routeReplaced + "/_payload.json", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeReplaced},
		"new route shows shell":      {path: "/rutas/" + routeNew + "/", wantStatus: 200, wantBody: "LOADING-GL", checkedRoute: routeNew},
		"new route payload":          {path: "/es/rutas/" + routeNew + "/_payload.json", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeNew},
		"withdrawn document":         {path: withdrawn + "/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"withdrawn document es":      {path: "/es/rutas/" + routeWithdrawn + "/index.html", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"withdrawn payload":          {path: withdrawn + "/_payload.json", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"withdrawn head":             {method: http.MethodHead, path: withdrawn + "/", wantStatus: 404, checkedRoute: routeWithdrawn},
		"check failure blocks":       {path: "/rutas/" + routeFailing + "/", wantStatus: 503, wantBody: "503", checkedRoute: routeFailing},
		"missing token blocks":       {path: "/rutas/" + routeNoToken + "/", header: http.Header{"X-Saefora-Publication-Token": {tokenNoToken}}, wantStatus: 503, wantBody: "503", checkedRoute: routeNoToken},
		"invalid token blocks":       {path: "/rutas/" + routeBadToken + "/", wantStatus: 503, wantBody: "503", checkedRoute: routeBadToken},
		"post is not served":         {method: http.MethodPost, path: current + "/", wantStatus: 405, wantBody: "405", checkedRoute: routeCurrent},
		"uppercase id fails closed":  {path: "/rutas/" + strings.ToUpper(routeCurrent) + "/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND"},
		"unknown file fails closed":  {path: withdrawn + "/index.htm", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND"},
		"nested path fails closed":   {path: withdrawn + "/extra/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND"},
		"encoded slash is guarded":   {path: withdrawn + "%2Findex.html", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"encoded letter is guarded":  {path: withdrawn + "/%69ndex.html", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"encoded prefix is guarded":  {path: "/%72utas/" + routeWithdrawn + "/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"double slash is guarded":    {path: "//rutas/" + routeWithdrawn + "/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"dot segment is guarded":     {path: "/rutas/./" + routeWithdrawn + "/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"parent segment is guarded":  {path: "/es/../rutas/" + routeWithdrawn + "/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn},
		"internal check is private":  {path: "/internal/route-availability?route=" + routeCurrent, wantStatus: 404, wantBody: "GENERIC-NOT-FOUND"},
		"internal root is private":   {path: "/internal", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND"},
		"catalogue is unguarded":     {path: "/rutas/", wantStatus: 200, wantBody: "CATALOGUE-GL"},
		"catalogue es is unguarded":  {path: "/es/rutas/", wantStatus: 200, wantBody: "CATALOGUE-ES"},
	}
	addLocaleGuardCases(cases)

	return cases
}

// addLocaleGuardCases repeats the guard's guarantees under each localized
// route space, whose slugs differ from the Galician one.
func addLocaleGuardCases(cases map[string]guardCase) {
	for locale, catalogue := range map[string]string{"en": "/en/routes/", "fr": "/fr/itineraires/", "de": "/de/routen/"} {
		upper := strings.ToUpper(locale)
		current, withdrawn := catalogue+routeCurrent, catalogue+routeWithdrawn
		cases[locale+" current document"] = guardCase{path: current + "/", wantStatus: 200, wantBody: "CURRENT document " + locale, checkedRoute: routeCurrent}
		cases[locale+" current payload"] = guardCase{path: current + "/_payload.json", wantStatus: 200, wantBody: "CURRENT payload " + locale, checkedRoute: routeCurrent}
		cases[locale+" bare path redirects"] = guardCase{path: current, wantStatus: 308, wantLocation: current + "/"}
		cases[locale+" replaced shows shell"] = guardCase{path: catalogue + routeReplaced + "/", wantStatus: 200, wantBody: "LOADING-" + upper, checkedRoute: routeReplaced}
		cases[locale+" withdrawn document"] = guardCase{path: withdrawn + "/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND", checkedRoute: routeWithdrawn}
		cases[locale+" nested path fails closed"] = guardCase{path: withdrawn + "/extra/", wantStatus: 404, wantBody: "GENERIC-NOT-FOUND"}
		cases[locale+" catalogue is unguarded"] = guardCase{path: catalogue, wantStatus: 200, wantBody: "CATALOGUE-" + upper}
	}
}

func TestRouteGuard(t *testing.T) {
	stub, checkAddr := startStub(t, checkRoutes())
	siteRoot, artifactRoot := t.TempDir(), t.TempDir()
	caddytest.WriteTree(t, siteRoot, siteFiles())
	caddytest.WriteTree(t, artifactRoot, artifactFiles())
	baseURL := caddytest.Start(t, checkAddr, siteRoot, artifactRoot)

	for name, test := range guardCases() {
		t.Run(name, func(t *testing.T) {
			stub.takeCalls()
			method := test.method
			if method == "" {
				method = http.MethodGet
			}

			got := caddytest.Send(t, baseURL, method, test.path, test.header)

			assertResponse(t, test, got)
			assertCheck(t, test, method, stub.takeCalls())
		})
	}
}

func assertResponse(t *testing.T, test guardCase, got caddytest.Response) {
	t.Helper()

	if got.Status != test.wantStatus {
		t.Fatalf("status = %d, want %d; body %q", got.Status, test.wantStatus, got.Body)
	}
	if !strings.Contains(got.Body, test.wantBody) {
		t.Errorf("body = %q, want it to contain %q", got.Body, test.wantBody)
	}
	if location := got.Header.Get("Location"); location != test.wantLocation {
		t.Errorf("Location = %q, want %q", location, test.wantLocation)
	}
	for _, sentinel := range forbiddenSentinels {
		if strings.Contains(got.Body, sentinel) {
			t.Errorf("body leaks %q: %q", sentinel, got.Body)
		}
	}
	if test.checkedRoute != "" {
		if cacheControl := got.Header.Get("Cache-Control"); cacheControl != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", cacheControl)
		}
	}
}

func assertCheck(t *testing.T, test guardCase, method string, calls []checkCall) {
	t.Helper()

	if test.checkedRoute == "" {
		if len(calls) != 0 {
			t.Fatalf("checks = %+v, want none", calls)
		}
		return
	}
	if len(calls) != 1 {
		t.Fatalf("checks = %+v, want exactly one for %s", calls, test.checkedRoute)
	}
	call := calls[0]
	if call.route != test.checkedRoute || call.method != http.MethodGet || call.forwardedVerb != method {
		t.Errorf("check = %+v, want GET for route %s forwarding %s", call, test.checkedRoute, method)
	}
	if call.forwardedURI != test.path {
		t.Errorf("X-Forwarded-Uri = %q, want %q", call.forwardedURI, test.path)
	}
}

// TestRouteGuardIgnoresClientForwardingHeaders proves a client cannot steer the
// check: Caddy overwrites the forwarded URI and drops a client-supplied token.
func TestRouteGuardIgnoresClientForwardingHeaders(t *testing.T) {
	stub, checkAddr := startStub(t, checkRoutes())
	siteRoot, artifactRoot := t.TempDir(), t.TempDir()
	caddytest.WriteTree(t, siteRoot, siteFiles())
	caddytest.WriteTree(t, artifactRoot, artifactFiles())
	baseURL := caddytest.Start(t, checkAddr, siteRoot, artifactRoot)

	path := "/rutas/" + routeCurrent + "/"
	header := http.Header{
		"X-Forwarded-Uri":             {"/rutas/" + routeWithdrawn + "/"},
		"X-Saefora-Publication-Token": {tokenCurrentOld},
	}
	got := caddytest.Send(t, baseURL, http.MethodGet, path, header)

	if got.Status != http.StatusOK || !strings.Contains(got.Body, "CURRENT document gl") {
		t.Fatalf("got %d %q, want the current artifact", got.Status, got.Body)
	}
	calls := stub.takeCalls()
	if len(calls) != 1 || calls[0].forwardedURI != path {
		t.Fatalf("checks = %+v, want one forwarding %s", calls, path)
	}
}

// TestRouteGuardBlocksWithoutAnswer covers a check that never answers and one
// that cannot be reached: both block the route within the guard's bound.
func TestRouteGuardBlocksWithoutAnswer(t *testing.T) {
	_, checkAddr := startStub(t, checkRoutes())
	siteRoot, artifactRoot := t.TempDir(), t.TempDir()
	caddytest.WriteTree(t, siteRoot, siteFiles())
	caddytest.WriteTree(t, artifactRoot, artifactFiles())

	tests := map[string]struct {
		checkAddr string
		route     string
	}{
		"hanging check":     {checkAddr: checkAddr, route: routeHanging},
		"unreachable check": {checkAddr: caddytest.ReserveClosedAddr(t), route: routeCurrent},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			baseURL := caddytest.Start(t, test.checkAddr, siteRoot, artifactRoot)

			started := time.Now()
			got := caddytest.Send(t, baseURL, http.MethodGet, "/rutas/"+test.route+"/", nil)

			if got.Status < 500 {
				t.Fatalf("status = %d, want a server error; body %q", got.Status, got.Body)
			}
			if strings.Contains(got.Body, "CURRENT") {
				t.Errorf("body leaks the artifact: %q", got.Body)
			}
			if elapsed := time.Since(started); elapsed > 8*time.Second {
				t.Errorf("blocked after %s, want within the 5s check bound", elapsed)
			}
		})
	}
}

// Every locale's route space answers its errors with that locale's documents.
func TestRouteErrorsAreLocalized(t *testing.T) {
	_, checkAddr := startStub(t, checkRoutes())
	release := t.TempDir()
	caddytest.WriteTree(t, release, map[string]string{
		"public/404.html":    "SITE-NOT-FOUND",
		"errors/404.html":    "NOT-FOUND-GL",
		"errors/es/404.html": "NOT-FOUND-ES",
		"errors/en/404.html": "NOT-FOUND-EN",
		"errors/fr/404.html": "NOT-FOUND-FR",
		"errors/de/404.html": "NOT-FOUND-DE",
	})
	baseURL := caddytest.StartRelease(t, checkAddr, release)

	for catalogue, want := range map[string]string{
		"/rutas/": "NOT-FOUND-GL", "/es/rutas/": "NOT-FOUND-ES", "/en/routes/": "NOT-FOUND-EN",
		"/fr/itineraires/": "NOT-FOUND-FR", "/de/routen/": "NOT-FOUND-DE",
	} {
		got := caddytest.Send(t, baseURL, http.MethodGet, catalogue+routeWithdrawn+"/", nil)
		if got.Status != http.StatusNotFound || got.Body != want {
			t.Errorf("%s: status %d body %q, want 404 %q", catalogue, got.Status, got.Body, want)
		}
	}
}
