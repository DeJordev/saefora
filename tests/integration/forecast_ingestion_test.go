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
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

func TestForecastIngestOneTarget(t *testing.T) {
	fixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/numeric-valid.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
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
		writer.Header().Set("Content-Type", "application/json")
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
	defer pool.Close()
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
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_raw_responses WHERE model_run = $1 AND retrieved_at = $2`, modelRun, retrievedAt)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, "forecast-ingestion-test", reference)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM forecast_target_revisions WHERE id = $1`, int64(target.Revision))
	})

	provider := meteosix.NewNumericProvider(client)
	clock := func() time.Time { return retrievedAt }
	first, err := forecast.IngestTarget(ctx, target, provider, rawStore, valueStore, clock)
	if err != nil {
		t.Fatalf("first ingestion: %v", err)
	}
	second, err := forecast.IngestTarget(ctx, target, provider, rawStore, valueStore, clock)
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
		if value.EffectiveLatitude == point.Latitude && value.EffectiveLongitude == point.Longitude {
			continue
		}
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
