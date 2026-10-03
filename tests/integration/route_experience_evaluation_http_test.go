//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
)

func TestRouteExperienceEvaluation_ServesRealArchiveOutcomesOverHTTP(t *testing.T) {
	f := newStagingFixture(t)
	routeID, targets := f.publishEvaluatedRoute(t, 0, 180)
	long, _ := f.publishEvaluatedRoute(t, 1, 781)
	first := promoteEvaluationRun(t, f.pool, 5, targets...)
	consultedAt := first
	var logs bytes.Buffer
	api := evaluationAPI(t, f, &consultedAt, signingKey(t), &logs)

	var tokens []string
	for _, tc := range []realOutcome{
		{"whole horizon", "ready", "", first, true},
		{"horizon shorter than the route", "insufficient_horizon", "horizon_shorter_than_duration", first.Add(4 * time.Hour), false},
		{"after the horizon", "no_forecast", "no_horizon", first.Add(6 * time.Hour), false},
	} {
		consultedAt = tc.at
		tokens = append(tokens, assertRealOutcome(t, api, tc, routeID, targets))
	}
	if tokens[0] != tokens[1] || tokens[1] != tokens[2] {
		t.Errorf("tokens %v changed with the forecast consulted, want one per publication", tokens)
	}

	assertUnsupportedRealDuration(t, api, long)
	if logs.Len() != 0 {
		t.Errorf("successful evaluations logged %q", logs.String())
	}
}

// realOutcome is the meteorological outcome expected at one consultation.
type realOutcome struct {
	name, status, reason string
	at                   time.Time
	candidates           bool
}

// assertRealOutcome checks routeID's evaluation for want and returns its
// publication token.
func assertRealOutcome(t *testing.T, api http.Handler, want realOutcome, routeID uuid.UUID, targets []forecast.TargetRevisionID) string {
	t.Helper()
	code, body, raw := getEvaluation(t, api, routeID)
	evaluation, _ := body["evaluation"].(map[string]any)
	if code != http.StatusOK || evaluation["status"] != want.status || (want.reason != "" && evaluation["reason"] != want.reason) {
		t.Fatalf("%s: %d %s, want %s %s", want.name, code, raw, want.status, want.reason)
	}
	assertEvaluatedRealRoute(t, want.name, body, routeID, 3)
	if candidates, _ := evaluation["candidates"].([]any); (len(candidates) > 0) != want.candidates {
		t.Errorf("%s: candidates %v, want present %v", want.name, candidates, want.candidates)
	}
	assertNoEvaluationPrivateData(t, want.name, raw, routeID, targets)
	return body["publicationToken"].(string)
}

func assertUnsupportedRealDuration(t *testing.T, api http.Handler, long uuid.UUID) {
	t.Helper()
	code, body, raw := getEvaluation(t, api, long)
	evaluation, _ := body["evaluation"].(map[string]any)
	route, _ := body["route"].(map[string]any)
	if code != http.StatusOK || evaluation["status"] != "unsupported_duration" || body["evaluationDurationHours"] != 14.0 || route["intendedDurationMinutes"] != 781.0 {
		t.Errorf("long route: %d %s, want unsupported 14 h with 781 min unchanged", code, raw)
	}
}

func TestRouteExperienceEvaluation_HidesUnavailableRoutesOverHTTP(t *testing.T) {
	f := newStagingFixture(t)
	routeID, targets := f.publishEvaluatedRoute(t, 2, 180)
	first := promoteEvaluationRun(t, f.pool, 5, targets...)
	var logs bytes.Buffer
	api := evaluationAPI(t, f, &first, signingKey(t), &logs)

	if code, _, raw := getEvaluation(t, api, uuid.New()); code != http.StatusNotFound || raw != notFoundBody {
		t.Errorf("absent route: %d %s, want the shared 404", code, raw)
	}
	if code, _, raw := getEvaluation(t, api, routeID); code != http.StatusOK {
		t.Fatalf("published route: %d %s, want 200", code, raw)
	}
	if _, err := f.publisher(time.Now()).Withdraw(context.Background(), withdrawal(routeID, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if code, _, raw := getEvaluation(t, api, routeID); code != http.StatusNotFound || raw != notFoundBody {
		t.Errorf("withdrawn route: %d %s, want the shared 404", code, raw)
	}
	if logs.Len() != 0 {
		t.Errorf("unavailable routes logged %q", logs.String())
	}
}

// assertEvaluatedRealRoute checks that body pairs routeID's public detail
// with the owned run's evaluation of its points in editorial order.
func assertEvaluatedRealRoute(t *testing.T, name string, body map[string]any, routeID uuid.UUID, points int) {
	t.Helper()
	route, _ := body["route"].(map[string]any)
	evaluation, _ := body["evaluation"].(map[string]any)
	run, _ := evaluation["forecast"].(map[string]any)
	evaluated, _ := evaluation["points"].([]any)
	if route["id"] != routeID.String() || body["evaluationDurationHours"] != 3.0 || run["referenceTime"] != evaluationRun.Format(time.RFC3339) || len(evaluated) != points {
		t.Fatalf("%s: route %v, hours %v, run %v, %d points; want the owned run over %d points", name, route["id"], body["evaluationDurationHours"], run, len(evaluated), points)
	}
	for i, point := range evaluated {
		if order := point.(map[string]any)["order"]; order != float64(i+1) {
			t.Errorf("%s: point %d has order %v", name, i, order)
		}
	}
}

// assertNoEvaluationPrivateData checks a public body for the fixture's
// private editorial values and every server-only identifier.
func assertNoEvaluationPrivateData(t *testing.T, name, body string, routeID uuid.UUID, targets []forecast.TargetRevisionID) {
	t.Helper()
	private := []string{reviewSecret, "<gpx", "editora", "route/" + routeID.String(), "permission", "targetRevision", "revisionId"}
	for _, target := range targets {
		private = append(private, `":`+strconv.FormatInt(int64(target), 10)+`,`)
	}
	for _, value := range private {
		if strings.Contains(body, value) {
			t.Errorf("%s: public body exposes %q: %s", name, value, body)
		}
	}
}

func signingKey(t *testing.T) [32]byte {
	t.Helper()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatalf("generate signing key: %v", err)
	}
	return key
}
