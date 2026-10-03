//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/deploy/caddy/caddytest"
	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/database"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience/availability"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

// Sentinels of artifacts the guard must never serve once Go judges their
// publication gone, and of route pages left in the public site root.
var staleSentinels = []string{"OLD-REPLACED", "WITHDRAWN-ARTIFACT", "LEAKED-SITE-ROOT"}

// guardedRoutes are the published routes of the Caddy proof and the tokens
// of the artifacts generated for them before their publication changed.
type guardedRoutes struct {
	current, replaced, withdrawn, expiring, fresh uuid.UUID
	currentToken, replacedOld, withdrawnOld       string
	expiringToken                                 string
	expires                                       time.Time
}

func publishGuardedRoutes(t *testing.T, f stagingFixture, key [publicationtoken.KeySize]byte) guardedRoutes {
	t.Helper()
	token := func(routeID uuid.UUID) string {
		return expectedToken(t, key, routeID, publicRevisionID(t, f.pool, routeID))
	}
	r := guardedRoutes{expires: time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)}
	r.current, _ = f.publishEvaluationInputTrack(t, availabilitySlotCaddyCurrent, nil)
	r.replaced, _ = f.publishEvaluationInputTrack(t, availabilitySlotCaddyReplaced, nil)
	r.withdrawn, _ = f.publishEvaluationInputTrack(t, availabilitySlotCaddyWithdrawn, nil)
	r.expiring, _ = f.publishEvaluationInputTrack(t, availabilitySlotCaddyExpiring, func(routeID uuid.UUID) {
		f.editDraft(t, routeID, 1, drafts.EditInput{PermissionExpiresAt: drafts.Set(r.expires)})
	})
	r.fresh, _ = f.publishEvaluationInputTrack(t, availabilitySlotCaddyNew, nil)
	r.currentToken, r.replacedOld, r.withdrawnOld, r.expiringToken = token(r.current), token(r.replaced), token(r.withdrawn), token(r.expiring)

	f.replaceWithPointCorrection(t, r.replaced, nil)
	if _, err := f.publisher(time.Now()).Withdraw(context.Background(), withdrawal(r.withdrawn, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	return r
}

// guardFiles returns the public site root and the artifact tree generated
// before the publication changes: nothing exists for the replacement or for
// the newly published route.
func (r guardedRoutes) guardFiles() (site, artifacts map[string]string) {
	site = map[string]string{
		"index.html": "HOME",
		"404.html":   "GENERIC-NOT-FOUND",
		"rutas/" + r.current.String() + "/index.html": "LEAKED-SITE-ROOT current",
	}
	artifacts = map[string]string{"shell/index.html": "LOADING-GL", "shell/es/index.html": "LOADING-ES"}
	add := func(id uuid.UUID, token, sentinel string) {
		for _, locale := range []string{"", "es/"} {
			base := "routes/" + locale + id.String() + "/" + token + "/"
			artifacts[base+"index.html"] = sentinel + " document " + locale
			artifacts[base+"_payload.json"] = sentinel + " payload " + locale
		}
	}
	add(r.current, r.currentToken, "CURRENT")
	add(r.replaced, r.replacedOld, "OLD-REPLACED")
	add(r.withdrawn, r.withdrawnOld, "WITHDRAWN-ARTIFACT")
	add(r.expiring, r.expiringToken, "EXPIRING")
	return site, artifacts
}

// serveAvailability serves the production transport with the real check over
// store on an owned loopback listener, judging eligibility at the instant
// clock holds. It stops serving before the test's earlier cleanups close the
// pool behind store.
func serveAvailability(t *testing.T, store *postgres.Store, key [publicationtoken.KeySize]byte, clock *atomic.Pointer[time.Time]) string {
	t.Helper()
	routes := app.NewHandler(alwaysReady{}, publicroute.NewUseCase(store, time.Now), publicroute.NewListUseCase(store, time.Now))
	return serveWithAvailability(t, routes, store, key, clock)
}

// serveWithAvailability serves operations and the real availability check
// over store with the production transport on an owned loopback listener.
func serveWithAvailability(t *testing.T, operations api.StrictServerInterface, store *postgres.Store, key [publicationtoken.KeySize]byte,
	clock *atomic.Pointer[time.Time]) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	check := availability.NewHandler(store, publicationtoken.NewSigner(key), func() time.Time { return *clock.Load() }, silentLogger())
	server, err := httpserver.NewWithRouteAvailability(listener.Addr().String(), operations, check, silentLogger())
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Errorf("shut down availability server: %v", err)
		}
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("availability server stopped: %v", err)
		}
	})
	return listener.Addr().String()
}

func startGuard(t *testing.T, checkAddr string, site, artifacts map[string]string) string {
	t.Helper()
	siteRoot, artifactRoot := t.TempDir(), t.TempDir()
	caddytest.WriteTree(t, siteRoot, site)
	caddytest.WriteTree(t, artifactRoot, artifacts)
	return caddytest.Start(t, checkAddr, siteRoot, artifactRoot)
}

type servedCase struct {
	method string
	path   string
	header http.Header
	status int
	body   string
}

func assertServed(t *testing.T, baseURL string, cases map[string]servedCase, forbidden ...string) {
	t.Helper()
	for name, test := range cases {
		method := test.method
		if method == "" {
			method = http.MethodGet
		}
		got := caddytest.Send(t, baseURL, method, test.path, test.header)
		if got.Status != test.status || !strings.Contains(got.Body, test.body) {
			t.Errorf("%s: %d %q, want %d containing %q", name, got.Status, got.Body, test.status, test.body)
		}
		for _, sentinel := range append(forbidden, staleSentinels...) {
			if strings.Contains(got.Body, sentinel) {
				t.Errorf("%s: body leaks %q: %q", name, sentinel, got.Body)
			}
		}
	}
}

func TestRouteExperienceAvailability_GuardsArtifactsThroughRealCaddy(t *testing.T) {
	f := newStagingFixture(t)
	key := signingKey(t)
	routes := publishGuardedRoutes(t, f, key)
	var clock atomic.Pointer[time.Time]
	beforeExpiry := routes.expires.Add(-time.Microsecond)
	clock.Store(&beforeExpiry)
	site, artifacts := routes.guardFiles()
	baseURL := startGuard(t, serveAvailability(t, f.store, key, &clock), site, artifacts)
	current, currentES := "/rutas/"+routes.current.String(), "/es/rutas/"+routes.current.String()
	withdrawn, replaced, fresh := "/rutas/"+routes.withdrawn.String(), "/rutas/"+routes.replaced.String(), "/rutas/"+routes.fresh.String()
	spoofed := http.Header{availability.TokenHeader: {routes.withdrawnOld}, "X-Forwarded-For": {"127.0.0.1"}, "X-Forwarded-Uri": {withdrawn + "/"}}

	assertServed(t, baseURL, map[string]servedCase{
		"current document":         {path: current + "/", status: 200, body: "CURRENT document "},
		"current index alias":      {path: current + "/index.html", status: 200, body: "CURRENT document "},
		"current document es":      {path: currentES + "/", status: 200, body: "CURRENT document es/"},
		"current payload":          {path: current + "/_payload.json", status: 200, body: "CURRENT payload "},
		"current payload es":       {path: currentES + "/_payload.json", status: 200, body: "CURRENT payload es/"},
		"current head":             {method: http.MethodHead, path: current + "/", status: 200},
		"bare path redirects":      {path: current, status: 308},
		"expiring before expiry":   {path: "/rutas/" + routes.expiring.String() + "/", status: 200, body: "EXPIRING document "},
		"replaced shows shell":     {path: replaced + "/", status: 200, body: "LOADING-GL"},
		"replaced shows shell es":  {path: "/es" + replaced + "/", status: 200, body: "LOADING-ES"},
		"replaced old payload":     {path: replaced + "/_payload.json", status: 404, body: "GENERIC-NOT-FOUND"},
		"new route shows shell":    {path: fresh + "/", status: 200, body: "LOADING-GL"},
		"new route payload":        {path: "/es" + fresh + "/_payload.json", status: 404, body: "GENERIC-NOT-FOUND"},
		"withdrawn document":       {path: withdrawn + "/", status: 404, body: "GENERIC-NOT-FOUND"},
		"withdrawn document es":    {path: "/es" + withdrawn + "/index.html", status: 404, body: "GENERIC-NOT-FOUND"},
		"withdrawn payload":        {path: withdrawn + "/_payload.json", status: 404, body: "GENERIC-NOT-FOUND"},
		"withdrawn head":           {method: http.MethodHead, path: withdrawn + "/", status: 404},
		"withdrawn spoofed":        {path: withdrawn + "/", header: spoofed, status: 404, body: "GENERIC-NOT-FOUND"},
		"current spoofed":          {path: current + "/", header: spoofed, status: 200, body: "CURRENT document "},
		"encoded slash":            {path: withdrawn + "%2Findex.html", status: 404, body: "GENERIC-NOT-FOUND"},
		"encoded prefix":           {path: "/%72utas/" + routes.withdrawn.String() + "/", status: 404, body: "GENERIC-NOT-FOUND"},
		"parent segment":           {path: "/es/../rutas/" + routes.withdrawn.String() + "/", status: 404, body: "GENERIC-NOT-FOUND"},
		"uppercase id":             {path: "/rutas/" + strings.ToUpper(routes.withdrawn.String()) + "/", status: 404, body: "GENERIC-NOT-FOUND"},
		"stale token path":         {path: withdrawn + "/" + routes.withdrawnOld + "/index.html", status: 404, body: "GENERIC-NOT-FOUND"},
		"artifact tree path":       {path: "/routes/" + routes.withdrawn.String() + "/" + routes.withdrawnOld + "/index.html", status: 404, body: "GENERIC-NOT-FOUND"},
		"internal check is denied": {path: availability.Path + "?route=" + routes.current.String(), status: 404, body: "GENERIC-NOT-FOUND"},
	})

	atExpiry := routes.expires
	clock.Store(&atExpiry)
	assertServed(t, baseURL, map[string]servedCase{
		"expiring at expiry":    {path: "/rutas/" + routes.expiring.String() + "/", status: 404, body: "GENERIC-NOT-FOUND"},
		"expiring payload es":   {path: "/es/rutas/" + routes.expiring.String() + "/_payload.json", status: 404, body: "GENERIC-NOT-FOUND"},
		"current still served":  {path: current + "/", status: 200, body: "CURRENT document "},
		"withdrawn still gone":  {path: withdrawn + "/", status: 404, body: "GENERIC-NOT-FOUND"},
		"replaced shell intact": {path: replaced + "/", status: 200, body: "LOADING-GL"},
	}, "EXPIRING")
}

// TestRouteExperienceAvailability_BlocksArtifactsWithoutVerification proves
// a failing, slow or absent Go check serves no artifact, and that Go's own
// verification failure stays distinct from Caddy's transport failure.
func TestRouteExperienceAvailability_BlocksArtifactsWithoutVerification(t *testing.T) {
	routeID := uuid.New()
	key := signingKey(t)
	now := time.Now()
	var clock atomic.Pointer[time.Time]
	clock.Store(&now)
	token := expectedToken(t, key, routeID, 1)
	site := map[string]string{"index.html": "HOME", "404.html": "GENERIC-NOT-FOUND"}
	artifacts := map[string]string{
		"shell/index.html": "LOADING-GL",
		"routes/" + routeID.String() + "/" + token + "/index.html": "BLOCKED-ARTIFACT",
	}
	path := "/rutas/" + routeID.String() + "/"

	unreachable, err := database.NewPool(context.Background(), unreachableDatabaseURL(t))
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(unreachable.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	occupied := occupiedPublicDetailPool(t, ctx)

	for name, test := range map[string]struct {
		checkAddr string
		status    func(int) bool
	}{
		"database failure": {serveAvailability(t, postgres.NewStore(unreachable), key, &clock), func(s int) bool { return s == 503 }},
		"owned deadline":   {serveAvailability(t, postgres.NewStore(occupied), key, &clock), func(s int) bool { return s >= 500 }},
		"go unavailable":   {caddytest.ReserveClosedAddr(t), func(s int) bool { return s >= 500 && s != 503 }},
	} {
		t.Run(name, func(t *testing.T) {
			baseURL := startGuard(t, test.checkAddr, site, artifacts)
			got := caddytest.Send(t, baseURL, http.MethodGet, path, nil)
			if !test.status(got.Status) || strings.Contains(got.Body, "BLOCKED-ARTIFACT") || strings.Contains(got.Body, "LOADING") {
				t.Fatalf("got %d %q, want a blocked server error", got.Status, got.Body)
			}
		})
	}
}
