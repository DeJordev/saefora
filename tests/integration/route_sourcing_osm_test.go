//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	"github.com/DeJordev/saefora/internal/routesourcing/osm"
	sourcingpostgres "github.com/DeJordev/saefora/internal/routesourcing/postgres"
)

var seedIdentity = syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: "relation/5434597"}

// osmSources serves an Overpass inventory, the pinned PR-G 170 relation and
// its MDT25 window. inventory, relation, current and wcsStatus switch what
// the next request receives; confirmations counts relation/{id} requests.
type osmSources struct {
	inventory     atomic.Pointer[[]byte]
	relation      atomic.Pointer[[]byte]
	current       atomic.Int32
	confirmations atomic.Int32
	wcsStatus     atomic.Int32
	capture       routesourcing.OSMCapture
}

func newOSMSources(t *testing.T, f stagingFixture) *osmSources {
	t.Helper()
	relation := readSample(t, "../../internal/routesourcing/osm/testdata/relation-5434597-full.xml")
	window := readSample(t, "../../internal/routesourcing/derive/testdata/ign-mdt25-prg170.asc")
	s := &osmSources{}
	s.relation.Store(&relation)
	s.setInventory(time.Now(), true)
	s.current.Store(http.StatusServiceUnavailable)
	s.wcsStatus.Store(http.StatusOK)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/interpreter":
			_, _ = w.Write(*s.inventory.Load())
		case "/api/0.6/relation/5434597/full":
			_, _ = w.Write(*s.relation.Load())
		case "/api/0.6/relation/5434597":
			s.confirmations.Add(1)
			w.WriteHeader(int(s.current.Load()))
			if s.current.Load() == http.StatusOK {
				_, _ = w.Write(*s.relation.Load()) // Still admitted: Eligible reads the relation itself.
			}
		default:
			w.Header().Set("Content-Type", "multipart/mixed; boundary=wcs")
			w.WriteHeader(int(s.wcsStatus.Load()))
			_, _ = w.Write(window)
		}
	}))
	t.Cleanup(server.Close)
	relations, err := osm.NewClient(server.URL+"/api/0.6", nil)
	if err != nil {
		t.Fatal(err)
	}
	overpass, err := osm.NewOverpassClient(server.URL+"/api/interpreter", nil)
	if err != nil {
		t.Fatal(err)
	}
	elevation, err := mdt25.NewClient(server.URL+"/wcs-inspire/mdt", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.capture = routesourcing.OSMCapture{Overpass: overpass, Relations: relations, Elevation: elevation, Inventory: f.store,
		Identities: seedOnly{f.store}, Archive: sourcingpostgres.NewInventoryArchive(f.pool), Now: time.Now}
	return s
}

// setInventory serves an inventory read at base that admits the seed or none.
func (s *osmSources) setInventory(base time.Time, withSeed bool) {
	elements, count := `{"type":"area","id":3600349036}`, 0
	if withSeed {
		elements += `,{"type":"relation","id":5434597,"tags":{"type":"route","route":"hiking","ref":"PR-G 170"}}`
		count = 1
	}
	body := []byte(fmt.Sprintf(`{"osm3s":{"timestamp_osm_base":%q},"elements":[%s,`+
		`{"type":"count","id":0,"tags":{"nodes":"0","ways":"0","areas":"0","relations":"%d","total":"%d"}}]}`,
		base.UTC().Format(time.RFC3339), elements, count, count))
	s.inventory.Store(&body)
}

// seedOnly lists only the seed among the synced OSM routes, so absences of
// routes left by other tests in the shared database are never confirmed.
type seedOnly struct{ store *postgres.Store }

func (s seedOnly) ListIdentities(ctx context.Context, provider syncedroute.Provider) ([]syncedroute.Identity, error) {
	ids, err := s.store.ListIdentities(ctx, provider)
	if slices.Contains(ids, seedIdentity) {
		return []syncedroute.Identity{seedIdentity}, err
	}
	return nil, err
}

// archiveBaseline appends an archived inventory that admits admitted
// relations, so the next capture's drop bound does not depend on rows left
// by earlier runs, and removes every row the test added at cleanup.
func archiveBaseline(t *testing.T, f stagingFixture, admitted int) {
	t.Helper()
	ctx := context.Background()
	var before int64
	if err := f.pool.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM route_osm_inventories`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.pool.Exec(context.Background(), `DELETE FROM route_osm_inventories WHERE id > $1`, before); err != nil {
			t.Errorf("delete archived inventories: %v", err)
		}
	})
	now := time.Now()
	err := sourcingpostgres.NewInventoryArchive(f.pool).RecordComplete(ctx,
		routesourcing.InventorySnapshot{SourceTimestamp: now, Admitted: admitted, CapturedAt: now})
	if err != nil {
		t.Fatal(err)
	}
}

func readSample(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// sync captures and applies the OSM scope and returns its only result.
func (s *osmSources) sync(t *testing.T, f stagingFixture) routesourcing.RecordResult {
	t.Helper()
	report := runRouteCapture(t, f.routeSynchronizer(nil), s.capture.Capture(context.Background(), routesourcing.ConfirmAbsences))
	if !report.Complete || len(report.Records) != 1 {
		t.Fatalf("report = %+v, want one result of a complete inventory", report)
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
	archiveBaseline(t, f, 1)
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

// TestRouteSourcingOSM_WithdrawsOnlyAConfirmedAbsence publishes PR-G 170
// and then drops it from the inventory: a stale inventory confirms nothing,
// an API that still admits the relation keeps it public, and only a deleted
// relation in a complete inventory withdraws it and retires its targets.
func TestRouteSourcingOSM_WithdrawsOnlyAConfirmedAbsence(t *testing.T) {
	f := newStagingFixture(t)
	holdSourceLock(t, f, "sync:osm")
	f.cleanCapturedRoute(t, seedIdentity)
	archiveBaseline(t, f, 1)
	sources := newOSMSources(t, f)
	added := sources.sync(t, f)
	assertCaptureOutcome(t, added, seedIdentity, routesourcing.Added, nil)

	sources.setInventory(time.Now().Add(-72*time.Hour), false)
	stale := runRouteCapture(t, f.routeSynchronizer(nil), sources.capture.Capture(context.Background(), routesourcing.ConfirmAbsences))
	if stale.Complete || !errors.Is(stale.Incomplete, osm.ErrIncompleteInventory) || len(stale.Records) != 0 || sources.confirmations.Load() != 0 {
		t.Fatalf("stale report = %+v after %d confirmations", stale, sources.confirmations.Load())
	}
	assertCaptureVisible(t, f, added.RouteID, 1)

	archiveBaseline(t, f, 0)
	sources.setInventory(time.Now(), false)
	sources.current.Store(http.StatusServiceUnavailable)
	unconfirmed := sources.sync(t, f)
	assertCaptureOutcome(t, unconfirmed, seedIdentity, routesourcing.Failed, osm.ErrUnavailable)
	sources.current.Store(http.StatusOK)
	discrepancy := sources.sync(t, f)
	assertCaptureOutcome(t, discrepancy, seedIdentity, routesourcing.Omitted, nil)
	if !errors.Is(discrepancy.Omission, routesourcing.ErrInventoryDiscrepancy) {
		t.Fatalf("omission = %v, want the inventory discrepancy", discrepancy.Omission)
	}
	assertCaptureVisible(t, f, added.RouteID, 1)

	sources.current.Store(http.StatusGone)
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
