//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience/evaluate"
	evaluationapi "github.com/DeJordev/saefora/internal/routeexperience/publicapi"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

// evaluationRun is the WRF 1 km run instant the route evaluation proofs own,
// far from real runs and from the hiking proofs' 2099 run.
var evaluationRun = time.Date(2098, 6, 1, 0, 0, 0, 0, time.UTC)

// evaluationTrackGPX returns a five-vertex track of slot, apart from the
// tracks of every other integration test.
func evaluationTrackGPX(slot int) []byte {
	lat, lon := 42.55+0.02*float64(slot), -7.60
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="route-evaluation"><trk><trkseg>`)
	for i := range 5 {
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>%d</ele></trkpt>`, lat+0.0005*float64(i), lon-0.0005*float64(i), 400+10*i)
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	return []byte(b.String())
}

// publishEvaluatedRoute publishes slot's track with intended duration minutes
// and returns its route id and staged targets in editorial order. Its route
// and forecast references are removed on cleanup.
func (f stagingFixture) publishEvaluatedRoute(t *testing.T, slot, minutes int) (uuid.UUID, []forecast.TargetRevisionID) {
	t.Helper()
	imported := f.importReady(t, evaluationTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	f.editDraft(t, imported.RouteID, 1, drafts.EditInput{IntendedDurationMinutes: drafts.Set(minutes)})
	f.approve(t, imported.RouteID, 1)
	staged := f.stage(t, imported.RouteID, 1)
	if _, err := f.publisher(time.Now()).Promote(context.Background(), promotion(imported.RouteID, 1, "editora")); err != nil {
		t.Fatalf("publish revision 1: %v", err)
	}
	return imported.RouteID, stagedTargetIDs(staged)
}

// promoteEvaluationRun promotes evaluationRun over targets with hourly
// temperature, wind and precipitation at each target's own point from
// evaluationRun+10h for the given hours. It returns the first valid instant.
// Cleanup restores the previously promoted run and removes only owned rows,
// before the route cleanups remove the targets.
func promoteEvaluationRun(t *testing.T, pool *pgxpool.Pool, hours int, targets ...forecast.TargetRevisionID) time.Time {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	first := evaluationRun.Add(10 * time.Hour)
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM forecast_runs WHERE model='WRF' AND grid='1km' AND model_run=$1`, evaluationRun).Scan(&count); err != nil || count != 0 {
		t.Fatalf("evaluation run is unavailable: count=%d error=%v", count, err)
	}
	previous := promotedRunID(t, ctx, pool)
	var runID forecast.RunID
	t.Cleanup(func() { cleanupHikingRun(t, pool, previous, runID, nil, nil) })
	t.Cleanup(func() { deleteEvaluationValues(t, pool, targets) })
	for _, target := range targets {
		seedEvaluationValues(t, ctx, pool, target, first, hours)
	}
	runs := forecastpostgres.NewRunStore(pool)
	passID, storedRunID, err := runs.BeginPass(ctx, "WRF", "1km", evaluationRun, targets)
	if err != nil {
		t.Fatalf("begin pass: %v", err)
	}
	runID = storedRunID
	for _, target := range targets {
		if err := runs.RecordAttempt(ctx, passID, target, true); err != nil {
			t.Fatalf("record attempt: %v", err)
		}
	}
	if promoted, err := runs.PromotePass(ctx, passID); err != nil || !promoted {
		t.Fatalf("promotion=%v error=%v", promoted, err)
	}
	return first
}

func seedEvaluationValues(t *testing.T, ctx context.Context, pool *pgxpool.Pool, target forecast.TargetRevisionID, first time.Time, hours int) {
	t.Helper()
	var point forecast.Point
	if err := pool.QueryRow(ctx, `SELECT latitude, longitude FROM forecast_target_revisions WHERE id=$1`, int64(target)).Scan(&point.Latitude, &point.Longitude); err != nil {
		t.Fatalf("read target point: %v", err)
	}
	values := forecastpostgres.NewValueStore(pool)
	for hour := range hours + 1 {
		instant := first.Add(time.Duration(hour) * time.Hour)
		for _, item := range []struct {
			variable forecast.CanonicalVariable
			unit     forecast.Unit
			value    float64
		}{
			{forecast.VariableAirTemperature, forecast.UnitDegreesCelsius, 12},
			{forecast.VariableWindSpeed, forecast.UnitMetresPerSecond, 2},
			{forecast.VariableHourlyPrecipitation, forecast.UnitMillimetres, 0},
		} {
			_, err := values.StoreValue(ctx, target, forecast.NumericValue{Model: "WRF", Grid: "1km", ModelRun: evaluationRun,
				ValidInstant: instant, Variable: item.variable, Unit: item.unit, Value: item.value,
				RequestedPoint: point, EffectivePoint: point, Provenance: forecast.Provenance{SourceField: string(item.variable), SourceVersion: "v5"}})
			if err != nil {
				t.Fatalf("store value: %v", err)
			}
		}
	}
}

func deleteEvaluationValues(t *testing.T, pool *pgxpool.Pool, targets []forecast.TargetRevisionID) {
	t.Helper()
	for _, target := range targets {
		mustExec(t, pool, `DELETE FROM forecast_values WHERE target_revision_id=$1 AND model_run=$2`, int64(target), evaluationRun)
	}
}

// evaluationAPI serves the generated API with route evaluation composed as in
// production over f's database: real route publication reads and the real
// WRF 1 km archive. Only the consultation instant is pinned, to *consultedAt.
func evaluationAPI(t *testing.T, f stagingFixture, consultedAt *time.Time, key [publicationtoken.KeySize]byte, logs *bytes.Buffer) http.Handler {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(logs, nil))
	handler := evaluationOperations(f, func() time.Time { return *consultedAt }, key, logger)
	server, err := httpserver.New("", handler, logger)
	if err != nil {
		t.Fatalf("create API server: %v", err)
	}
	return server.Handler
}

// evaluationOperations composes the API operations with route evaluation as
// production does over f's database, consulting the forecast at clock.
func evaluationOperations(f stagingFixture, clock func() time.Time, key [publicationtoken.KeySize]byte, logger *slog.Logger) api.StrictServerInterface {
	series := forecastpostgres.NewSeriesReader(f.pool)
	evaluator := func(ctx context.Context, request hiking.Request, at func() time.Time) (hiking.Result, error) {
		return targeteval.Evaluate(ctx, request, series, at)
	}
	evaluations := evaluate.NewUseCase(publicroute.NewEvaluationUseCase(f.store, time.Now), evaluator, clock)
	return app.NewHandlerWithEvaluation(alwaysReady{}, publicroute.NewUseCase(f.store, time.Now), publicroute.NewListUseCase(f.store, time.Now),
		evaluationapi.NewHandler(evaluations, publicationtoken.NewSigner(key), logger))
}

var evaluationContract = func() routers.Router {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	document, err := loader.LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		panic(err)
	}
	router, err := legacy.NewRouter(document)
	if err != nil {
		panic(err)
	}
	return router
}()

// getEvaluation requests routeID's evaluation and checks the delivered
// response against the source contract's schema for its status.
func getEvaluation(t *testing.T, api http.Handler, routeID uuid.UUID) (int, map[string]any, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+routeID.String()+"/evaluation", nil)
	recorder := httptest.NewRecorder()
	api.ServeHTTP(recorder, request)
	header := recorder.Header()
	validateEvaluationResponse(t, request, recorder.Code, header, recorder.Body.Bytes())
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return recorder.Code, body, recorder.Body.String()
}

func validateEvaluationResponse(t *testing.T, request *http.Request, status int, header http.Header, body []byte) {
	t.Helper()
	if got := header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	route, params, err := evaluationContract.FindRoute(request)
	if err != nil {
		t.Fatalf("find contract route: %v", err)
	}
	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: request, PathParams: params, Route: route},
		Status:                 status,
		Header:                 header,
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	}
	input.SetBodyBytes(body)
	if err := openapi3filter.ValidateResponse(context.Background(), input); err != nil {
		t.Fatalf("delivered %d response violates the contract: %v\n%s", status, err, body)
	}
}
