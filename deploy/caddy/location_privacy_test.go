package caddy_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/deploy/caddy/caddytest"
)

const locationPage = "LOCATION-PAGE-GL"

// apiRecorder stands in for the application behind the local site and keeps
// the path and body of every request Caddy forwarded.
type apiRecorder struct {
	mu       sync.Mutex
	requests []string
}

func (a *apiRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	a.mu.Lock()
	a.requests = append(a.requests, r.Method+" "+r.URL.RequestURI()+" "+string(body))
	a.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
}

func (a *apiRecorder) recorded() []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]string(nil), a.requests...)
}

func startLocationSite(t *testing.T) (caddytest.Site, *apiRecorder) {
	t.Helper()

	api := &apiRecorder{}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	root := t.TempDir()
	caddytest.WriteTree(t, root, map[string]string{"localizacions/index.html": locationPage})
	site, err := caddytest.StartLocationPrivacy(t, strings.TrimPrefix(server.URL, "http://"), root)
	if err != nil {
		t.Fatal(err)
	}

	return site, api
}

// The site serves public files itself and forwards only /api/* to the
// application, with the answer's headers intact; its output is live.
func TestLocationPrivacySiteServesPagesAndProxiesAPI(t *testing.T) {
	site, api := startLocationSite(t)

	page := caddytest.Send(t, site.BaseURL, http.MethodGet, "/localizacions/", nil)
	if page.Status != http.StatusOK || page.Body != locationPage {
		t.Fatalf("location page = %d %q, want the public file", page.Status, page.Body)
	}
	answer := caddytest.Send(t, site.BaseURL, http.MethodPost, "/api/v1/location-evaluations", nil)
	if answer.Status != http.StatusAccepted || answer.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("API answer = %d %v, want the application's no-store answer", answer.Status, answer.Header)
	}
	if got := api.recorded(); len(got) != 1 || !strings.HasPrefix(got[0], "POST /api/v1/location-evaluations ") {
		t.Fatalf("application received %q, want only the API request", got)
	}
	if !strings.Contains(site.Output.String(), `"serving initial configuration"`) {
		t.Fatalf("captured output lacks the startup event:\n%s", site.Output)
	}
}

// Cleanup at the end of the owning test stops Caddy and frees its listener;
// the captured output stays readable and records the shutdown.
func TestLocationPrivacySiteReleasesProcessAndListener(t *testing.T) {
	var site caddytest.Site
	t.Run("owner", func(t *testing.T) {
		site, _ = startLocationSite(t)
	})

	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(site.BaseURL, "http://"), time.Second)
	if err == nil {
		_ = conn.Close()
		t.Fatal("the site still accepts connections after its owner ended")
	}
	if !strings.Contains(site.Output.String(), `"shutdown complete"`) {
		t.Fatalf("captured output lacks the shutdown event:\n%s", site.Output)
	}
}

// A configuration Caddy refuses is reported promptly with its output, and
// cleanup of the exited process completes instead of waiting for it again.
func TestLocationPrivacySiteReportsFailedStartup(t *testing.T) {
	started := time.Now()
	var err error
	t.Run("owner", func(t *testing.T) {
		_, err = caddytest.StartLocationPrivacy(t, "127.0.0.1:not-a-port", t.TempDir())
	})

	if err == nil || !strings.Contains(err.Error(), "caddy exited before serving") {
		t.Fatalf("StartLocationPrivacy error = %v, want the reported exit", err)
	}
	if elapsed := time.Since(started); elapsed > 8*time.Second {
		t.Fatalf("failed startup and cleanup took %s", elapsed)
	}
}

// Proxy failures remain observable without retaining the request's coordinates,
// query text, client address or visitor headers in the raw process capture.
func TestLocationPrivacySiteProxyErrorsKeepDiagnosticsPrivate(t *testing.T) {
	root := t.TempDir()
	var site caddytest.Site
	t.Run("owner", func(t *testing.T) {
		var err error
		site, err = caddytest.StartLocationPrivacy(t, caddytest.ReserveClosedAddr(t), root)
		if err != nil {
			t.Fatal(err)
		}
		header := http.Header{"User-Agent": {"capture-visitor-agent"}, "Referer": {"https://visitor.invalid/capture"},
			"Cookie": {"visitor=capture-cookie"}, "Authorization": {"Bearer capture-credential"},
			"X-Forwarded-For": {"198.51.100.71"}}
		for _, path := range []string{
			"/api/v1/location-evaluations?latitude=42.8806137",
			"/api/v1/geographic-name-searches?text=capture-private-search",
			"/api/v1/geographic-name-resolutions?id=capture-private-id",
		} {
			if answer := caddytest.Send(t, site.BaseURL, http.MethodPost, path, header); answer.Status != http.StatusBadGateway {
				t.Fatalf("unreachable application = %d, want 502", answer.Status)
			}
		}
	})

	output := site.Output.String() // Owner cleanup drains the complete capture.
	if strings.Count(output, `"logger":"http.log.error"`) != 3 || !strings.Contains(output, `"status":502`) {
		t.Fatalf("capture missed proxy error events:\n%s", output)
	}
	for _, forbidden := range []string{"capture-visitor-agent", "https://visitor.invalid/capture", "42.8806137",
		"capture-private-search", "capture-private-id", "capture-cookie", "capture-credential", "198.51.100.71", `"remote_ip"`} {
		if strings.Contains(output, forbidden) {
			t.Errorf("proxy error capture carries %q", forbidden)
		}
	}
}
