//go:build integration

package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// The location browser smoke's test-control channel. Only the Node test
// process talks to it, on its own loopback listener with a per-run token:
// the application page never receives either. It accepts only the next
// enumerated phase of the active journey and applies the owner's effect for
// it; anything else is refused and kept as a violation, so a missing,
// repeated, reordered or unconsumed phase fails the run.

const (
	smokeControlPath      = "/control"
	smokeControlBodyLimit = 1 << 10
)

// smokeJourney is one browser case: its point, and whether it alone proves
// the refresh failure and recovery.
type smokeJourney struct {
	id      string
	point   smokeCase
	failure bool
}

// smokeJourneys are the four browser identities, in execution order.
var smokeJourneys = []smokeJourney{
	{id: "L1-gl", point: smokeCoordinateCase, failure: true},
	{id: "L1-es", point: smokeCoordinateCase},
	{id: "L2-gl", point: smokeNamedCase},
	{id: "L2-es", point: smokeNamedCase},
}

// smokeStep is one phase, with its checkpoint stage when it has one.
type smokeStep struct{ phase, stage string }

func (s smokeStep) String() string { return strings.TrimSpace(s.phase + " " + s.stage) }

func (s smokeStep) request(run, journey string) string {
	body, _ := json.Marshal(smokeControlRequest{Run: run, Case: journey, Phase: s.phase, Stage: s.stage})
	return string(body)
}

// steps is the journey's only accepted phase order: a cold fill, the 2→4→6
// h replacement and a refresh, then the owned miss and recovery when the
// journey proves the failure.
func (j smokeJourney) steps() []smokeStep {
	steps := []smokeStep{{"begin", ""}, {"checkpoint", "cold"}, {"checkpoint", "durations"}, {"checkpoint", "refresh"}}
	if j.failure {
		steps = append(steps, smokeStep{"arm", ""}, smokeStep{"recover", ""})
	}
	return append(steps, smokeStep{"finish", ""})
}

// smokeControlRequest is the strict control payload; it names no SQL, URL
// or value, only the phase of a known journey.
type smokeControlRequest struct {
	Run   string `json:"run"`
	Case  string `json:"case"`
	Phase string `json:"phase"`
	Stage string `json:"stage,omitempty"`
}

// smokeEffects is what the owner does when a phase is accepted. An error
// keeps the journey at that phase.
type smokeEffects interface {
	apply(journey smokeJourney, step smokeStep) error
}

// smokeControl serializes phases; effects run under its lock.
type smokeControl struct {
	origin     string
	token      string
	run        string
	journeys   []smokeJourney
	effects    smokeEffects
	mu         sync.Mutex
	position   map[string]int
	active     string
	violations []string
}

// startSmokeControl serves the control channel until the test ends.
func startSmokeControl(t *testing.T, run string, journeys []smokeJourney, effects smokeEffects) (*smokeControl, error) {
	t.Helper()
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, fmt.Errorf("control token: %w", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("control listener: %w", err)
	}
	control := &smokeControl{origin: "http://" + listener.Addr().String(), token: hex.EncodeToString(secret), run: run,
		journeys: journeys, effects: effects, position: map[string]int{}}
	server := &http.Server{Handler: http.HandlerFunc(control.serve), ReadHeaderTimeout: smokeDatabaseBound}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), smokeDatabaseBound)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Errorf("shut down control: %v", err)
		}
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("serve control: %v", err)
		}
	})
	return control, nil
}

func (c *smokeControl) serve(w http.ResponseWriter, r *http.Request) {
	request, status := c.admit(w, r)
	if status == http.StatusOK {
		status = c.advance(request)
	}
	w.WriteHeader(status)
}

// admit checks the transport, token and strict payload. Its refusals name
// only the reason, never what was sent.
func (c *smokeControl) admit(w http.ResponseWriter, r *http.Request) (smokeControlRequest, int) {
	var request smokeControlRequest
	if r.Method != http.MethodPost || r.URL.Path != smokeControlPath {
		return request, c.refuse(http.StatusMethodNotAllowed, "control request is not a POST to the control path")
	}
	sent := []byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if subtle.ConstantTimeCompare(sent, []byte(c.token)) != 1 {
		return request, c.refuse(http.StatusUnauthorized, "control request without the run token")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, smokeControlBodyLimit))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&request)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return request, c.refuse(http.StatusRequestEntityTooLarge, "control body exceeds its bound")
	case err != nil || decoder.Decode(&struct{}{}) != io.EOF:
		return request, c.refuse(http.StatusBadRequest, "control body is not one strict request")
	}
	return request, http.StatusOK
}

// advance accepts request only as the exact next step of a listed journey,
// with no other journey active, then applies its effect.
func (c *smokeControl) advance(request smokeControlRequest) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	journey, listed := c.journey(request.Case)
	switch {
	case request.Run != c.run:
		return c.refuseLocked(http.StatusConflict, "control request names another run")
	case !listed:
		return c.refuseLocked(http.StatusConflict, "control request names an unlisted case")
	case c.active != "" && c.active != journey.id:
		return c.refuseLocked(http.StatusConflict, journey.id+": begun while "+c.active+" is active")
	}
	steps := journey.steps()
	position := c.position[journey.id]
	step := smokeStep{phase: request.Phase, stage: request.Stage}
	if position >= len(steps) || steps[position] != step {
		return c.refuseLocked(http.StatusConflict, journey.id+": out-of-order phase")
	}
	if err := c.effects.apply(journey, step); err != nil {
		c.violations = append(c.violations, journey.id+": "+step.String()+": "+err.Error())
		return http.StatusInternalServerError
	}
	c.position[journey.id] = position + 1
	c.active = journey.id
	if position+1 == len(steps) {
		c.active = ""
	}
	return http.StatusNoContent
}

func (c *smokeControl) journey(id string) (smokeJourney, bool) {
	for _, journey := range c.journeys {
		if journey.id == id {
			return journey, true
		}
	}
	return smokeJourney{}, false
}

func (c *smokeControl) refuse(status int, reason string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.refuseLocked(status, reason)
}

func (c *smokeControl) refuseLocked(status int, reason string) int {
	c.violations = append(c.violations, reason)
	return status
}

// verify reports every violation and every journey that did not finish.
func (c *smokeControl) verify() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	problems := append([]string(nil), c.violations...)
	for _, journey := range c.journeys {
		if done := c.position[journey.id]; done != len(journey.steps()) {
			problems = append(problems, fmt.Sprintf("%s: stopped after %d of %d phases", journey.id, done, len(journey.steps())))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "\n"))
}

// send posts body as the Node test process would and returns the status.
func (c *smokeControl) send(t *testing.T, token, body string) int {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, c.origin+smokeControlPath, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build control request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: time.Minute}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("control request failed: %v", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode
}

// recordingEffects accepts every phase and records it, or fails one phase.
type recordingEffects struct {
	seen []string
	fail string
}

func (e *recordingEffects) apply(journey smokeJourney, step smokeStep) error {
	e.seen = append(e.seen, journey.id+":"+step.String())
	if step.String() == e.fail {
		return errors.New("effect refused")
	}
	return nil
}

func startTestControl(t *testing.T, effects smokeEffects) *smokeControl {
	t.Helper()
	journeys := []smokeJourney{smokeJourneys[0], smokeJourneys[1]}
	control, err := startSmokeControl(t, "run-a", journeys, effects)
	if err != nil {
		t.Fatalf("start control: %v", err)
	}
	return control
}

func TestLocationExperienceBrowserControlAcceptsTheOrderedPhases(t *testing.T) {
	effects := &recordingEffects{}
	control := startTestControl(t, effects)
	for _, journey := range control.journeys {
		for _, step := range journey.steps() {
			if status := control.send(t, control.token, step.request("run-a", journey.id)); status != http.StatusNoContent {
				t.Fatalf("%s %s = %d, want 204", journey.id, step, status)
			}
		}
	}
	if err := control.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got, want := len(effects.seen), len(smokeJourneys[0].steps())+len(smokeJourneys[1].steps()); got != want {
		t.Errorf("effects = %d, want %d", got, want)
	}
}

func TestLocationExperienceBrowserControlRejectsWithoutPrintingTheToken(t *testing.T) {
	control := startTestControl(t, &recordingEffects{})
	begin := `{"run":"run-a","case":"L1-gl","phase":"begin"}`
	cases := []struct {
		name, token, body string
		status            int
	}{
		{"wrong token", "not-the-token", begin, http.StatusUnauthorized},
		{"missing token", "", begin, http.StatusUnauthorized},
		{"oversized body", control.token, `{"run":"` + strings.Repeat("a", 2048) + `"}`, http.StatusRequestEntityTooLarge},
		{"unknown field", control.token, `{"run":"run-a","case":"L1-gl","phase":"begin","sql":"x"}`, http.StatusBadRequest},
		{"trailing data", control.token, begin + `{}`, http.StatusBadRequest},
		{"wrong run", control.token, `{"run":"run-b","case":"L1-gl","phase":"begin"}`, http.StatusConflict},
		{"unknown case", control.token, `{"run":"run-a","case":"L9-gl","phase":"begin"}`, http.StatusConflict},
		{"unlisted case", control.token, `{"run":"run-a","case":"L2-gl","phase":"begin"}`, http.StatusConflict},
		{"reordered", control.token, `{"run":"run-a","case":"L1-gl","phase":"checkpoint","stage":"cold"}`, http.StatusConflict},
	}
	for _, test := range cases {
		if status := control.send(t, test.token, test.body); status != test.status {
			t.Errorf("%s = %d, want %d", test.name, status, test.status)
		}
	}
	if status := control.send(t, control.token, begin); status != http.StatusNoContent {
		t.Fatalf("begin = %d, want 204", status)
	}
	for name, body := range map[string]string{
		"repeated":         begin,
		"concurrent case":  `{"run":"run-a","case":"L1-es","phase":"begin"}`,
		"skipped stage":    `{"run":"run-a","case":"L1-gl","phase":"checkpoint","stage":"refresh"}`,
		"premature finish": `{"run":"run-a","case":"L1-gl","phase":"finish"}`,
	} {
		if status := control.send(t, control.token, body); status != http.StatusConflict {
			t.Errorf("%s = %d, want 409", name, status)
		}
	}
	err := control.verify()
	if err == nil || strings.Contains(err.Error(), control.token) {
		t.Fatalf("verify = %v, want violations that never print the token", err)
	}
	if got := strings.Count(err.Error(), "\n") + 1; got != len(cases)+4+2 {
		t.Errorf("verify reported %d lines, want every rejection plus the unfinished cases:\n%v", got, err)
	}
}

func TestLocationExperienceBrowserControlRefusesFailureOutsideItsJourney(t *testing.T) {
	effects := &recordingEffects{}
	control := startTestControl(t, effects)
	es := control.journeys[1]
	for _, step := range es.steps()[:4] {
		if status := control.send(t, control.token, step.request("run-a", es.id)); status != http.StatusNoContent {
			t.Fatalf("%s = %d", step, status)
		}
	}
	if status := control.send(t, control.token, `{"run":"run-a","case":"L1-es","phase":"arm"}`); status != http.StatusConflict {
		t.Errorf("arm on a success-only journey = %d, want 409", status)
	}
	if err := control.verify(); err == nil {
		t.Error("verify accepted an unconsumed journey and a refused arm")
	}
}

func TestLocationExperienceBrowserControlDoesNotAdvanceOnAFailedEffect(t *testing.T) {
	effects := &recordingEffects{fail: "checkpoint cold"}
	control := startTestControl(t, effects)
	gl := control.journeys[0]
	steps := gl.steps()
	if status := control.send(t, control.token, steps[0].request("run-a", gl.id)); status != http.StatusNoContent {
		t.Fatalf("begin = %d", status)
	}
	if status := control.send(t, control.token, steps[1].request("run-a", gl.id)); status != http.StatusInternalServerError {
		t.Fatalf("failed checkpoint = %d, want 500", status)
	}
	if status := control.send(t, control.token, steps[2].request("run-a", gl.id)); status != http.StatusConflict {
		t.Errorf("next stage after a failed effect = %d, want 409", status)
	}
	if err := control.verify(); err == nil || !strings.Contains(err.Error(), "effect refused") {
		t.Errorf("verify = %v, want the failed effect", err)
	}
}
