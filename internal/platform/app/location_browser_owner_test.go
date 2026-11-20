//go:build integration

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/DeJordev/saefora/db/migrations"
	"github.com/DeJordev/saefora/deploy/caddy/caddytest"
	"github.com/DeJordev/saefora/internal/forecast"
)

// The location browser smoke's owner: production dependencies, API and the
// local Caddy site over the real database, fed by the controlled sources of
// location_browser_source_test.go. It owns one observed run under an
// exclusive reservation and applies the control channel's phases as
// storage and upstream checkpoints. Every resource is released by test
// cleanup, including after a partial startup.

const (
	// smokeDatabaseBound bounds each readiness and database operation.
	smokeDatabaseBound = 10 * time.Second
	// smokeReservationKey is the session advisory lock only one smoke holds.
	smokeReservationKey int64 = 0x5341_4546_4f52_4131
	// smokeFailureAttempts is how often one failing consultation reaches the
	// numeric source: the MeteoSIX client's three attempts for a retryable 503.
	smokeFailureAttempts = 3
)

var errSmokeReserved = errors.New("another location browser smoke holds the reservation")

// smokeOwnerOptions names the generated site and the journeys to accept;
// holdUpstream holds the first numeric upstream request (see heldUpstream).
type smokeOwnerOptions struct {
	publicRoot   string
	journeys     []smokeJourney
	holdUpstream bool
}

type smokeOwner struct {
	site     string // the Caddy origin the browser uses
	api      string // the API listener behind it
	schedule smokeSchedule
	weather  *smokeWeatherSource
	names    *smokeNameSource
	logs     *lockedBuffer
	proxyLog *caddytest.Output
	storage  smokeStorage
	control  *smokeControl

	mu        sync.Mutex // guards the active journey's baselines
	baseline  smokeWeatherCount
	nameStart smokeNameCounts
	cold      storageSnapshot
}

// startSmokeOwner is startInterruptibleSmokeOwner without interruption.
func startSmokeOwner(t *testing.T, options smokeOwnerOptions) (*smokeOwner, error) {
	t.Helper()
	return startInterruptibleSmokeOwner(context.Background(), t, options)
}

// startInterruptibleSmokeOwner composes and readies the owner; cancelling
// ctx interrupts readiness. Any failure after the first resource is returned
// as an error; cleanup already registered on t releases what was acquired,
// on its own bounded contexts.
func startInterruptibleSmokeOwner(ctx context.Context, t *testing.T, options smokeOwnerOptions) (*smokeOwner, error) {
	t.Helper()
	databaseURL := testDatabaseURL(t)
	expected, err := migrations.ExpectedVersion()
	if err != nil {
		return nil, fmt.Errorf("embedded schema version: %w", err)
	}
	schedule := newSmokeSchedule(time.Now())
	owner := &smokeOwner{schedule: schedule, weather: newSmokeWeatherSource(t, schedule), names: newSmokeNameSource(), logs: captureProcessLogs(t)}
	ctx, cancel := context.WithTimeout(ctx, smokeDatabaseBound)
	defer cancel()
	deps, err := openPostgresWithProviders(ctx, databaseURL, expected, owner.weatherProvider(options), owner.names.provider())
	if err != nil {
		return nil, errors.New("open dependencies failed")
	}
	t.Cleanup(deps.Close)
	if err := deps.Ready(ctx); err != nil {
		return nil, fmt.Errorf("readiness: database is not at the embedded schema: %w", err)
	}
	pool := deps.(postgresDependencies).pool
	release, err := reserveSmoke(ctx, pool)
	if err != nil {
		return nil, err
	}
	t.Cleanup(release)
	owner.storage = smokeStorage{pool: pool, runID: ownObservedRun(t, pool, schedule.modelRun)}
	if owner.storage.before, err = owner.storage.snapshot(ctx); err != nil {
		return nil, err
	}
	if err := owner.serve(t, deps); err != nil {
		return nil, err
	}
	site, err := caddytest.StartLocationPrivacy(t, strings.TrimPrefix(owner.api, "http://"), options.publicRoot)
	if err != nil {
		return nil, fmt.Errorf("readiness: proxy: %w", err)
	}
	owner.site = site.BaseURL
	owner.proxyLog = site.Output
	if err := owner.ready(ctx, options.publicRoot); err != nil {
		return nil, fmt.Errorf("readiness: %w", err)
	}
	run := fmt.Sprintf("location-smoke-%d", owner.storage.runID)
	if owner.control, err = startSmokeControl(t, run, options.journeys, owner); err != nil {
		return nil, err
	}
	return owner, nil
}

// weatherProvider is the controlled weather source's provider, holding its
// first numeric request when the options ask for it.
func (o *smokeOwner) weatherProvider(options smokeOwnerOptions) forecastProvider {
	provider := o.weather.provider()
	if options.holdUpstream {
		provider.client.Transport = &heldUpstream{base: provider.client.Transport}
	}
	return provider
}

// serve runs the production server on a loopback listener; cleanup shuts it
// down and requires Serve to return.
func (o *smokeOwner) serve(t *testing.T, deps dependencies) error {
	t.Helper()
	configuration := assemblyConfig()
	configuration.ForecastAPIKey = smokeForecastKey
	server, err := newAPIServer(configuration, deps, slog.Default())
	if err != nil {
		return fmt.Errorf("assemble server: %w", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	o.api = "http://" + listener.Addr().String()
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Errorf("shut down API: %v", err)
		}
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("serve: %v", err)
		}
	})
	return nil
}

// ready requires both generated localized pages, unchanged, and the proxied
// API's readiness. A missing prerequisite fails; it never skips.
func (o *smokeOwner) ready(ctx context.Context, publicRoot string) error {
	client := &http.Client{Timeout: smokeDatabaseBound}
	for path, file := range map[string]string{"/localizacions/": "localizacions", "/es/localizaciones/": "es/localizaciones"} {
		generated, err := os.ReadFile(filepath.Join(publicRoot, filepath.FromSlash(file), "index.html"))
		if err != nil {
			return fmt.Errorf("generated page %s is missing; run make build first", path)
		}
		status, body, err := get(ctx, client, o.site+path)
		if err != nil || status != http.StatusOK || body != string(generated) {
			return fmt.Errorf("page %s answered %d (%v), want the generated page", path, status, err)
		}
	}
	if status, _, err := get(ctx, client, o.site+"/api/v1/health/ready"); err != nil || status != http.StatusOK {
		return fmt.Errorf("proxied API readiness answered %d (%v)", status, err)
	}
	return nil
}

func get(ctx context.Context, client *http.Client, address string) (int, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, "", err
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<22))
	return response.StatusCode, string(body), err
}

// apply is the owner's effect for one accepted control phase.
func (o *smokeOwner) apply(journey smokeJourney, step smokeStep) error {
	ctx, cancel := context.WithTimeout(context.Background(), smokeDatabaseBound)
	defer cancel()
	o.mu.Lock()
	defer o.mu.Unlock()
	cell := journey.point.cell
	var err error
	switch step.phase {
	case "begin":
		err = o.begin(ctx, cell)
	case "checkpoint":
		err = o.checkpoint(ctx, cell, step.stage)
	case "arm":
		err = o.arm(ctx, cell)
	case "recover":
		err = o.recover(ctx, cell)
	case "finish":
		err = o.finish(ctx, cell, journey.failure)
	default:
		err = errors.New("unknown phase")
	}
	if err == nil && step.phase != "begin" {
		err = o.nameRequests(journey.nameRequests())
	}
	if err == nil {
		err = o.storage.onlyOwnedCacheChanged(ctx)
	}
	return err
}

// smokeNamedRequests is what a named journey sends to the name sources
// before its cold checkpoint, and nothing after: the four province searches
// of one submitted search, one read of each NGBE candidate's item and a
// second read of the chosen item when it is resolved.
var smokeNamedRequests = smokeNameCounts{candidates: 4, items: map[string]int{"910001": 1, smokeNamedSelection.id: 2, "910003": 1}}

// nameRequests is what the journey may have sent to the name sources since
// begin: nothing for a typed coordinate.
func (j smokeJourney) nameRequests() smokeNameCounts {
	if j.point.id != smokeNamedCase.id {
		return smokeNameCounts{items: map[string]int{}}
	}
	return smokeNamedRequests
}

// nameRequests requires exactly want to have reached the name sources since
// begin, with nothing unexpected.
func (o *smokeOwner) nameRequests(want smokeNameCounts) error {
	now := o.names.counts()
	got := smokeNameCounts{candidates: now.candidates - o.nameStart.candidates, items: map[string]int{},
		unexpected: now.unexpected - o.nameStart.unexpected}
	for id, count := range now.items {
		if delta := count - o.nameStart.items[id]; delta != 0 {
			got.items[id] = delta
		}
	}
	if got.candidates != want.candidates || got.unexpected != want.unexpected || !maps.Equal(got.items, want.items) {
		return fmt.Errorf("name source requests %+v, want %+v", got, want)
	}
	return nil
}

// begin makes the journey's cell cold: an earlier journey's owned
// generation for it is dropped, and request deltas start here.
func (o *smokeOwner) begin(ctx context.Context, cell smokeCell) error {
	if _, err := o.storage.dropCell(ctx, cell); err != nil {
		return err
	}
	o.baseline, o.nameStart, o.cold = o.weather.counts(cell), o.names.counts(), nil
	return o.storage.uncachedCell(ctx, cell)
}

// checkpoint requires one cold fill and, after it, cache hits only: the
// same generation and no further upstream request.
func (o *smokeOwner) checkpoint(ctx context.Context, cell smokeCell, stage string) error {
	rows, err := o.storage.cachedCell(ctx, cell, o.schedule)
	if err != nil {
		return err
	}
	if err := o.requests(cell, smokeWeatherCount{Numeric: 1, Solar: 1}); err != nil {
		return fmt.Errorf("%s: %w", stage, err)
	}
	if stage == "cold" {
		o.cold = rows
		return o.verifyPrivateCacheText(ctx, cell)
	}
	if changed := snapshotChanges(o.cold, rows, nil); len(changed) != 0 {
		return fmt.Errorf("%s: cached generation changed in %v", stage, changed)
	}
	return nil
}

// arm turns the next consultation into an actual miss against a failing
// numeric source: the cell's verified owned generation is dropped.
func (o *smokeOwner) arm(ctx context.Context, cell smokeCell) error {
	if dropped, err := o.storage.dropCell(ctx, cell); err != nil || dropped != 1 {
		return fmt.Errorf("arm dropped %d owned generations (%v), want 1", dropped, err)
	}
	o.weather.armFailure(cell, smokeFailureAttempts)
	return nil
}

// recover requires the failure to have reached the source, retries included, and to have
// stored nothing, then restores the source.
func (o *smokeOwner) recover(ctx context.Context, cell smokeCell) error {
	if served := o.weather.restore(cell); served != smokeFailureAttempts {
		return fmt.Errorf("failing source answered %d times, want %d", served, smokeFailureAttempts)
	}
	if err := o.storage.uncachedCell(ctx, cell); err != nil {
		return fmt.Errorf("failed consultation stored a generation: %w", err)
	}
	return nil
}

// finish requires the journey's final generation: the cold one, or after a
// failure a new one refilled by exactly one more successful fetch of each kind.
func (o *smokeOwner) finish(ctx context.Context, cell smokeCell, failure bool) error {
	rows, err := o.storage.cachedCell(ctx, cell, o.schedule)
	if err != nil {
		return err
	}
	if !failure {
		return o.requests(cell, smokeWeatherCount{Numeric: 1, Solar: 1})
	}
	if changed := snapshotChanges(o.cold, rows, nil); len(changed) == 0 {
		return errors.New("refill kept the dropped generation")
	}
	if err := o.verifyPrivateCacheText(ctx, cell); err != nil {
		return err
	}
	return o.requests(cell, smokeWeatherCount{Numeric: 2 + smokeFailureAttempts, Solar: 2, Failed: smokeFailureAttempts})
}

// requests requires exactly want to have reached the cell since begin,
// with nothing unexpected at either source.
func (o *smokeOwner) requests(cell smokeCell, want smokeWeatherCount) error {
	now := o.weather.counts(cell)
	got := smokeWeatherCount{Numeric: now.Numeric - o.baseline.Numeric, Solar: now.Solar - o.baseline.Solar, Failed: now.Failed - o.baseline.Failed}
	if got != want || o.weather.unexpectedRequests() != 0 || o.names.counts().unexpected != 0 {
		return fmt.Errorf("upstream requests %+v (unexpected %d/%d), want %+v", got,
			o.weather.unexpectedRequests(), o.names.counts().unexpected, want)
	}
	return nil
}

const (
	// smokeOwnerWork bounds the owner's readiness and browser runner;
	// Playwright's own pass bound is 8 min, the binary's timeout 12 min.
	smokeOwnerWork = 10 * time.Minute
	// smokeBrowserStopDelay is how long an interrupted runner may take to
	// close its browser before it is killed.
	smokeBrowserStopDelay = 30 * time.Second
	smokeBrowserVerified  = "Location smoke browser run verified: location-smoke 4 tests."
)

// The real smoke: Chromium drives the generated pages through the actual
// proxy, API and database while the owner checks every control phase.
// SIGINT or SIGTERM interrupts readiness or the browser runner; the test
// then fails after its cleanup has released everything it owned.
func TestLocationExperienceBrowserSmoke(t *testing.T) {
	interrupted, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(interrupted, smokeOwnerWork)
	defer cancel()
	pool := outsidePool(t)
	before := takeSnapshot(t, pool)
	t.Run("browser", func(t *testing.T) {
		t.Log(smokeReadinessStarting)
		owner, err := startInterruptibleSmokeOwner(ctx, t, smokeOwnerOptions{publicRoot: generatedPublicRoot(t),
			journeys: smokeJourneys, holdUpstream: *smokeHoldUpstream})
		if ctx.Err() != nil {
			t.Fatalf("owner readiness interrupted: %v (start: %v)", ctx.Err(), err)
		}
		if err != nil {
			t.Fatalf("start owner: %v", err)
		}
		t.Logf("%s site=%s api=%s", smokeListening, owner.site, owner.api)
		manifest, control := owner.writeManifests(t)
		t.Log(smokeBrowserStarting)
		output, err := runSmokeBrowser(ctx, manifest, control)
		t.Logf("location smoke browser output:\n%s", output)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output, smokeBrowserVerified) {
			t.Fatalf("browser runner did not report %q", smokeBrowserVerified)
		}
		if err := owner.control.verify(); err != nil {
			t.Fatalf("control: %v", err)
		}
		owner.assertPrivateDiagnostics(t)
	})
	assertReleased(t, pool, before)
}

// runSmokeBrowser runs the location smoke runner under ctx, which interrupts
// it with SIGINT so it stops its browser itself. Only a clean exit succeeds.
func runSmokeBrowser(ctx context.Context, manifest, control string) (string, error) {
	web, err := filepath.Abs(filepath.Join("..", "..", "..", "web"))
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "node", filepath.Join("scripts", "run-location-smoke-e2e.mjs"), "--manifest", manifest, "--control", control)
	cmd.Dir = web
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = smokeBrowserStopDelay
	output, err := cmd.CombinedOutput()
	// Only the stop delay kills the runner; ending by the SIGINT it was sent,
	// before it could install its handler, is an interruption.
	var status syscall.WaitStatus
	if cmd.ProcessState != nil {
		status, _ = cmd.ProcessState.Sys().(syscall.WaitStatus)
	}
	forced := errors.Is(err, exec.ErrWaitDelay) || (status.Signaled() && status.Signal() == syscall.SIGKILL)
	switch {
	case forced:
		return string(output), errors.New("browser runner was killed; its cleanup is unconfirmed")
	case ctx.Err() != nil:
		return string(output), fmt.Errorf("browser runner interrupted: %w (exit %v)", ctx.Err(), err)
	case err != nil:
		return string(output), fmt.Errorf("browser runner failed: %w", err)
	}
	return string(output), nil
}

// writeManifests writes the public expectations manifest and the owner-only
// (0600) control file of version 1 and returns their absolute paths. The
// manifest holds only reviewed expectations: no database address, key or token.
func (o *smokeOwner) writeManifests(t *testing.T) (string, string) {
	t.Helper()
	windows := map[string][]smokeManifestWindow{}
	for _, hours := range []int{2, 4, 6} {
		key := strconv.Itoa(hours)
		for _, window := range o.schedule.expectedWindows(hours) {
			windows[key] = append(windows[key], smokeManifestWindow{
				Start: window.start.Format(time.RFC3339), End: window.end.Format(time.RFC3339), Category: window.category})
		}
	}
	manifest := map[string]any{
		"version": 1, "run": o.control.run, "origin": o.site, "day": o.schedule.dayDate(), "windows": windows,
		"provenance": map[string]string{"policy": smokePolicy, "model": smokeModel, "grid": smokeGrid, "modelRun": o.schedule.modelRun.Format(time.RFC3339)},
		"cases": []map[string]any{
			smokeManifestCase("L1-gl", "gl", smokeCoordinateCase, true), smokeManifestCase("L1-es", "es", smokeCoordinateCase, false),
			smokeManifestCase("L2-gl", "gl", smokeNamedCase, false), smokeManifestCase("L2-es", "es", smokeNamedCase, false),
		},
	}
	control := map[string]any{"version": 1, "run": o.control.run, "origin": o.control.origin, "token": o.control.token}
	directory := t.TempDir()
	return writeSmokeJSON(t, filepath.Join(directory, "manifest.json"), manifest, 0o644),
		writeSmokeJSON(t, filepath.Join(directory, "control.json"), control, 0o600)
}

type smokeManifestWindow struct {
	Start    string `json:"start"`
	End      string `json:"end"`
	Category string `json:"category"`
}

// smokeManifestCase is one journey with its reviewed point anchors and, for a
// named journey, its search and explicit non-first NGBE choice.
func smokeManifestCase(id, locale string, point smokeCase, failure bool) map[string]any {
	coordinate := func(p forecast.Point) smokeCoordinate {
		return smokeCoordinate{Latitude: p.Latitude, Longitude: p.Longitude}
	}
	centre := point.cell.centre
	var effective []map[string]any
	for _, anchor := range []struct {
		variable string
		at       forecast.Point
	}{
		{"air_temperature", shift(centre, smokeTemperatureOffset)}, {"hourly_precipitation", centre},
		{"wind_speed", shift(centre, smokeWindOffset)}, {"wind_direction", shift(centre, smokeWindOffset)},
		{"snow_level", shift(centre, smokeSnowLevelOffset)},
	} {
		effective = append(effective, map[string]any{"variable": anchor.variable, "coordinate": coordinate(anchor.at)})
	}
	journey := map[string]any{"id": id, "locale": locale, "refreshFailure": failure,
		"point": map[string]any{"selected": coordinate(point.selected), "centre": coordinate(centre), "effective": effective}}
	if point.id != smokeNamedCase.id {
		journey["entry"] = "coordinate"
		return journey
	}
	var results []map[string]string
	for _, result := range smokeExpectedSearchResults {
		parts := strings.SplitN(result, ":", 3)
		results = append(results, map[string]string{"source": parts[0], "id": parts[1], "name": parts[2]})
	}
	journey["entry"] = "name"
	journey["search"] = map[string]any{"text": smokeSearchText, "results": results,
		"choice": map[string]string{"source": "ngbe", "id": smokeNamedSelection.id}}
	return journey
}

func writeSmokeJSON(t *testing.T, path string, value any, mode os.FileMode) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode %s: %v", filepath.Base(path), err)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatalf("write %s: %v", filepath.Base(path), err)
	}
	return path
}
