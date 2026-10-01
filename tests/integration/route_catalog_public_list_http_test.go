//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

type routeListBody struct {
	Items []struct {
		ID   uuid.UUID         `json:"id"`
		Name map[string]string `json:"name"`
		BBox []float64         `json:"bbox"`
	} `json:"items"`
	NextCursor string `json:"nextCursor"`
}

// listQuery returns the query string for page size limit over band's area.
func listQuery(limit, band int) string {
	a := bandArea(band)
	return fmt.Sprintf("limit=%d&bbox=%g,%g,%g,%g", limit, a.West, a.South, a.East, a.North)
}

// listRoutesOverHTTP follows every continuation of query and returns the
// served pages, checking each for no-store and for every private value.
func listRoutesOverHTTP(t *testing.T, api http.Handler, query string) []routeListBody {
	t.Helper()
	var pages []routeListBody
	cursor := ""
	for {
		response := httptest.NewRecorder()
		api.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/routes?"+query+cursor, nil))
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("list = %d %v: %s", response.Code, response.Header(), response.Body)
		}
		assertNoPrivateListData(t, response.Body.String())
		var page routeListBody
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode list: %v", err)
		}
		pages = append(pages, page)
		if page.NextCursor == "" {
			return pages
		}
		cursor = "&cursor=" + url.QueryEscape(page.NextCursor)
	}
}

// assertNoPrivateListData extends the detail's privacy check with every
// detail-only field a summary must also omit.
func assertNoPrivateListData(t *testing.T, body string) {
	t.Helper()
	assertNoPrivateData(t, body, uuid.Nil)
	for _, excluded := range []string{"public-list", "coordinates", "evaluationPoints", "rights", "accessReviewedOn", "attribution"} {
		if strings.Contains(body, excluded) {
			t.Errorf("list body exposes %q: %s", excluded, body)
		}
	}
}

func servedIDs(pages []routeListBody) []uuid.UUID {
	var ids []uuid.UUID
	for _, page := range pages {
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
	}
	return ids
}

func TestRouteCatalogPublicList_ServesPagesReplacementWithdrawalAndExpiryOverHTTP(t *testing.T) {
	const band = 5
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	now := expires.Add(-time.Microsecond)
	api := publicAPI(t, f, &now)

	private := f.publishPrivateListTrack(t, segment(-7.320, 42.700, -7.315, 42.705), band)
	renamed := f.publishListTrack(t, segment(-7.310, 42.700, -7.305, 42.705), band)
	withdrawn := f.publishListTrack(t, segment(-7.300, 42.700, -7.295, 42.705), band)
	expiring := f.importExpiringListTrack(t, segment(-7.290, 42.700, -7.285, 42.705), band, expires)
	f.publishFirst(t, expiring)

	pages := listRoutesOverHTTP(t, api, listQuery(3, band))
	if len(pages) != 2 || len(pages[0].Items) != 3 || len(pages[1].Items) != 1 {
		t.Fatalf("pages = %+v, want 3 then 1 items", pages)
	}
	if got, want := servedIDs(pages), sortedIDs(private, renamed, withdrawn, expiring); !slices.Equal(got, want) {
		t.Fatalf("served %v, want %v", got, want)
	}
	assertSpanishOnlyFor(t, pages, private)

	f.renameAndReplace(t, renamed, "Ruta renomeada")
	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(withdrawn, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	now = expires
	pages = listRoutesOverHTTP(t, api, listQuery(3, band))
	if got, want := servedIDs(pages), sortedIDs(private, renamed); !slices.Equal(got, want) {
		t.Fatalf("after replacement, withdrawal and expiry: served %v, want %v", got, want)
	}
	assertRenamed(t, pages, renamed)
}

// publishPrivateListTrack publishes s in band with reviewed Spanish and
// sentinel private values.
func (f stagingFixture) publishPrivateListTrack(t *testing.T, s listSegment, band int) uuid.UUID {
	t.Helper()
	routeID := f.importReady(t, s.gpx(band)).RouteID
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, routeID) })
	f.seedReviewedSpanishAndSentinels(t, routeID)
	f.approve(t, routeID, 1)
	f.publishFirst(t, routeID)
	return routeID
}

func assertSpanishOnlyFor(t *testing.T, pages []routeListBody, routeID uuid.UUID) {
	t.Helper()
	for _, page := range pages {
		for _, item := range page.Items {
			if hasSpanish := item.Name["es"] == "Ruta del Tambre"; hasSpanish != (item.ID == routeID) || item.Name["gl"] == "" || len(item.BBox) != 4 {
				t.Fatalf("summary %+v; want reviewed Spanish only for %s", item, routeID)
			}
		}
	}
}

func assertRenamed(t *testing.T, pages []routeListBody, routeID uuid.UUID) {
	t.Helper()
	for _, item := range pages[0].Items {
		if item.ID == routeID && item.Name["gl"] == "Ruta renomeada" {
			return
		}
	}
	t.Fatalf("pages %+v do not serve the replacement name of %s", pages, routeID)
}

func TestRouteCatalogPublicList_CancelsPoolWaitAndReturnsSafeError(t *testing.T) {
	// The parent bounds the test if the handler loses its own timeout. It must
	// remain live after the response: only the handler's budget may end the wait.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool := occupiedPublicDetailPool(t, ctx)
	store := postgres.NewStore(pool)
	server, err := httpserver.New("", app.NewHandler(alwaysReady{}, publicroute.NewUseCase(store, time.Now), publicroute.NewListUseCase(store, time.Now)), silentLogger())
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/routes?limit=5", nil).WithContext(ctx))
	if ctx.Err() != nil {
		t.Fatalf("handler did not bound pool acquisition: %v", ctx.Err())
	}
	if response.Code != http.StatusInternalServerError || response.Body.String() != "{\"status\":\"error\"}\n" {
		t.Fatalf("response = %d %q, want generic 500", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("unsafe error headers: %v", response.Header())
	}
	if got := pool.Stat().AcquiredConns(); got != 1 {
		t.Fatalf("acquired connections = %d, want only the held connection", got)
	}
}
