//go:build integration

package integration_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// TestRouteSourcingXunta_SyncRoutesLocksEachScope holds one scope's lock and
// runs the command against a proxy that refuses every connection: the held
// scope is reported busy without being contacted and the other scopes are
// still attempted, so the run exits 1.
func TestRouteSourcingXunta_SyncRoutesLocksEachScope(t *testing.T) {
	admin := buildAdminBinary(t)
	// A proxied HTTPS request shows only its host, so the busy dataset is
	// proven untouched by its missing report rather than by the proxy.
	for _, tc := range []struct {
		held, busy, attempted, failure, reached, untouched string
	}{
		{"sync:xunta:0049", "source xunta dataset 0049", "source: xunta\ndataset: 0004\n", "dataset: 0076\n", "api.openstreetmap.org", ""},
		{"sync:osm", "source osm", "source: xunta\ndataset: 0004\n", "scope_error: error", "abertos.xunta.gal", "openstreetmap.org"},
	} {
		t.Run(tc.held, func(t *testing.T) {
			var mu sync.Mutex
			var hosts []string
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				hosts = append(hosts, r.Host)
				mu.Unlock()
				w.WriteHeader(http.StatusForbidden)
			}))
			t.Cleanup(proxy.Close)
			env := replaceEnvironment(os.Environ(), map[string]string{
				"HTTPS_PROXY": proxy.URL, "HTTP_PROXY": proxy.URL, "NO_PROXY": "", "no_proxy": "",
			})
			holdSourceLock(t, newStagingFixture(t), tc.held)

			stdout, stderr, status := runAdminCommand(t, admin, env, "route", "sync-routes")

			mu.Lock()
			defer mu.Unlock()
			if status != 1 || !strings.HasPrefix(stdout, tc.attempted) || !strings.Contains(stdout, tc.failure) ||
				strings.Contains(stdout, "dataset: 0049\n") == (tc.held == "sync:xunta:0049") ||
				!strings.HasPrefix(stderr, "error: another sync-routes run for "+tc.busy+" is in progress; retry when it finishes\n") {
				t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
			}
			if !slices.ContainsFunc(hosts, func(h string) bool { return strings.Contains(h, tc.reached) }) ||
				tc.untouched != "" && slices.ContainsFunc(hosts, func(h string) bool { return strings.Contains(h, tc.untouched) }) {
				t.Fatalf("proxy saw %v; want %s reached and %s untouched", hosts, tc.reached, tc.untouched)
			}
		})
	}
}
