//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	"github.com/DeJordev/saefora/internal/routesourcing/osm"
)

var seedIdentity = syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: "relation/5434597"}

// osmSources serves the pinned PR-G 170 relation and MDT25 window. relation
// and wcsStatus switch what the next request receives.
type osmSources struct {
	relation  atomic.Pointer[[]byte]
	wcsStatus atomic.Int32
	capture   routesourcing.OSMCapture
}

func newOSMSources(t *testing.T, f stagingFixture) *osmSources {
	t.Helper()
	relation := readSample(t, "../../internal/routesourcing/osm/testdata/relation-5434597-full.xml")
	window := readSample(t, "../../internal/routesourcing/derive/testdata/ign-mdt25-prg170.asc")
	s := &osmSources{}
	s.relation.Store(&relation)
	s.wcsStatus.Store(http.StatusOK)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/0.6/relation/5434597/full") {
			_, _ = w.Write(*s.relation.Load())
			return
		}
		w.Header().Set("Content-Type", "multipart/mixed; boundary=wcs")
		w.WriteHeader(int(s.wcsStatus.Load()))
		_, _ = w.Write(window)
	}))
	t.Cleanup(server.Close)
	relations, err := osm.NewClient(server.URL+"/api/0.6", nil)
	if err != nil {
		t.Fatal(err)
	}
	elevation, err := mdt25.NewClient(server.URL+"/wcs-inspire/mdt", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.capture = routesourcing.OSMCapture{Relations: relations, Elevation: elevation, Inventory: f.store, Now: time.Now}
	return s
}

func readSample(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func (s *osmSources) sync(t *testing.T, f stagingFixture) routesourcing.RecordResult {
	t.Helper()
	capture := s.capture.Capture(context.Background(), routesourcing.OSMRelations)
	report := runRouteCapture(t, f.routeSynchronizer(nil), capture)
	if report.Complete || len(report.Records) != 1 {
		t.Fatalf("report = %+v, want one result of an incomplete fixed list", report)
	}
	return report.Records[0]
}

// TestRouteSourcingOSM_PublishesTheSeedAndWithdrawsItOnLostReference walks
// PR-G 170 through the real catalog: a WCS failure keeps nothing, the first
// success publishes it with three forecast targets, a repeat is unchanged
// and losing the admitted reference withdraws it and retires its targets.
func TestRouteSourcingOSM_PublishesTheSeedAndWithdrawsItOnLostReference(t *testing.T) {
	f := newStagingFixture(t)
	holdSourceLock(t, f, "sync:osm")
	if known, err := f.store.FindRoute(context.Background(), seedIdentity); err != nil {
		t.Fatalf("check for a pre-existing seed: %v", err)
	} else if known != nil {
		t.Fatalf("seed %s already exists; use a test database without this route", seedIdentity)
	}
	f.cleanCapturedRoute(t, seedIdentity)
	sources := newOSMSources(t, f)

	sources.wcsStatus.Store(http.StatusServiceUnavailable)
	assertCaptureOutcome(t, sources.sync(t, f), seedIdentity, routesourcing.Failed, mdt25.ErrUnavailable)
	if known, err := f.store.FindRoute(context.Background(), seedIdentity); err != nil || known != nil {
		t.Fatalf("a failed capture stored %+v, %v", known, err)
	}

	sources.wcsStatus.Store(http.StatusOK)
	added := sources.sync(t, f)
	assertCaptureOutcome(t, added, seedIdentity, routesourcing.Added, nil)
	assertCaptureRevision(t, added, added.RouteID, 1)
	assertCaptureVisible(t, f, added.RouteID, 1)
	if active := activeRouteReferences(t, f, added.RouteID); active != 3 {
		t.Fatalf("published route has %d active targets, want 3", active)
	}
	unchanged := sources.sync(t, f)
	assertCaptureOutcome(t, unchanged, seedIdentity, routesourcing.Unchanged, nil)
	assertCaptureRevision(t, unchanged, added.RouteID, 1)

	lost := bytes.Replace(*sources.relation.Load(), []byte(`k="ref" v="PR-G 170"`), []byte(`k="ref" v="Ruta local"`), 1)
	sources.relation.Store(&lost)
	withdrawn := sources.sync(t, f)
	assertCaptureOutcome(t, withdrawn, seedIdentity, routesourcing.Withdrawn, nil)
	assertCaptureRevision(t, withdrawn, added.RouteID, 1)
	assertCaptureHidden(t, f, added.RouteID)
	if active := activeRouteReferences(t, f, added.RouteID); active != 0 {
		t.Fatalf("withdrawn route keeps %d active forecast targets", active)
	}
}

func activeRouteReferences(t *testing.T, f stagingFixture, routeID uuid.UUID) int {
	t.Helper()
	var active int
	err := f.pool.QueryRow(context.Background(), `
		SELECT count(*) FROM forecast_target_references
		WHERE source_capability = 'route-catalog' AND source_reference LIKE $1 AND valid_until IS NULL`,
		"route/"+routeID.String()+"/%").Scan(&active)
	if err != nil {
		t.Fatal(err)
	}
	return active
}

// TestRouteSourcingOSM_SyncRoutesRunsOncePerSource holds the OSM run lock
// from another session and expects the command to stop before contacting
// any source. The command gets its own proxy environment so a broken lock
// can reach only the local proxy, which rejects every request.
func TestRouteSourcingOSM_SyncRoutesRunsOncePerSource(t *testing.T) {
	admin := buildAdminBinary(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("command contacted a provider while the source lock was held: %s", r.Method)
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(proxy.Close)
	env := replaceEnvironment(os.Environ(), map[string]string{
		"HTTPS_PROXY": proxy.URL,
		"HTTP_PROXY":  proxy.URL,
		"NO_PROXY":    "",
		"no_proxy":    "",
	})
	holdSourceLock(t, newStagingFixture(t), "sync:osm")

	stdout, stderr, status := runAdminCommand(t, admin, env, "route", "sync-routes", "--source", "osm")
	if status != 1 || stdout != "" ||
		stderr != "error: another sync-routes run for source osm is in progress; retry when it finishes\n" {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// holdSourceLock holds a scope's run lock, as sync-routes takes it, until
// cleanup finishes, so a real synchronization cannot touch the scope's routes
// between the test's checks and its cleanup.
func holdSourceLock(t *testing.T, f stagingFixture, key string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), guardTimeout)
	defer cancel()
	holder, err := f.pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire %s lock session: %v", key, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), guardTimeout)
		defer cancel()
		if err := holder.Hijack().Close(ctx); err != nil {
			t.Errorf("close %s lock session: %v", key, err)
		}
	})
	var locked bool
	if err := holder.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext('routesourcing'), hashtext($1))`, key).Scan(&locked); err != nil {
		t.Fatalf("acquire %s lock: %v", key, err)
	}
	if !locked {
		t.Fatalf("another %s synchronization is running; use a dedicated test database", key)
	}
}
