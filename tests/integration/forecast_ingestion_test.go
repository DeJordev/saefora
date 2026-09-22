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
	fixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/numeric-valid.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == solarInfoPath {
			_, _ = writer.Write([]byte(emptySolarResponse))
			return
		}
		requests.Add(1)
		query := request.URL.Query()
		if got := query.Get("variables"); got != strings.Join([]string{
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
		_, _ = writer.Write(fixture)
	}))
	defer server.Close()

	client, err := meteosix.NewClient(
		server.URL+"/apiv5/getNumericForecastInfo",
		server.URL+"/apiv5/getSolarInfo",
		&http.Client{Transport: server.Client().Transport, Timeout: time.Second},
		forecastconfig.APIKey(strings.Join([]string{"example", "meteosix", "key"}, "-")),
	)
	if err != nil {
		t.Fatalf("construct MeteoSIX client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	retrievedAt := time.Date(2040, 9, 20, 7, 30, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt); err != nil {
		t.Fatalf("clear prior fixture artifacts: %v", err)
	}

	registry := forecastpostgres.NewTargetRegistry(pool)
	rawStore := forecastpostgres.NewRawResponseStore(pool)
	valueStore := forecastpostgres.NewValueStore(pool)
	queries := generated.New(pool)
	point := forecast.Point{Longitude: -8.61, Latitude: 43.31}
	reference := "ingest-one-target-v2"
	target, err := registry.Register(ctx, "forecast-ingestion-test", reference, point)
	if err != nil {
		t.Fatalf("register target: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_values WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_sky_conditions WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_solar_days WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, "forecast-ingestion-test", reference)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_revisions WHERE id = $1`, int64(target.Revision))
	})

	provider := meteosix.NewNumericProvider(client)
	solarProvider := meteosix.NewSolarProvider(client)
	clock := func() time.Time { return retrievedAt }
	first, err := ingestion.IngestTarget(ctx, target, provider, solarProvider, rawStore, valueStore, clock)
	if err != nil {
		t.Fatalf("first ingestion: %v", err)
	}
	second, err := ingestion.IngestTarget(ctx, target, provider, solarProvider, rawStore, valueStore, clock)
	if err != nil {
		t.Fatalf("replayed ingestion: %v", err)
	}

	if first != second || first.BatchesFetched != 1 || first.RawArtifacts != 1 || first.NumericValues != 9 || first.SkyConditions != 1 {
		t.Fatalf("expected stable one-target result counts, got first=%+v second=%+v", first, second)
	}
	if requests.Load() != 2 {
		t.Fatalf("expected two provider requests, got %d", requests.Load())
	}

	values, err := queries.ListForecastValuesForTargetRevision(ctx, int64(target.Revision))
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

	skyConditions, err := queries.ListForecastSkyConditionsForTargetRevision(ctx, int64(target.Revision))
	if err != nil {
		t.Fatalf("list sky conditions: %v", err)
	}
	if len(skyConditions) != 1 {
		t.Fatalf("expected 1 sky condition after replay, got %d", len(skyConditions))
	}
	if skyConditions[0].SourceField != "sky_state" || skyConditions[0].SourceVersion != "meteosix_v5" {
		t.Fatalf("sky condition lost provenance: %+v", skyConditions[0])
	}

	var rawCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt).Scan(&rawCount); err != nil {
		t.Fatalf("count raw artifacts: %v", err)
	}
	if rawCount != 2 {
		t.Fatalf("expected one diagnostic raw artifact per execution, got %d", rawCount)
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

// forecastAdapters builds the concrete FC-13/14 adapters and the generated
// query set a test needs to run ingestion and inspect its results.
func forecastAdapters(pool *pgxpool.Pool) (*forecastpostgres.TargetRegistry, *forecastpostgres.RawResponseStore, *forecastpostgres.ValueStore, *generated.Queries) {
	return forecastpostgres.NewTargetRegistry(pool), forecastpostgres.NewRawResponseStore(pool), forecastpostgres.NewValueStore(pool), generated.New(pool)
}

// TestForecastIngestPartialPersistsAbsences proves FC-16's absence
// persistence end to end: every explicit, known-cause gap in a partially
// valid response round-trips beside the values/sky conditions that did
// normalize, carries the response's own Model/Grid/ModelRun, and never
// mixes across two distinct target revisions ingesting the identical
// provider response.
func TestForecastIngestPartialPersistsAbsences(t *testing.T) {
	fixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/numeric-mixed.json")
	if err != nil {
		t.Fatalf("read mixed numeric fixture: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == solarInfoPath {
			_, _ = writer.Write([]byte(emptySolarResponse))
			return
		}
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
	provider := meteosix.NewNumericProvider(client)
	solarProvider := meteosix.NewSolarProvider(client)
	retrievedAt := time.Date(2040, 9, 20, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return retrievedAt }

	registerTarget := func(reference string, point forecast.Point) forecast.TargetReference {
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

	firstTarget := registerTarget("ingest-partial-first", forecast.Point{Longitude: -8.63, Latitude: 43.33})
	secondTarget := registerTarget("ingest-partial-second", forecast.Point{Longitude: -8.64, Latitude: 43.34})
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM forecast_raw_responses WHERE retrieved_at = $1`, retrievedAt)
	})

	firstResult, err := ingestion.IngestTarget(ctx, firstTarget, provider, solarProvider, rawStore, valueStore, clock)
	if err != nil {
		t.Fatalf("ingest first target: %v", err)
	}
	if firstResult.Absences != 4 {
		t.Fatalf("expected 4 stored absences (temperature@01:00, wind@00:00, precipitation_amount, snow_level), got %d", firstResult.Absences)
	}
	if firstResult.NumericValues == 0 {
		t.Fatalf("expected the valid sibling values to still be stored, got 0")
	}

	if _, err := ingestion.IngestTarget(ctx, secondTarget, provider, solarProvider, rawStore, valueStore, clock); err != nil {
		t.Fatalf("ingest second target: %v", err)
	}

	firstAbsences, err := queries.ListForecastValueAbsencesForTargetRevision(ctx, int64(firstTarget.Revision))
	if err != nil {
		t.Fatalf("list first target's absences: %v", err)
	}
	if len(firstAbsences) != 4 {
		t.Fatalf("expected exactly 4 archived absences for the first target, got %d", len(firstAbsences))
	}
	seenCauses := map[string]bool{}
	for _, absence := range firstAbsences {
		if absence.Model != "WRF" || absence.Grid != "1km" {
			t.Fatalf("expected every absence to carry the response's WRF/1km identity, got %+v", absence)
		}
		if !absence.ModelRun.Time.Equal(time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("expected every absence to carry the confirmed model run, got %+v", absence)
		}
		seenCauses[absence.Cause] = true
	}
	if !seenCauses[string(forecast.CauseSourceAbsent)] || !seenCauses[string(forecast.CauseNormalizationRejected)] {
		t.Fatalf("expected both source_absent and normalization_rejected causes, got %+v", firstAbsences)
	}

	secondAbsences, err := queries.ListForecastValueAbsencesForTargetRevision(ctx, int64(secondTarget.Revision))
	if err != nil {
		t.Fatalf("list second target's absences: %v", err)
	}
	if len(secondAbsences) != 4 {
		t.Fatalf("expected the second target's identical response to archive its own 4 absences, got %d", len(secondAbsences))
	}
	for _, absence := range firstAbsences {
		if absence.TargetRevisionID != int64(firstTarget.Revision) {
			t.Fatalf("expected the first target's absence to stay scoped to its own revision, got %+v", absence)
		}
	}
	for _, absence := range secondAbsences {
		if absence.TargetRevisionID != int64(secondTarget.Revision) {
			t.Fatalf("expected the second target's absence to stay scoped to its own revision, got %+v", absence)
		}
	}
}

// TestForecastIngestCorrectionCountsChangedValue proves ADR 0036's "latest
// value wins" correction count: a second sync that changes an
// already-archived value at the same series identity reports exactly one
// correction, the archive holds the new value, and a third, identical
// replay of the second response reports zero further corrections.
func TestForecastIngestCorrectionCountsChangedValue(t *testing.T) {
	original, err := os.ReadFile("../../internal/forecast/meteosix/testdata/numeric-valid.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}
	const originalLine = `{ "timeInstant": "2026-09-20T00:00:00+00:00", "modelRun": "2026-09-20T00:00:00+00:00", "value": 15 }`
	const correctedLine = `{ "timeInstant": "2026-09-20T00:00:00+00:00", "modelRun": "2026-09-20T00:00:00+00:00", "value": 21 }`
	if !strings.Contains(string(original), originalLine) {
		t.Fatalf("fixture no longer contains the expected temperature line")
	}
	corrected := strings.Replace(string(original), originalLine, correctedLine, 1)

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == solarInfoPath {
			_, _ = writer.Write([]byte(emptySolarResponse))
			return
		}
		if requests.Add(1) == 1 {
			_, _ = writer.Write(original)
			return
		}
		_, _ = writer.Write([]byte(corrected))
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
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt); err != nil {
		t.Fatalf("clear prior fixture artifacts: %v", err)
	}

	registry, rawStore, valueStore, queries := forecastAdapters(pool)
	point := forecast.Point{Longitude: -8.62, Latitude: 43.32}
	reference := "ingest-correction-v1"
	target, err := registry.Register(ctx, "forecast-ingestion-test", reference, point)
	if err != nil {
		t.Fatalf("register target: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_values WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_sky_conditions WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_solar_days WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, "forecast-ingestion-test", reference)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_revisions WHERE id = $1`, int64(target.Revision))
	})

	provider := meteosix.NewNumericProvider(client)
	solarProvider := meteosix.NewSolarProvider(client)
	clock := func() time.Time { return retrievedAt }

	first, err := ingestion.IngestTarget(ctx, target, provider, solarProvider, rawStore, valueStore, clock)
	if err != nil {
		t.Fatalf("first ingestion: %v", err)
	}
	if first.Corrections != 0 {
		t.Fatalf("expected 0 corrections on the first-ever ingestion, got %d", first.Corrections)
	}

	second, err := ingestion.IngestTarget(ctx, target, provider, solarProvider, rawStore, valueStore, clock)
	if err != nil {
		t.Fatalf("second (changed) ingestion: %v", err)
	}
	if second.Corrections != 1 {
		t.Fatalf("expected exactly 1 correction for the changed value, got %d", second.Corrections)
	}

	values, err := queries.ListForecastValuesForTargetRevision(ctx, int64(target.Revision))
	if err != nil {
		t.Fatalf("list normalized values: %v", err)
	}
	var foundCorrected bool
	for _, value := range values {
		if value.Variable == string(forecast.VariableAirTemperature) && value.ValidInstant.Time.Equal(modelRun) {
			if value.Value != 21 {
				t.Fatalf("expected the corrected value 21 to win, got %v", value.Value)
			}
			foundCorrected = true
		}
	}
	if !foundCorrected {
		t.Fatalf("expected the corrected temperature row to exist")
	}

	third, err := ingestion.IngestTarget(ctx, target, provider, solarProvider, rawStore, valueStore, clock)
	if err != nil {
		t.Fatalf("third (identical replay) ingestion: %v", err)
	}
	if third.Corrections != 0 {
		t.Fatalf("expected 0 corrections for an identical replay of the corrected response, got %d", third.Corrections)
	}
}

// TestForecastIngestKeepsAtmosphericResultOnSolarFailure proves FC-17's
// "solar retrieval failure remains explicit without erasing the valid
// atmospheric run" acceptance criterion end to end: the numeric/sky-condition
// archive is written and readable even though the solar request itself
// fails, and the failure surfaces on IngestTargetResult.Solar.Err rather
// than as IngestTarget's own returned error.
func TestForecastIngestKeepsAtmosphericResultOnSolarFailure(t *testing.T) {
	fixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/numeric-valid.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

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
	point := forecast.Point{Longitude: -8.65, Latitude: 43.35}
	reference := "ingest-solar-failure"
	target, err := registry.Register(ctx, "forecast-ingestion-test", reference, point)
	if err != nil {
		t.Fatalf("register target: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_values WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_sky_conditions WHERE target_revision_id = $1`, int64(target.Revision))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_raw_responses WHERE model_run = $1`, time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC))
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, "forecast-ingestion-test", reference)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_revisions WHERE id = $1`, int64(target.Revision))
	})

	provider := meteosix.NewNumericProvider(client)
	solarProvider := meteosix.NewSolarProvider(client)
	clock := func() time.Time { return time.Date(2040, 9, 20, 10, 0, 0, 0, time.UTC) }

	result, err := ingestion.IngestTarget(ctx, target, provider, solarProvider, rawStore, valueStore, clock)
	if err != nil {
		t.Fatalf("expected the atmospheric pass to still succeed despite the solar failure, got %v", err)
	}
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
