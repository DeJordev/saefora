//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/deploy/caddy/caddytest"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

// Localized texts of the generated shells and error documents.
const (
	loadingGL     = "Cargando a ruta."
	loadingES     = "Cargando la ruta."
	unavailableGL = "Esta ruta non está dispoñible."
	unavailableES = "Esta ruta no está disponible."
	failureGL     = "Non puidemos cargar a ruta. Téntao de novo."
	failureES     = "No pudimos cargar la ruta. Inténtalo de nuevo."
)

// generatedRoutes are the published routes of the proof, generated before
// their publication changes. Their names differ because generation refuses
// route pages that share a title.
type generatedRoutes struct {
	current, replaced, withdrawn, expiring uuid.UUID
	expires                                time.Time
}

func publishGeneratedRoutes(t *testing.T, f stagingFixture) generatedRoutes {
	t.Helper()
	r := generatedRoutes{expires: time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)}
	r.current, _ = f.publishEvaluationInputTrack(t, generatedDetailSlotCurrent, func(routeID uuid.UUID) {
		// Beyond the evaluated twelve hours, the page still shows the route.
		f.editDraft(t, routeID, 1, drafts.EditInput{NameGL: drafts.Set("Ruta vixente de proba"), IntendedDurationMinutes: drafts.Set(845)})
	})
	r.replaced, _ = f.publishEvaluationInputTrack(t, generatedDetailSlotReplaced, func(routeID uuid.UUID) {
		f.editDraft(t, routeID, 1, drafts.EditInput{NameGL: drafts.Set("Ruta substituída de proba")})
	})
	r.withdrawn, _ = f.publishEvaluationInputTrack(t, generatedDetailSlotWithdrawn, func(routeID uuid.UUID) {
		f.editDraft(t, routeID, 1, drafts.EditInput{NameGL: drafts.Set("Ruta retirada de proba")})
	})
	r.expiring, _ = f.publishEvaluationInputTrack(t, generatedDetailSlotExpiring, func(routeID uuid.UUID) {
		f.editDraft(t, routeID, 1, drafts.EditInput{NameGL: drafts.Set("Ruta con permiso de proba"), PermissionExpiresAt: drafts.Set(r.expires)})
	})
	return r
}

type pageCase struct {
	method  string
	path    string
	status  int
	present []string
	absent  []string
}

// assertPages requests every case verbatim through Caddy. Route-space
// answers, including errors, must never be stored; only the guard's
// permanent slash redirect, which carries no route data, may be.
func assertPages(t *testing.T, baseURL string, cases map[string]pageCase) {
	t.Helper()
	for name, test := range cases {
		method := test.method
		if method == "" {
			method = http.MethodGet
		}
		got := caddytest.Send(t, baseURL, method, test.path, nil)
		if got.Status != test.status {
			t.Errorf("%s: status %d, want %d: %.300q", name, got.Status, test.status, got.Body)
		}
		routeSpace := strings.HasPrefix(test.path, "/rutas/") || strings.HasPrefix(test.path, "/es/rutas/")
		if routeSpace && got.Status != http.StatusPermanentRedirect && got.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control %q, want no-store", name, got.Header.Get("Cache-Control"))
		}
		assertBody(t, name, got.Body, test.present, test.absent)
	}
}

func assertBody(t *testing.T, name, body string, present, absent []string) {
	t.Helper()
	for _, text := range present {
		if !strings.Contains(body, text) {
			t.Errorf("%s: body lacks %q", name, text)
		}
	}
	for _, text := range absent {
		if strings.Contains(body, text) {
			t.Errorf("%s: body carries %q", name, text)
		}
	}
}

func TestRouteExperienceGeneratedDetail_ServesGeneratedPagesThroughRealCaddy(t *testing.T) {
	f := newStagingFixture(t)
	key := signingKey(t)
	routes := publishGeneratedRoutes(t, f)
	var clock atomic.Pointer[time.Time]
	beforeExpiry := routes.expires.Add(-time.Microsecond)
	clock.Store(&beforeExpiry)
	apiAddr := serveWithAvailability(t, evaluationOperations(f, time.Now, key, silentLogger()), f.store, key, &clock)
	apiBase := "http://" + apiAddr
	currentGL, currentES := publicName(t, apiAddr, routes.current)
	expiringGL, _ := publicName(t, apiAddr, routes.expiring)
	tokens := map[uuid.UUID]string{}
	for _, id := range []uuid.UUID{routes.current, routes.replaced, routes.withdrawn, routes.expiring} {
		tokens[id] = expectedToken(t, key, id, publicRevisionID(t, f.pool, id))
	}

	output := filepath.Join(t.TempDir(), "route-pages")
	first := releaseFiles(t, mustBuildRoutePages(t, apiBase, output))
	release := mustBuildRoutePages(t, apiBase, output)
	files := releaseFiles(t, release)
	assertSameRelease(t, first, files)
	for _, id := range []uuid.UUID{routes.current, routes.replaced, routes.withdrawn, routes.expiring} {
		for _, locale := range []string{"", "es/"} {
			if _, ok := files["artifacts/routes/"+locale+id.String()+"/"+tokens[id]+"/index.html"]; !ok {
				t.Fatalf("release lacks the %q artifact of %s", locale, id)
			}
		}
		assertNoRouteData(t, files, tokens[id])
		assertNoRouteData(t, withoutPublicRoutes(files), id.String())
		assertListed(t, files, id)
	}
	assertNoRouteData(t, withoutPublicRoutes(files), currentGL, currentES, expiringGL)

	// Publication changes after generation, then a failed local generation.
	f.replaceWithPointCorrection(t, routes.replaced, nil)
	if _, err := f.publisher(time.Now()).Withdraw(context.Background(), withdrawal(routes.withdrawn, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	fresh, _ := f.publishEvaluationInputTrack(t, generatedDetailSlotNew, nil)
	if log, err := buildRoutePages(t, "http://"+caddytest.ReserveClosedAddr(t), output); err == nil {
		t.Fatalf("generation against an absent API succeeded:\n%s", log)
	}
	if active, err := filepath.EvalSymlinks(filepath.Join(output, "current")); err != nil || active != release {
		t.Fatalf("active release %q, %v; want %q kept", active, err, release)
	}

	baseURL := caddytest.StartRelease(t, apiAddr, filepath.Join(output, "current"))
	current, withdrawn, replaced := "/rutas/"+routes.current.String()+"/", "/rutas/"+routes.withdrawn.String()+"/", "/rutas/"+routes.replaced.String()+"/"
	expiring, freshPath := "/rutas/"+routes.expiring.String()+"/", "/rutas/"+fresh.String()+"/"
	oldFacts := []string{currentGL, currentES, routes.replaced.String(), tokens[routes.replaced], tokens[routes.withdrawn]}
	shellGL := []string{loadingGL, `lang="gl"`}
	notFoundGL, notFoundES := []string{unavailableGL, `href="/rutas/"`}, []string{unavailableES, `href="/es/rutas/"`}

	assertPages(t, baseURL, map[string]pageCase{
		"current without JS": {path: current, status: 200, present: []string{currentGL, "14 h 5 min", `lang="gl"`,
			`rel="canonical" href="https://saefora.com` + current + `"`, `hreflang="es"`}},
		"current es": {path: "/es" + current, status: 200, present: []string{currentES, `lang="es"`,
			`rel="canonical" href="https://saefora.com/es` + current + `"`, `hreflang="gl"`}},
		"current index alias":  {path: current + "index.html", status: 200, present: []string{currentGL}},
		"current head":         {method: http.MethodHead, path: current, status: 200},
		"current payload":      {path: current + "_payload.json", status: 200, present: []string{tokens[routes.current]}},
		"current payload es":   {path: "/es" + current + "_payload.json", status: 200, present: []string{tokens[routes.current]}},
		"bare path redirects":  {path: strings.TrimSuffix(current, "/"), status: 308},
		"expiring before":      {path: expiring, status: 200, present: []string{expiringGL}},
		"replaced shell":       {path: replaced, status: 200, present: shellGL, absent: oldFacts},
		"replaced shell es":    {path: "/es" + replaced, status: 200, present: []string{loadingES, `lang="es"`}, absent: oldFacts},
		"replaced old payload": {path: replaced + "_payload.json", status: 404, present: notFoundGL, absent: oldFacts},
		"new route shell":      {path: freshPath, status: 200, present: shellGL, absent: []string{fresh.String() + `/"`}},
		"new route payload es": {path: "/es" + freshPath + "_payload.json", status: 404, present: notFoundES},
		"withdrawn":            {path: withdrawn, status: 404, present: notFoundGL, absent: oldFacts},
		"withdrawn es index":   {path: "/es" + withdrawn + "index.html", status: 404, present: notFoundES, absent: oldFacts},
		"withdrawn payload":    {path: withdrawn + "_payload.json", status: 404, present: notFoundGL, absent: oldFacts},
		"withdrawn head":       {method: http.MethodHead, path: withdrawn, status: 404},
		"encoded slash":        {path: strings.TrimSuffix(withdrawn, "/") + "%2Findex.html", status: 404, absent: oldFacts},
		"stale token path":     {path: withdrawn + tokens[routes.withdrawn] + "/index.html", status: 404, absent: oldFacts},
		"artifact tree path": {path: "/routes/" + routes.current.String() + "/" + tokens[routes.current] + "/index.html",
			status: 404, absent: oldFacts},
		"shell file path": {path: "/shell/index.html", status: 404, absent: []string{loadingGL}},
	})

	atExpiry := routes.expires
	clock.Store(&atExpiry)
	assertPages(t, baseURL, map[string]pageCase{
		"expiring at expiry":    {path: expiring, status: 404, present: notFoundGL, absent: []string{expiringGL}},
		"expiring payload es":   {path: "/es" + expiring + "_payload.json", status: 404, present: notFoundES},
		"current still served":  {path: current, status: 200, present: []string{currentGL}},
		"replaced shell intact": {path: replaced, status: 200, present: shellGL},
	})

	// Without verification the site answers the localized temporary error,
	// whose retry reloads the same URL, and never a route page.
	unverified := caddytest.StartRelease(t, caddytest.ReserveClosedAddr(t), filepath.Join(output, "current"))
	assertPages(t, unverified, map[string]pageCase{
		"failure": {path: current, status: 502, present: []string{failureGL, `href=""`, `href="/rutas/"`},
			absent: []string{currentGL, loadingGL}},
		"failure es": {path: "/es" + current, status: 502, present: []string{failureES, `href=""`, `href="/es/rutas/"`},
			absent: []string{currentES, loadingES}},
	})
}
