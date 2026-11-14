//go:build integration

package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	// privacyBrowserStopDelay bounds the proof's own cleanup after an
	// interrupt; past it the process is killed and the run fails.
	privacyBrowserStopDelay = 40 * time.Second
	privacyPhasePrefix      = "location-privacy: phase "
)

// privacyBrowserScenarios and privacyBrowserSteps are the complete scenario
// report the proof must deliver, in order. Go owns the expectation; the
// proof module only reports what it actually executed.
var (
	privacyBrowserScenarios = []string{"gl-desktop", "gl-narrow", "es-desktop", "es-narrow"}
	privacyBrowserSteps     = []string{"disclosed", "typed-without-submit", "safe-name-error", "name-resolved-draft",
		"confirmed-name-point", "weather-refusal", "confirmed-manual-point", "shared-confirmed", "map-activated",
		"map-prepared-without-consultation", "external-navigation"}
)

// privacyBrowserReport is the machine-readable report the proof writes once,
// complete or not, before it exits.
type privacyBrowserReport struct {
	Complete bool   `json:"complete"`
	RunID    string `json:"runId"`
	Browser  string `json:"browser"`
	Failure  string `json:"failure"`
	Control  struct {
		URL     string `json:"url"`
		Referer string `json:"referer"`
	} `json:"control"`
	Scenarios []privacyBrowserScenario `json:"scenarios"`
}

type privacyBrowserScenario struct {
	Name     string                `json:"name"`
	Viewport string                `json:"viewport"`
	Touch    bool                  `json:"touch"`
	Steps    []string              `json:"steps"`
	API      []privacyBrowserCall  `json:"api"`
	External []privacyExternalCall `json:"external"`
	Storage  map[string]any        `json:"storage"`
	Problems []string              `json:"problems"`
}

// privacyBrowserCall is one same-origin API request as Chromium sent it.
type privacyBrowserCall struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Query  string `json:"query"`
	Body   string `json:"body"`
}

// privacyExternalCall is one request that left the site, with the phase in
// which Chromium issued it and the identifying headers it carried.
type privacyExternalCall struct {
	URL     string `json:"url"`
	Phase   string `json:"phase"`
	Referer string `json:"referer"`
	Cookie  string `json:"cookie"`
}

// privacyAPIBodyKeys are the only request members each API may receive.
var privacyAPIBodyKeys = map[string][]string{
	geographicNameSearchesPath:    {"text"},
	geographicNameResolutionsPath: {"id", "source"},
	locationEvaluationsPath:       {"durationHours", "latitude", "longitude"},
}

// checkBrowserReport lists every way report falls short of a complete,
// successful run of runID; an empty list is the only success.
func checkBrowserReport(report privacyBrowserReport, runID string) []string {
	var problems []string
	if !report.Complete || report.Failure != "" || report.RunID != runID {
		problems = append(problems, fmt.Sprintf("run %q complete=%t failure=%q", report.RunID, report.Complete, report.Failure))
	}
	if report.Control.URL == "" || report.Control.Referer == "" {
		problems = append(problems, "receiver positive control missing")
	}
	names := make([]string, 0, len(report.Scenarios))
	for _, scenario := range report.Scenarios {
		names = append(names, scenario.Name)
		problems = append(problems, checkBrowserScenario(scenario)...)
	}
	if !slices.Equal(names, privacyBrowserScenarios) {
		problems = append(problems, fmt.Sprintf("scenarios %v, want %v", names, privacyBrowserScenarios))
	}
	return problems
}

func checkBrowserScenario(scenario privacyBrowserScenario) []string {
	var problems []string
	if !slices.Equal(scenario.Steps, privacyBrowserSteps) {
		problems = append(problems, fmt.Sprintf("steps %v", scenario.Steps))
	}
	for _, problem := range scenario.Problems {
		problems = append(problems, "reported "+problem)
	}
	problems = append(problems, checkBrowserAPI(scenario.API)...)
	problems = append(problems, checkBrowserExternal(scenario.External)...)
	for index := range problems {
		problems[index] = scenario.Name + ": " + problems[index]
	}
	return problems
}

// checkBrowserAPI requires the expected same-origin calls with only their
// contract members.
func checkBrowserAPI(calls []privacyBrowserCall) []string {
	var problems []string
	counts := map[string]int{}
	for _, call := range calls {
		counts[call.Path]++
		if keys := jsonKeys(call.Body); call.Method != http.MethodPost || call.Query != "" || !slices.Equal(keys, privacyAPIBodyKeys[call.Path]) {
			problems = append(problems, fmt.Sprintf("API call %s %s%s with members %v", call.Method, call.Path, call.Query, keys))
		}
	}
	if counts[geographicNameSearchesPath] != 2 || counts[geographicNameResolutionsPath] != 1 || counts[locationEvaluationsPath] != 3 {
		problems = append(problems, fmt.Sprintf("API calls %v, want 2 searches, 1 resolution and 3 evaluations", counts))
	}
	return problems
}

// checkBrowserExternal requires map requests and one navigation to leave the
// site, only after activation and without referrer or cookie.
func checkBrowserExternal(calls []privacyExternalCall) []string {
	var problems []string
	phases := map[string]int{}
	for _, call := range calls {
		phases[call.Phase]++
		if call.Referer != "" || call.Cookie != "" || (call.Phase != "map" && call.Phase != "navigation") {
			problems = append(problems, fmt.Sprintf("external request %s in phase %q carried referer %q, cookie=%t",
				call.URL, call.Phase, call.Referer, call.Cookie != ""))
		}
	}
	if phases["map"] == 0 || phases["navigation"] != 1 {
		problems = append(problems, fmt.Sprintf("external phases %v, want map requests and one navigation", phases))
	}
	return problems
}

// jsonKeys returns the sorted members of a JSON object, or nil.
func jsonKeys(body string) []string {
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(body), &object) != nil {
		return nil
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// privacyBrowserRun is one invocation of the dedicated proof.
type privacyBrowserRun struct {
	origin       string
	receiverPort string
	report       string
	runID        string
	// onPhase, if set, receives each phase the proof announces.
	onPhase func(string)
}

func newPrivacyRunID(t *testing.T) string {
	t.Helper()
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	return "lp-" + hex.EncodeToString(random)
}

// phaseWriter keeps the proof's output and announces complete phase lines.
type phaseWriter struct {
	output  *lockedBuffer
	mu      sync.Mutex
	partial []byte
	onPhase func(string)
}

func (w *phaseWriter) Write(p []byte) (int, error) {
	_, _ = w.output.Write(p)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.partial = append(w.partial, p...)
	for {
		line, rest, found := bytes.Cut(w.partial, []byte("\n"))
		if !found {
			return len(p), nil
		}
		w.partial = rest
		if phase, ok := strings.CutPrefix(string(line), privacyPhasePrefix); ok && w.onPhase != nil {
			w.onPhase(phase)
		}
	}
}

// runPrivacyBrowser runs the proof under ctx, which interrupts it with
// SIGINT so it releases Chromium itself. Only a clean exit is success: a
// timeout, an interrupt, a forced kill or a nonzero exit is an error.
func runPrivacyBrowser(ctx context.Context, t *testing.T, run privacyBrowserRun) (string, error) {
	t.Helper()
	entry, err := filepath.Abs(filepath.Join("..", "..", "..", "web", "tests", "e2e", "location-privacy.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "node", entry, "--origin", run.origin, "--receiver-port", run.receiverPort,
		"--report", run.report, "--run-id", run.runID)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = privacyBrowserStopDelay
	output := &lockedBuffer{}
	cmd.Stdout = &phaseWriter{output: output, onPhase: run.onPhase}
	cmd.Stderr = output
	err = cmd.Run()
	forced := errors.Is(err, exec.ErrWaitDelay) || (cmd.ProcessState != nil && !cmd.ProcessState.Exited())
	switch {
	case forced:
		return output.String(), fmt.Errorf("browser proof was killed; its cleanup is unconfirmed: %w", err)
	case ctx.Err() != nil:
		return output.String(), fmt.Errorf("browser proof interrupted: %w (exit %v)", ctx.Err(), err)
	case err != nil:
		return output.String(), fmt.Errorf("browser proof failed: %w", err)
	}
	return output.String(), nil
}

// readBrowserReport decodes the report the proof wrote, if any.
func readBrowserReport(path string) (privacyBrowserReport, error) {
	var report privacyBrowserReport
	data, err := os.ReadFile(path)
	if err != nil {
		return report, err
	}
	return report, json.Unmarshal(data, &report)
}

// assertNoBrowserProcess fails while any process still carries the run's
// marker argument, which only its Chromium processes have.
func assertNoBrowserProcess(t *testing.T, runID string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := exec.Command("pgrep", "-f", "saefora-location-privacy-run="+runID).Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Chromium processes of run %s remain (pgrep: %v)", runID, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Interrupting the proof while Chromium starts, or while a scenario runs,
// ends it through its own cleanup: it exits by itself within the delay,
// reports failure, writes no complete report and leaves no Chromium.
func TestLocationExperiencePrivacyBrowserCancellationReleasesChromium(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><title>held</title>"))
	}))
	t.Cleanup(site.Close)
	receiver := startPrivacyReceiver(t)
	for _, phase := range []string{"launching", "scenario " + privacyBrowserScenarios[0]} {
		t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			run := privacyBrowserRun{origin: site.URL, receiverPort: receiver.port(), report: filepath.Join(t.TempDir(), "report.json"),
				runID: newPrivacyRunID(t)}
			var once sync.Once
			reached := false
			run.onPhase = func(announced string) {
				if announced == phase {
					once.Do(func() { reached = true; cancel() })
				}
			}
			output, err := runPrivacyBrowser(ctx, t, run)
			t.Logf("proof output:\n%s", output)
			if !reached || err == nil || strings.Contains(err.Error(), "killed") {
				t.Fatalf("interrupt at %q reached=%t: %v; want an interrupted run that cleaned up itself", phase, reached, err)
			}
			if report, err := readBrowserReport(run.report); err == nil && report.Complete {
				t.Fatal("an interrupted run reported completion")
			}
			assertNoBrowserProcess(t, run.runID)
		})
	}
}
