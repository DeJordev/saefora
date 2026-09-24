//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastconfig "github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// solarInfoPath is the MeteoSIX solar endpoint path, used by the
// fixture-backed servers in this file to distinguish a solar request from a
// numeric one so each can respond appropriately.
const solarInfoPath = "/apiv5/getSolarInfo"

// emptySolarResponse is a structurally valid MeteoSIX solar response with no
// day data, used where a test only needs the atmospheric path exercised and
// the resulting solar reconciliation to be a harmless no-op.
const emptySolarResponse = `{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"days":[]}}]}`

func TestForecastIngestOneTarget(t *testing.T) {
	fixture := readIngestionFixture(t, "numeric-valid.json", "read numeric fixture")

	var requests atomic.Int32
	server := httptest.NewServer(numericFixtureHandler(func(request *http.Request) []byte {
		requests.Add(1)
		assertMonitoredVariablesRequested(t, request)
		return fixture
	}))
	defer server.Close()
	client := newFixtureMeteosixClient(t, server)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	retrievedAt := time.Date(2040, 9, 20, 7, 30, 0, 0, time.UTC)
	clearRawFixtureArtifacts(ctx, t, pool, modelRun, retrievedAt)

	registry, rawStore, valueStore, queries := forecastAdapters(pool)
	target := registerIngestionTarget(ctx, t, pool, registry, "ingest-one-target-v2", forecast.Point{Longitude: -8.61, Latitude: 43.31})
	t.Cleanup(func() { deleteRawFixtureArtifacts(pool, modelRun, retrievedAt) })

	ingest := newIngestionRun(client, rawStore, valueStore, func() time.Time { return retrievedAt })
	first := ingest.target(ctx, t, "first ingestion", target)
	second := ingest.target(ctx, t, "replayed ingestion", target)
	if first != second || first.BatchesFetched != 1 || first.RawArtifacts != 1 || first.NumericValues != 9 || first.SkyConditions != 1 {
		t.Fatalf("expected stable one-target result counts, got first=%+v second=%+v", first, second)
	}
	if requests.Load() != 2 {
		t.Fatalf("expected two provider requests, got %d", requests.Load())
	}

	assertReplayedArchive(ctx, t, queries, target.Revision)
	var rawCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt).Scan(&rawCount); err != nil {
		t.Fatalf("count raw artifacts: %v", err)
	}
	if rawCount != 2 {
		t.Fatalf("expected one diagnostic raw artifact per execution, got %d", rawCount)
	}
}

// assertMonitoredVariablesRequested requires request to ask for every
// monitored variable, in the client's order.
func assertMonitoredVariablesRequested(t *testing.T, request *http.Request) {
	t.Helper()
	if got := request.URL.Query().Get("variables"); got != strings.Join([]string{
		"temperature",
		"precipitation_amount",
		"wind",
		"relative_humidity",
		"cloud_area_fraction",
		"air_pressure_at_sea_level",
		"snow_level",
		"sky_state",
	}, ",") {
		t.Errorf("expected all monitored variables, got %q", got)
	}
}

// assertReplayedArchive requires the valid fixture's 9 values and 1 sky
// condition, with provenance, to survive a replay without duplication.
func assertReplayedArchive(ctx context.Context, t *testing.T, queries *generated.Queries, revision forecast.TargetRevisionID) {
	t.Helper()
	values, err := queries.ListForecastValuesForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list normalized values: %v", err)
	}
	if len(values) != 9 {
		t.Fatalf("expected 9 normalized values after replay, got %d", len(values))
	}
	for _, value := range values {
		if value.SourceField == "" || value.SourceVersion == "" {
			t.Fatalf("normalized value lost provenance: %+v", value)
		}
	}

	skyConditions, err := queries.ListForecastSkyConditionsForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list sky conditions: %v", err)
	}
	if len(skyConditions) != 1 {
		t.Fatalf("expected 1 sky condition after replay, got %d", len(skyConditions))
	}
	if skyConditions[0].SourceField != "sky_state" || skyConditions[0].SourceVersion != "meteosix_v5" {
		t.Fatalf("sky condition lost provenance: %+v", skyConditions[0])
	}
}

// newFixtureMeteosixClient builds a MeteoSIX client against server using the
// same non-secret placeholder credential every fixture-backed test in this
// file uses.
func newFixtureMeteosixClient(t *testing.T, server *httptest.Server) *meteosix.Client {
	t.Helper()

	client, err := meteosix.NewClient(
		server.URL+"/apiv5/getNumericForecastInfo",
		server.URL+"/apiv5/getSolarInfo",
		&http.Client{Transport: server.Client().Transport, Timeout: time.Second},
		forecastconfig.APIKey(strings.Join([]string{"example", "meteosix", "key"}, "-")),
	)
	if err != nil {
		t.Fatalf("construct MeteoSIX client: %v", err)
	}
	return client
}

// forecastAdapters builds the provider and persistence adapters and generated
// query set needed to run ingestion and inspect its results.
func forecastAdapters(pool *pgxpool.Pool) (*forecastpostgres.TargetRegistry, *forecastpostgres.RawResponseStore, *forecastpostgres.ValueStore, *generated.Queries) {
	return forecastpostgres.NewTargetRegistry(pool), forecastpostgres.NewRawResponseStore(pool), forecastpostgres.NewValueStore(pool), generated.New(pool)
}

// readIngestionFixture reads one of the MeteoSIX client's numeric fixtures.
func readIngestionFixture(t *testing.T, name, failure string) []byte {
	t.Helper()
	fixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/" + name)
	if err != nil {
		t.Fatalf("%s: %v", failure, err)
	}
	return fixture
}

// numericFixtureHandler answers every solar request with an empty solar
// response and every numeric request with numeric's body.
func numericFixtureHandler(numeric func(*http.Request) []byte) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == solarInfoPath {
			_, _ = writer.Write([]byte(emptySolarResponse))
			return
		}
		_, _ = writer.Write(numeric(request))
	}
}

// ingestionRun ingests targets through one client's providers and the given
// stores, failing the test on an ingestion error.
type ingestionRun struct {
	numeric    forecast.NumericProvider
	solar      forecast.SolarProvider
	rawStore   *forecastpostgres.RawResponseStore
	valueStore *forecastpostgres.ValueStore
	clock      forecast.Clock
}

func newIngestionRun(client *meteosix.Client, rawStore *forecastpostgres.RawResponseStore, valueStore *forecastpostgres.ValueStore, clock forecast.Clock) ingestionRun {
	return ingestionRun{numeric: meteosix.NewNumericProvider(client), solar: meteosix.NewSolarProvider(client), rawStore: rawStore, valueStore: valueStore, clock: clock}
}

func (r ingestionRun) target(ctx context.Context, t *testing.T, step string, target forecast.TargetReference) forecast.IngestTargetResult {
	t.Helper()
	result, err := ingestion.IngestTarget(ctx, target, r.numeric, r.solar, r.rawStore, r.valueStore, r.clock)
	if err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	return result
}

// registerIngestionTarget registers reference at point and removes it, its
// revision and every per-revision archive row when the test ends.
func registerIngestionTarget(ctx context.Context, t *testing.T, pool *pgxpool.Pool, registry *forecastpostgres.TargetRegistry, reference string, point forecast.Point) forecast.TargetReference {
	t.Helper()
	target, err := registry.Register(ctx, "forecast-ingestion-test", reference, point)
	if err != nil {
		t.Fatalf("register target %s: %v", reference, err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_values WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_sky_conditions WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_value_absences WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_solar_days WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, "forecast-ingestion-test", reference)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_revisions WHERE id = $1`, int64(target.Revision))
	})
	return target
}

func clearRawFixtureArtifacts(ctx context.Context, t *testing.T, pool *pgxpool.Pool, modelRun, retrievedAt time.Time) {
	t.Helper()
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt); err != nil {
		t.Fatalf("clear prior fixture artifacts: %v", err)
	}
}

func deleteRawFixtureArtifacts(pool *pgxpool.Pool, modelRun, retrievedAt time.Time) {
	_, _ = pool.Exec(context.Background(), `DELETE FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt)
}

// TestForecastIngestPartialPersistsAbsences proves absence
// persistence end to end: every explicit, known-cause gap in a partially
// valid response round-trips beside the values/sky conditions that did
// normalize, carries the response's own Model/Grid/ModelRun, and never
// mixes across two distinct target revisions ingesting the identical
// provider response.
func TestForecastIngestPartialPersistsAbsences(t *testing.T) {
	fixture := readIngestionFixture(t, "numeric-mixed.json", "read mixed numeric fixture")
	server := httptest.NewServer(numericFixtureHandler(func(*http.Request) []byte { return fixture }))
	defer server.Close()
	client := newFixtureMeteosixClient(t, server)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	registry, rawStore, valueStore, queries := forecastAdapters(pool)
	retrievedAt := time.Date(2040, 9, 20, 9, 0, 0, 0, time.UTC)
	ingest := newIngestionRun(client, rawStore, valueStore, func() time.Time { return retrievedAt })

	firstTarget := registerIngestionTarget(ctx, t, pool, registry, "ingest-partial-first", forecast.Point{Longitude: -8.63, Latitude: 43.33})
	secondTarget := registerIngestionTarget(ctx, t, pool, registry, "ingest-partial-second", forecast.Point{Longitude: -8.64, Latitude: 43.34})
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM forecast_raw_responses WHERE retrieved_at = $1`, retrievedAt)
	})

	firstResult := ingest.target(ctx, t, "ingest first target", firstTarget)
	if firstResult.Absences != 4 {
		t.Fatalf("expected 4 stored absences (temperature@01:00, wind@00:00, precipitation_amount, snow_level), got %d", firstResult.Absences)
	}
	if firstResult.NumericValues == 0 {
		t.Fatalf("expected the valid sibling values to still be stored, got 0")
	}
	ingest.target(ctx, t, "ingest second target", secondTarget)

	firstAbsences, err := queries.ListForecastValueAbsencesForTargetRevision(ctx, int64(firstTarget.Revision))
	if err != nil {
		t.Fatalf("list first target's absences: %v", err)
	}
	if len(firstAbsences) != 4 {
		t.Fatalf("expected exactly 4 archived absences for the first target, got %d", len(firstAbsences))
	}
	assertMixedFixtureAbsences(t, firstAbsences)

	secondAbsences, err := queries.ListForecastValueAbsencesForTargetRevision(ctx, int64(secondTarget.Revision))
	if err != nil {
		t.Fatalf("list second target's absences: %v", err)
	}
	if len(secondAbsences) != 4 {
		t.Fatalf("expected the second target's identical response to archive its own 4 absences, got %d", len(secondAbsences))
	}
	assertAbsencesScopedTo(t, "first", firstAbsences, firstTarget.Revision)
	assertAbsencesScopedTo(t, "second", secondAbsences, secondTarget.Revision)
}

// assertMixedFixtureAbsences requires every absence to carry the mixed
// fixture's run identity, and both a source-absent and a rejected cause.
func assertMixedFixtureAbsences(t *testing.T, absences []generated.ForecastValueAbsence) {
	t.Helper()
	seenCauses := map[string]bool{}
	for _, absence := range absences {
		if absence.Model != "WRF" || absence.Grid != "1km" {
			t.Fatalf("expected every absence to carry the response's WRF/1km identity, got %+v", absence)
		}
		if !absence.ModelRun.Time.Equal(time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("expected every absence to carry the confirmed model run, got %+v", absence)
		}
		seenCauses[absence.Cause] = true
	}
	if !seenCauses[string(forecast.CauseSourceAbsent)] || !seenCauses[string(forecast.CauseNormalizationRejected)] {
		t.Fatalf("expected both source_absent and normalization_rejected causes, got %+v", absences)
	}
}

func assertAbsencesScopedTo(t *testing.T, which string, absences []generated.ForecastValueAbsence, revision forecast.TargetRevisionID) {
	t.Helper()
	for _, absence := range absences {
		if absence.TargetRevisionID != int64(revision) {
			t.Fatalf("expected the %s target's absence to stay scoped to its own revision, got %+v", which, absence)
		}
	}
}

// TestForecastIngestCorrectionCountsChangedValue proves the "latest value
// wins" correction count: a second sync that changes an
// already-archived value at the same series identity reports exactly one
// correction, the archive holds the new value, and a third, identical
// replay of the second response reports zero further corrections.
func TestForecastIngestCorrectionCountsChangedValue(t *testing.T) {
	original := readIngestionFixture(t, "numeric-valid.json", "read numeric fixture")
	const originalLine = `{ "timeInstant": "2026-09-20T00:00:00+00:00", "modelRun": "2026-09-20T00:00:00+00:00", "value": 15 }`
	const correctedLine = `{ "timeInstant": "2026-09-20T00:00:00+00:00", "modelRun": "2026-09-20T00:00:00+00:00", "value": 21 }`
	if !strings.Contains(string(original), originalLine) {
		t.Fatalf("fixture no longer contains the expected temperature line")
	}
	corrected := []byte(strings.Replace(string(original), originalLine, correctedLine, 1))

	var requests atomic.Int32
	server := httptest.NewServer(numericFixtureHandler(func(*http.Request) []byte {
		if requests.Add(1) == 1 {
			return original
		}
		return corrected
	}))
	defer server.Close()
	client := newFixtureMeteosixClient(t, server)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	retrievedAt := time.Date(2040, 9, 20, 8, 0, 0, 0, time.UTC)
	clearRawFixtureArtifacts(ctx, t, pool, modelRun, retrievedAt)

	registry, rawStore, valueStore, queries := forecastAdapters(pool)
	target := registerIngestionTarget(ctx, t, pool, registry, "ingest-correction-v1", forecast.Point{Longitude: -8.62, Latitude: 43.32})
	t.Cleanup(func() { deleteRawFixtureArtifacts(pool, modelRun, retrievedAt) })
	ingest := newIngestionRun(client, rawStore, valueStore, func() time.Time { return retrievedAt })

	if first := ingest.target(ctx, t, "first ingestion", target); first.Corrections != 0 {
		t.Fatalf("expected 0 corrections on the first-ever ingestion, got %d", first.Corrections)
	}
	if second := ingest.target(ctx, t, "second (changed) ingestion", target); second.Corrections != 1 {
		t.Fatalf("expected exactly 1 correction for the changed value, got %d", second.Corrections)
	}

	values, err := queries.ListForecastValuesForTargetRevision(ctx, int64(target.Revision))
	if err != nil {
		t.Fatalf("list normalized values: %v", err)
	}
	assertCorrectedTemperature(t, values, modelRun)

	if third := ingest.target(ctx, t, "third (identical replay) ingestion", target); third.Corrections != 0 {
		t.Fatalf("expected 0 corrections for an identical replay of the corrected response, got %d", third.Corrections)
	}
}

// assertCorrectedTemperature requires the air temperature at validInstant to
// exist and hold the corrected value 21.
func assertCorrectedTemperature(t *testing.T, values []generated.ForecastValue, validInstant time.Time) {
	t.Helper()
	var foundCorrected bool
	for _, value := range values {
		if value.Variable == string(forecast.VariableAirTemperature) && value.ValidInstant.Time.Equal(validInstant) {
			if value.Value != 21 {
				t.Fatalf("expected the corrected value 21 to win, got %v", value.Value)
			}
			foundCorrected = true
		}
	}
	if !foundCorrected {
		t.Fatalf("expected the corrected temperature row to exist")
	}
}

// TestForecastIngestKeepsAtmosphericResultOnSolarFailure proves that a solar
// retrieval failure remains explicit without erasing the valid
// atmospheric run" acceptance criterion end to end: the numeric/sky-condition
// archive is written and readable even though the solar request itself
// fails, and the failure surfaces on IngestTargetResult.Solar.Err rather
// than as IngestTarget's own returned error.
func TestForecastIngestKeepsAtmosphericResultOnSolarFailure(t *testing.T) {
	fixture := readIngestionFixture(t, "numeric-valid.json", "read numeric fixture")

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == solarInfoPath {
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(fixture)
	}))
	defer server.Close()
	client := newFixtureMeteosixClient(t, server)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	registry, rawStore, valueStore, queries := forecastAdapters(pool)
	target := registerIngestionTarget(ctx, t, pool, registry, "ingest-solar-failure", forecast.Point{Longitude: -8.65, Latitude: 43.35})
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM forecast_raw_responses WHERE model_run = $1`, time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC))
	})
	ingest := newIngestionRun(client, rawStore, valueStore, func() time.Time { return time.Date(2040, 9, 20, 10, 0, 0, 0, time.UTC) })

	result := ingest.target(ctx, t, "expected the atmospheric pass to still succeed despite the solar failure, got", target)
	if result.NumericValues != 9 || result.SkyConditions != 1 {
		t.Fatalf("expected the full atmospheric result, got %+v", result)
	}
	if result.Solar.Err == nil {
		t.Fatal("expected the solar failure to be recorded on the result")
	}

	values, err := queries.ListForecastValuesForTargetRevision(ctx, int64(target.Revision))
	if err != nil {
		t.Fatalf("list normalized values: %v", err)
	}
	if len(values) != 9 {
		t.Fatalf("expected the 9 atmospheric values to be persisted despite the solar failure, got %d", len(values))
	}
}
