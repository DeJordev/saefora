//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

// replaceablePublication is a published route whose point correction is
// already approved and staged, so a race only has to promote it.
type replaceablePublication struct {
	routeID       uuid.UUID
	first, second []forecast.TargetRevisionID
}

// publishReplaceableRoute publishes slot's route at vertices 0-2 and stages
// revision 2 at vertices 1-3.
func (f stagingFixture) publishReplaceableRoute(t *testing.T, slot int) replaceablePublication {
	t.Helper()
	routeID, first := f.publishEvaluatedRoute(t, slot, 180)
	derivePointCorrection(t, f, routeID)
	return replaceablePublication{routeID: routeID, first: first, second: stagedTargetIDs(f.stage(t, routeID, 2))}
}

// replaceWith commits revision number of routeID over the one before it.
func (f stagingFixture) replaceWith(t *testing.T, routeID uuid.UUID, number int) {
	t.Helper()
	observed := publication.RouteState{PublicRevision: number - 1}
	if _, err := f.publisher(time.Now()).Promote(context.Background(), replacement(routeID, number, observed)); err != nil {
		t.Fatalf("replace with revision %d: %v", number, err)
	}
}

// uniqueTargets returns every target of the given lists once, in order.
func uniqueTargets(lists ...[]forecast.TargetRevisionID) []forecast.TargetRevisionID {
	var unique []forecast.TargetRevisionID
	for _, list := range lists {
		for _, target := range list {
			if !slices.Contains(unique, target) {
				unique = append(unique, target)
			}
		}
	}
	return unique
}

func TestRouteExperienceEvaluationRaces_RetriesOnceAfterARealReplacement(t *testing.T) {
	f := newStagingFixture(t)
	route := f.publishReplaceableRoute(t, 4)
	start := promoteEvaluationRun(t, f.pool, 5, uniqueTargets(route.first, route.second)...)
	stages := &evaluationStages{}
	var logs bytes.Buffer
	api := stagedEvaluationAPI(t, f.pool, start, nil, stages, &logs)
	_, before, _ := getEvaluation(t, api, route.routeID)

	stages.evaluations = nil
	stages.beforeEvaluate = func(_ context.Context, call int) {
		if call == 1 {
			f.replaceWith(t, route.routeID, 2)
		}
	}
	code, body, raw := getEvaluation(t, api, route.routeID)
	if code != http.StatusOK || body["publicationToken"] == before["publicationToken"] {
		t.Fatalf("after replacement: %d %s, want 200 with a token other than %v", code, raw, before["publicationToken"])
	}
	assertEvaluatedRealRoute(t, "replacement", body, route.routeID, 3)
	assertPairsVertices(t, body, 4, 1, 2, 3)
	calls := stages.evaluations
	if len(calls) != 2 || !slices.Equal(hikingTargets(route.second), calls[1].targets) {
		t.Fatalf("evaluations %+v, want the retry over revision 2's targets %v", calls, route.second)
	}
	if !calls[0].deadline.Equal(calls[1].deadline) || !calls[0].consultedAt.Equal(calls[1].consultedAt) || calls[1].consultedAt != start {
		t.Errorf("retry deadline/instant %v/%v, want the first attempt's %v/%v", calls[1].deadline, calls[1].consultedAt, calls[0].deadline, calls[0].consultedAt)
	}
	if logs.Len() != 0 {
		t.Errorf("a successful retry logged %q", logs.String())
	}
}

// assertPairsVertices requires the route's points and every evaluated point
// to lie at the given vertices of slot's track, in order.
func assertPairsVertices(t *testing.T, body map[string]any, slot int, vertices ...int) {
	t.Helper()
	routePoints := body["route"].(map[string]any)["evaluationPoints"].([]any)
	evaluated := body["evaluation"].(map[string]any)["points"].([]any)
	for i, vertex := range vertices {
		want := 42.55 + 0.02*float64(slot) + 0.0005*float64(vertex)
		got := routePoints[i].(map[string]any)["latitude"].(float64)
		forecastAt := evaluated[i].(map[string]any)["forecastCoordinate"].(map[string]any)["latitude"].(float64)
		if math.Abs(got-want) > 1e-7 || math.Abs(forecastAt-want) > 1e-7 {
			t.Errorf("point %d at %v evaluated at %v, want vertex %d at %v", i+1, got, forecastAt, vertex, want)
		}
	}
}

func hikingTargets(targets []forecast.TargetRevisionID) []hiking.TargetRevisionID {
	converted := make([]hiking.TargetRevisionID, len(targets))
	for i, target := range targets {
		converted[i] = hiking.TargetRevisionID(target)
	}
	return converted
}

func TestRouteExperienceEvaluationRaces_AnswersUnavailableAfterASecondReplacement(t *testing.T) {
	f := newStagingFixture(t)
	route := f.publishReplaceableRoute(t, 5)
	points := []drafts.PointSelection{{GPXIndex: 0}, {GPXIndex: 2}, {GPXIndex: 4}}
	f.editDraft(t, route.routeID, 2, drafts.EditInput{Points: &points})
	f.approve(t, route.routeID, 3)
	f.stage(t, route.routeID, 3)
	stages := &evaluationStages{beforeEvaluate: func(_ context.Context, call int) { f.replaceWith(t, route.routeID, call+1) }}
	var logs bytes.Buffer
	api := stagedEvaluationAPI(t, f.pool, time.Now(), nil, stages, &logs)

	code, _, raw := getEvaluation(t, api, route.routeID)
	if code != http.StatusServiceUnavailable || raw != "{\"status\":\"unavailable\"}\n" || len(stages.evaluations) != 2 {
		t.Errorf("second replacement: %d %q after %d evaluations, want the 503 after two", code, raw, len(stages.evaluations))
	}
	if lines := strings.Count(logs.String(), "\n"); lines != 1 || strings.Contains(logs.String(), route.routeID.String()) {
		t.Errorf("logs %q, want one line without the route", logs.String())
	}
}

func TestRouteExperienceEvaluationRaces_UnavailabilityBeforeTheFinalCheckWins(t *testing.T) {
	f := newStagingFixture(t)
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	expiring := f.publishExpiringRoute(t, 6, 180, expires)
	expiringLong := f.publishExpiringRoute(t, 7, 781, expires)
	var targets []forecast.TargetRevisionID
	withdrawn := map[string]uuid.UUID{}
	for i, status := range []string{"ready", "no_forecast", "temporary_failure", "unsupported_duration"} {
		minutes := 180
		if status == "unsupported_duration" {
			minutes = 781
		}
		routeID, staged := f.publishEvaluatedRoute(t, 8+i, minutes)
		withdrawn[status], targets = routeID, append(targets, staged...)
	}
	start := promoteEvaluationRun(t, f.pool, 5, append(targets, expiring.targets...)...)

	for status, routeID := range withdrawn {
		f.assertUnavailableAtFinalCheck(t, "withdrawn "+status, routeID, start, status, nil, func() {
			if _, err := f.publisher(time.Now()).Withdraw(context.Background(), withdrawal(routeID, 1)); err != nil {
				t.Fatalf("withdraw: %v", err)
			}
		})
	}
	for _, status := range []string{"ready", "no_forecast", "temporary_failure", "unsupported_duration"} {
		route := expiring
		if status == "unsupported_duration" {
			route = expiringLong
		}
		eligibleAt := expires.Add(-time.Microsecond)
		f.assertUnavailableAtFinalCheck(t, "expired "+status, route.routeID, start, status, &eligibleAt, func() { eligibleAt = expires })
	}
}

// assertUnavailableAtFinalCheck evaluates routeID into status, makes it
// unavailable just before the final check and requires the shared 404.
func (f stagingFixture) assertUnavailableAtFinalCheck(t *testing.T, name string, routeID uuid.UUID, start time.Time, status string, eligibleAt *time.Time, unpublish func()) {
	t.Helper()
	stages := &evaluationStages{beforeCheck: func(context.Context, int) { unpublish() }}
	consultedAt := start
	switch status {
	case "no_forecast":
		consultedAt = start.Add(6 * time.Hour)
	case "temporary_failure":
		stages.evaluatorFault = errors.New("forecast outage")
	}
	var logs bytes.Buffer
	api := stagedEvaluationAPI(t, f.pool, consultedAt, eligibleAt, stages, &logs)
	code, _, raw := getEvaluation(t, api, routeID)
	if code != http.StatusNotFound || raw != notFoundBody || stages.checks != 1 {
		t.Errorf("%s: %d %s after %d checks, want the shared 404 after one", name, code, raw, stages.checks)
	}
	if status != "unsupported_duration" && len(stages.evaluations) != 1 {
		t.Errorf("%s: %d forecast evaluations, want one", name, len(stages.evaluations))
	}
	if logs.Len() != 0 {
		t.Errorf("%s: logged %q", name, logs.String())
	}
}

// expiringRoute is a published route whose permission expires at a known
// instant.
type expiringRoute struct {
	routeID uuid.UUID
	targets []forecast.TargetRevisionID
}

func (f stagingFixture) publishExpiringRoute(t *testing.T, slot, minutes int, expires time.Time) expiringRoute {
	t.Helper()
	imported := f.importReady(t, evaluationTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	f.editDraft(t, imported.RouteID, 1, drafts.EditInput{IntendedDurationMinutes: drafts.Set(minutes), PermissionExpiresAt: drafts.Set(expires)})
	f.approve(t, imported.RouteID, 1)
	staged := f.stage(t, imported.RouteID, 1)
	if _, err := f.publisher(time.Now()).Promote(context.Background(), promotion(imported.RouteID, 1, "editora")); err != nil {
		t.Fatalf("publish revision 1: %v", err)
	}
	return expiringRoute{routeID: imported.RouteID, targets: stagedTargetIDs(staged)}
}

func TestRouteExperienceEvaluationRaces_FailsClosedWhenTheRetryCannotBeVerified(t *testing.T) {
	f := newStagingFixture(t)
	brokenInput := f.publishReplaceableRoute(t, 12)
	brokenCheck := f.publishReplaceableRoute(t, 13)
	for name, tc := range map[string]struct {
		route  replaceablePublication
		stages *evaluationStages
	}{
		"retry input": {brokenInput, &evaluationStages{beforeEvaluate: func(_ context.Context, call int) {
			if call == 1 {
				f.replaceWith(t, brokenInput.routeID, 2)
				mustExec(t, f.pool, `DELETE FROM route_target_references WHERE route_revision_id = $1 AND ordinal = 1`, int64(publicRevisionID(t, f.pool, brokenInput.routeID)))
			}
		}}},
		"retry check": {brokenCheck, &evaluationStages{
			beforeEvaluate: func(_ context.Context, call int) {
				if call == 1 {
					f.replaceWith(t, brokenCheck.routeID, 2)
				}
			},
			checkFault: func(call int) error {
				if call == 2 {
					return errors.New("publication check outage")
				}
				return nil
			},
		}},
	} {
		var logs bytes.Buffer
		api := stagedEvaluationAPI(t, f.pool, time.Now(), nil, tc.stages, &logs)
		code, _, raw := getEvaluation(t, api, tc.route.routeID)
		if code != http.StatusInternalServerError || strings.Contains(raw, tc.route.routeID.String()) {
			t.Errorf("%s: %d %s, want the generic 500 without route data", name, code, raw)
		}
		if lines := strings.Count(logs.String(), "\n"); lines != 1 || strings.Contains(logs.String(), tc.route.routeID.String()) {
			t.Errorf("%s: logs %q, want one line without the route", name, logs.String())
		}
	}
}
