package caddy_test

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/deploy/caddy/caddytest"
)

type productionUpstream struct {
	check *checkStub
}

func (u *productionUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v1/health/ready" {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("{\"status\":\"ready\"}\n"))
		return
	}
	if r.URL.Path == "/api/v1/forecast-status" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"status\":\"ok\"}\n"))
		return
	}
	u.check.ServeHTTP(w, r)
}

func startProductionUpstream(t *testing.T) string {
	t.Helper()

	upstream := &productionUpstream{check: &checkStub{routes: checkRoutes()}}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}

func productionReleaseFiles(includeSiteErrors bool) map[string]string {
	files := map[string]string{
		"public/index.html":          "HOME-GL",
		"public/200.html":            "TRAP-APP-200",
		"public/404.html":            "GENERIC-SITE-404",
		"public/rutas/index.html":    "CATALOGUE-GL",
		"public/es/index.html":       "HOME-ES",
		"public/es/rutas/index.html": "CATALOGUE-ES",
		"public/_nuxt/app.js":        "NUXT-BUNDLE",
		"public/fonts/body.woff2":    "FONT-BYTES",
		"public/robots.txt":          "User-agent: *\n",
		"public/sitemap.xml":         "<urlset/>",
		"artifacts/routes/" + routeCurrent + "/" + tokenCurrent + "/index.html":       "CURRENT-ROUTE-GL",
		"artifacts/routes/" + routeCurrent + "/" + tokenCurrent + "/_payload.json":    "CURRENT-PAYLOAD-GL",
		"artifacts/routes/es/" + routeCurrent + "/" + tokenCurrent + "/index.html":    "CURRENT-ROUTE-ES",
		"artifacts/routes/es/" + routeCurrent + "/" + tokenCurrent + "/_payload.json": "CURRENT-PAYLOAD-ES",
		"artifacts/shell/index.html":    "LOADING-GL",
		"artifacts/shell/es/index.html": "LOADING-ES",
		"errors/404.html":               "ROUTE-404-GL",
		"errors/error.html":             "ROUTE-ERR-GL",
		"errors/es/404.html":            "ROUTE-404-ES",
		"errors/es/error.html":          "ROUTE-ERR-ES",
	}
	if includeSiteErrors {
		files["errors/site/404.html"] = "SITE-404-GL"
		files["errors/site/es/404.html"] = "SITE-404-ES"
		files["errors/site/en/404.html"] = "SITE-404-EN"
		files["errors/site/fr/404.html"] = "SITE-404-FR"
		files["errors/site/de/404.html"] = "SITE-404-DE"
	}
	return files
}

func assertSecurityHeaders(t *testing.T, header http.Header) {
	t.Helper()

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "same-origin",
		"X-Frame-Options":        "DENY",
	}
	for name, expected := range want {
		if got := header.Get(name); got != expected {
			t.Errorf("%s = %q, want %q", name, got, expected)
		}
	}
	if got := header.Get("Permissions-Policy"); got == "" {
		t.Error("Permissions-Policy header is empty")
	}
}

func TestProductionCaddyfileValidates(t *testing.T) {
	if err := caddytest.ValidateProduction(t); err != nil {
		t.Fatal(err)
	}
}

func TestProductionIndexNowKeyFile(t *testing.T) {
	const key = "a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6"
	keyDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(keyDir, key+".txt"), []byte(key), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SAEFORA_INDEXNOW_DIR", keyDir)

	apiAddr := startProductionUpstream(t)
	releaseDir := t.TempDir()
	caddytest.WriteTree(t, releaseDir, productionReleaseFiles(true))

	site, err := caddytest.StartProduction(t, apiAddr, releaseDir, "saefora.com")
	if err != nil {
		t.Fatal(err)
	}

	got := caddytest.Send(t, site.BaseURL, http.MethodGet, "/"+key+".txt", nil)
	if got.Status != http.StatusOK {
		t.Fatalf("GET /<key>.txt status = %d, want 200; body %q", got.Status, got.Body)
	}
	if got.Body != key {
		t.Errorf("GET /<key>.txt body = %q, want %q", got.Body, key)
	}
	if ct := got.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q, want %q", ct, "text/plain; charset=utf-8")
	}
	assertSecurityHeaders(t, got.Header)

	missing := caddytest.Send(t, site.BaseURL, http.MethodGet, "/unknownkey123456.txt", nil)
	if missing.Status != http.StatusNotFound {
		t.Errorf("GET /unknownkey123456.txt status = %d, want 404", missing.Status)
	}

	robots := caddytest.Send(t, site.BaseURL, http.MethodGet, "/robots.txt", nil)
	if robots.Status != http.StatusOK || !strings.Contains(robots.Body, "User-agent: *") {
		t.Errorf("GET /robots.txt = %d %q, want 200 with public robots.txt", robots.Status, robots.Body)
	}
}

func TestProductionSiteEdgeBehavior(t *testing.T) {
	apiAddr := startProductionUpstream(t)
	releaseDir := t.TempDir()
	caddytest.WriteTree(t, releaseDir, productionReleaseFiles(true))

	var site caddytest.ProductionSite
	t.Run("site", func(t *testing.T) {
		var err error
		site, err = caddytest.StartProduction(t, apiAddr, releaseDir, "saefora.com")
		if err != nil {
			t.Fatal(err)
		}

		assertEdgeResponses(t, site.BaseURL)
		assertSectionRedirects(t, site.BaseURL)
		assertWWWRedirect(t, site.WWWBaseURL)
	})

	output := site.Output.String()
	if strings.Contains(output, `"http.log.access"`) {
		t.Errorf("access logging should stay disabled:\n%s", output)
	}
	if strings.Contains(output, "route-availability") || strings.Contains(output, "orden=distancia") {
		t.Errorf("captured log retains request paths/queries:\n%s", output)
	}
}

func assertEdgeResponses(t *testing.T, baseURL string) {
	t.Helper()

	cases := []struct {
		name      string
		path      string
		wantCode  int
		wantBody  string
		forbid    string
		wantCache string
	}{
		{"blocks 200 fallback", "/200.html", 404, "SITE-404-GL", "TRAP-APP-200", "no-store"},
		{"blocks 404 fallback", "/404.html", 404, "SITE-404-GL", "", "no-store"},
		{"blocks internal root", "/internal", 404, "SITE-404-GL", "", "no-store"},
		{"blocks internal check", "/internal/route-availability?route=" + routeCurrent, 404, "SITE-404-GL", "", "no-store"},
		{"gl unknown page", "/no-existe", 404, "SITE-404-GL", "", "no-store"},
		{"es unknown page", "/es/no-existe", 404, "SITE-404-ES", "", "no-store"},
		{"en unknown page", "/en/does-not-exist", 404, "SITE-404-EN", "", "no-store"},
		{"fr unknown page", "/fr/inexistant", 404, "SITE-404-FR", "", "no-store"},
		{"de unknown page", "/de/nicht-vorhanden", 404, "SITE-404-DE", "", "no-store"},
		{"gl withdrawn route", "/rutas/" + routeWithdrawn + "/", 404, "ROUTE-404-GL", "", "no-store"},
		{"es withdrawn route", "/es/rutas/" + routeWithdrawn + "/", 404, "ROUTE-404-ES", "", "no-store"},
		{"failing route check", "/rutas/" + routeFailing + "/", 503, "ROUTE-ERR-GL", "", "no-store"},
		{"current guarded route", "/rutas/" + routeCurrent + "/", 200, "CURRENT-ROUTE-GL", "", "no-store"},
		{"api readiness proxy", "/api/v1/health/ready", 200, `"status":"ready"`, "", "no-store"},
		{"api default no-store", "/api/v1/forecast-status", 200, `"status":"ok"`, "", "no-store"},
		{"immutable nuxt asset", "/_nuxt/app.js", 200, "NUXT-BUNDLE", "", "public, max-age=31536000, immutable"},
		{"missing immutable asset", "/_nuxt/missing.js", 404, "SITE-404-GL", "", "no-store"},
		{"immutable font asset", "/fonts/body.woff2", 200, "FONT-BYTES", "", "public, max-age=31536000, immutable"},
		{"home html", "/", 200, "HOME-GL", "", "no-cache"},
		{"robots txt", "/robots.txt", 200, "User-agent: *", "", "no-cache"},
		{"sitemap xml", "/sitemap.xml", 200, "<urlset/>", "", "no-cache"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := caddytest.Send(t, baseURL, http.MethodGet, tc.path, nil)
			if got.Status != tc.wantCode {
				t.Fatalf("status = %d, want %d; body %q", got.Status, tc.wantCode, got.Body)
			}
			if !strings.Contains(got.Body, tc.wantBody) {
				t.Errorf("body = %q, want substring %q", got.Body, tc.wantBody)
			}
			if tc.forbid != "" && strings.Contains(got.Body, tc.forbid) {
				t.Errorf("body leaks %q: %q", tc.forbid, got.Body)
			}
			if cache := got.Header.Get("Cache-Control"); cache != tc.wantCache {
				t.Errorf("Cache-Control = %q, want %q", cache, tc.wantCache)
			}
			assertSecurityHeaders(t, got.Header)
		})
	}
}

func assertSectionRedirects(t *testing.T, baseURL string) {
	t.Helper()

	paths := []string{
		"/es", "/rutas", "/localizacions", "/observacions", "/metodoloxia",
		"/fontes-e-licenzas", "/privacidade-e-condicions", "/estado-do-servizo",
		"/es/rutas", "/es/localizaciones", "/es/observaciones", "/es/metodologia",
		"/es/fuentes-y-licencias", "/es/privacidad-y-condiciones", "/es/estado-del-servicio",
		"/en", "/en/routes", "/en/locations", "/en/observations", "/en/methodology",
		"/en/sources-and-licenses", "/en/privacy-and-terms", "/en/service-status",
		"/fr", "/fr/itineraires", "/fr/lieux", "/fr/observations", "/fr/methodologie",
		"/fr/sources-et-licences", "/fr/confidentialite-et-conditions", "/fr/etat-du-service",
		"/de", "/de/routen", "/de/orte", "/de/beobachtungen", "/de/methodik",
		"/de/quellen-und-lizenzen", "/de/datenschutz-und-bedingungen", "/de/dienststatus",
	}
	for _, p := range paths {
		got := caddytest.Send(t, baseURL, http.MethodGet, p, nil)
		if got.Status != http.StatusPermanentRedirect || got.Header.Get("Location") != p+"/" {
			t.Errorf("%s -> %d Location=%q, want 308 %s/", p, got.Status, got.Header.Get("Location"), p)
		}
		assertSecurityHeaders(t, got.Header)
	}

	withQuery := caddytest.Send(t, baseURL, http.MethodGet, "/rutas?orden=distancia", nil)
	if withQuery.Status != http.StatusPermanentRedirect || withQuery.Header.Get("Location") != "/rutas/?orden=distancia" {
		t.Errorf("query redirect -> %d Location=%q", withQuery.Status, withQuery.Header.Get("Location"))
	}
}

func assertWWWRedirect(t *testing.T, wwwBaseURL string) {
	t.Helper()

	got := caddytest.Send(t, wwwBaseURL, http.MethodGet, "/rutas/?orden=1", nil)
	if got.Status != http.StatusPermanentRedirect || got.Header.Get("Location") != "https://saefora.com/rutas/?orden=1" {
		t.Fatalf("www redirect = %d Location=%q", got.Status, got.Header.Get("Location"))
	}
	assertSecurityHeaders(t, got.Header)
}

func TestProductionSiteFallbackWithoutSiteErrorsDir(t *testing.T) {
	apiAddr := startProductionUpstream(t)
	releaseDir := t.TempDir()
	caddytest.WriteTree(t, releaseDir, productionReleaseFiles(false))

	site, err := caddytest.StartProduction(t, apiAddr, releaseDir, "saefora.com")
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/200.html", "/es/no-existe"} {
		got := caddytest.Send(t, site.BaseURL, http.MethodGet, path, nil)
		if got.Status != http.StatusNotFound || got.Body != "GENERIC-SITE-404" {
			t.Fatalf("%s = %d %q, want 404 GENERIC-SITE-404", path, got.Status, got.Body)
		}
		if cache := got.Header.Get("Cache-Control"); cache != "no-store" {
			t.Errorf("%s Cache-Control = %q, want no-store", path, cache)
		}
		assertSecurityHeaders(t, got.Header)
	}
}

func TestProductionSiteProxyErrorsKeepDiagnosticsPrivate(t *testing.T) {
	releaseDir := t.TempDir()
	files := productionReleaseFiles(true)
	delete(files, "errors/error.html")
	caddytest.WriteTree(t, releaseDir, files)

	var site caddytest.ProductionSite
	t.Run("owner", func(t *testing.T) {
		var err error
		site, err = caddytest.StartProduction(t, caddytest.ReserveClosedAddr(t), releaseDir, "saefora.com")
		if err != nil {
			t.Fatal(err)
		}
		header := http.Header{
			"User-Agent":      {"capture-visitor-agent"},
			"Referer":         {"https://visitor.invalid/capture"},
			"Cookie":          {"visitor=capture-cookie"},
			"Authorization":   {"Bearer capture-credential"},
			"X-Forwarded-For": {"198.51.100.71"},
		}
		for _, path := range []string{
			"/api/v1/location-evaluations?latitude=42.8806137",
			"/api/v1/geographic-name-searches?text=capture-private-search",
			"/api/v1/geographic-name-resolutions?id=capture-private-id",
		} {
			got := caddytest.Send(t, site.BaseURL, http.MethodPost, path, header)
			if got.Status != http.StatusBadGateway {
				t.Fatalf("unreachable api = %d, want 502", got.Status)
			}
			if cache := got.Header.Get("Cache-Control"); cache != "no-store" {
				t.Errorf("502 Cache-Control = %q, want no-store", cache)
			}
			assertSecurityHeaders(t, got.Header)
		}
		// Missing error document triggers an ErrorLevel http.log.error event so
		// we prove Caddy's request-redaction filter runs under Caddyfile too.
		errResp := caddytest.Send(t, site.BaseURL, http.MethodGet, "/rutas/"+routeFailing+"/?latitude=42.8806137", header)
		if errResp.Status != http.StatusBadGateway {
			t.Fatalf("route error without document = %d, want 502", errResp.Status)
		}
	})

	output := site.Output.String()
	if !strings.Contains(output, `"logger":"http.log.error"`) {
		t.Fatalf("capture missed error log event:\n%s", output)
	}
	if strings.Contains(output, `"http.log.access"`) {
		t.Errorf("access logging should stay disabled:\n%s", output)
	}
	for _, forbidden := range []string{
		"capture-visitor-agent", "https://visitor.invalid/capture", "42.8806137",
		"capture-private-search", "capture-private-id", "capture-cookie",
		"capture-credential", "198.51.100.71", `"remote_ip"`, `"request":`,
	} {
		if strings.Contains(output, forbidden) {
			t.Errorf("error log capture carries %q:\n%s", forbidden, output)
		}
	}
}

func TestProductionSiteTLS13NegotiatesPostQuantumCurve(t *testing.T) {
	apiAddr := startProductionUpstream(t)
	releaseDir := t.TempDir()
	caddytest.WriteTree(t, releaseDir, productionReleaseFiles(true))

	site, err := caddytest.StartProductionTLS(t, apiAddr, releaseDir, "saefora.com")
	if err != nil {
		t.Fatal(err)
	}

	for name, addr := range map[string]string{"site": site.Addr, "www": site.WWWAddr} {
		t.Run(name+" negotiates hybrid TLS 1.3", func(t *testing.T) {
			conn, err := tls.Dial("tcp", addr, &tls.Config{RootCAs: site.RootCAs, MinVersion: tls.VersionTLS12})
			if err != nil {
				t.Fatalf("TLS handshake: %v", err)
			}
			defer func() { _ = conn.Close() }()
			state := conn.ConnectionState()
			if state.Version != tls.VersionTLS13 {
				t.Errorf("version = %s, want TLS 1.3", tls.VersionName(state.Version))
			}
			if state.CurveID != tls.X25519MLKEM768 {
				t.Errorf("key exchange = %s, want X25519MLKEM768", state.CurveID)
			}
		})
		t.Run(name+" rejects TLS 1.2", func(t *testing.T) {
			assertHandshakeRejected(t, addr, &tls.Config{RootCAs: site.RootCAs, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12})
		})
		t.Run(name+" rejects curves outside the policy", func(t *testing.T) {
			assertHandshakeRejected(t, addr, &tls.Config{RootCAs: site.RootCAs, MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.CurveP256}})
		})
	}

	client := &http.Client{
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: site.RootCAs, MinVersion: tls.VersionTLS13}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Run("site sends HSTS over TLS", func(t *testing.T) {
		assertHTTPSWithHSTS(t, client, site.Addr, http.StatusOK, "HOME-GL")
	})
	t.Run("www sends HSTS over TLS", func(t *testing.T) {
		assertHTTPSWithHSTS(t, client, site.WWWAddr, http.StatusPermanentRedirect, "")
	})
}

func assertHTTPSWithHSTS(t *testing.T, client *http.Client, addr string, wantStatus int, wantBody string) {
	t.Helper()

	response, err := client.Get("https://" + addr + "/")
	if err != nil {
		t.Fatalf("GET over hybrid TLS: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if response.StatusCode != wantStatus || (wantBody != "" && string(body) != wantBody) {
		t.Errorf("GET / = %d %q, want %d %q", response.StatusCode, body, wantStatus, wantBody)
	}
	if got := response.Header.Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("Strict-Transport-Security = %q, want %q", got, "max-age=31536000")
	}
	assertSecurityHeaders(t, response.Header)
}

func assertHandshakeRejected(t *testing.T, addr string, config *tls.Config) {
	t.Helper()

	conn, err := tls.Dial("tcp", addr, config)
	if err == nil {
		state := conn.ConnectionState()
		_ = conn.Close()
		t.Fatalf("handshake succeeded with %s/%s, want rejection", tls.VersionName(state.Version), state.CurveID)
	}
}
