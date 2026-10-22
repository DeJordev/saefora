//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/platform/app"
)

type locationAPI struct {
	baseURL string
	client  *http.Client
	logs    *syncBuffer
	pool    *pgxpool.Pool
	runID   int64
	fixture *meteoSIXFixture
}

// apiExit reports RunWithProvider's exit status through waitForLiveness.
type apiExit int

func (e apiExit) Error() string { return fmt.Sprintf("API exited with status %d", int(e)) }

// startLocationAPI runs the real API lifecycle in process over a loopback
// listener against the development database and an owned MeteoSIX fixture.
// Cleanup cancels it and requires a clean shutdown.
func startLocationAPI(t *testing.T) *locationAPI {
	t.Helper()
	pool := locationEligibilityPool(t)
	modelRun := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour + time.Duration(time.Now().Nanosecond()/1000)*time.Microsecond)
	api := &locationAPI{client: &http.Client{Timeout: 20 * time.Second}, logs: &syncBuffer{}, pool: pool,
		runID: ownObservedLocationRun(t, pool, modelRun), fixture: newMeteoSIXFixture(t, locationForecastKey, modelRun)}
	address := reserveClosedAddr(t)
	api.baseURL = "http://" + address
	t.Setenv("HTTP_ADDR", address)
	t.Setenv("ROUTE_PUBLICATION_TOKEN_KEY", disposableSigningKey(t))
	t.Setenv(forecastKeyVariable, locationForecastKey)
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(api.logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx, cancel := context.WithCancel(context.Background())
	exited := make(chan error, 1)
	go func() {
		exited <- apiExit(app.RunWithProvider(ctx, api.fixture.numericURL(), api.fixture.solarURL(), &http.Client{Timeout: 6 * time.Second}))
	}()
	t.Cleanup(func() { stopLocationAPI(t, cancel, exited) })
	t.Cleanup(api.client.CloseIdleConnections)
	waitForLiveness(t, api.client, api.baseURL, exited, api.logs)
	return api
}

func stopLocationAPI(t *testing.T, cancel context.CancelFunc, exited <-chan error) {
	cancel()
	select {
	case err := <-exited:
		if !errors.Is(err, apiExit(0)) {
			t.Errorf("API shutdown: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Error("API did not stop after its context was cancelled")
	}
}

func (a *locationAPI) cell(t *testing.T, point lonLat) forecast.PointGridCell {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cell, err := forecastpostgres.NewPointGridNormalizer(a.pool).Normalize(ctx, forecast.Point{Longitude: point.longitude, Latitude: point.latitude})
	if err != nil {
		t.Fatalf("normalize expected cell: %v", err)
	}
	return cell
}

// generations counts the owned run's technical cache generations for the
// cell that contains point.
func (a *locationAPI) generations(t *testing.T, point lonLat) int {
	t.Helper()
	cell := a.cell(t, point)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int
	if err := a.pool.QueryRow(ctx, `SELECT count(*) FROM forecast_point_generations WHERE run_id = $1 AND easting_index = $2 AND northing_index = $3`,
		a.runID, cell.EastingIndex, cell.NorthingIndex).Scan(&count); err != nil {
		t.Fatalf("count point generations: %v", err)
	}
	return count
}

type locationResponse struct {
	status       int
	cacheControl string
	body         []byte
	receivedAt   time.Time
}

// consult posts one location evaluation with the visitor sentinel headers.
func (a *locationAPI) consult(ctx context.Context, point lonLat, hours int) (locationResponse, error) {
	body := fmt.Sprintf(`{"latitude":%s,"longitude":%s,"durationHours":%d}`,
		strconv.FormatFloat(point.latitude, 'g', -1, 64), strconv.FormatFloat(point.longitude, 'g', -1, 64), hours)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+locationEvaluationsPath, bytes.NewBufferString(body))
	if err != nil {
		return locationResponse{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range visitorHeaders {
		request.Header.Set(name, value)
	}
	response, err := a.client.Do(request)
	if err != nil {
		return locationResponse{}, err
	}
	defer response.Body.Close()
	served, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return locationResponse{status: response.StatusCode, cacheControl: response.Header.Get("Cache-Control"),
		body: served, receivedAt: time.Now().UTC()}, err
}

func (a *locationAPI) mustConsult(t *testing.T, point lonLat, hours int) locationResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	response, err := a.consult(ctx, point, hours)
	if err != nil {
		t.Fatalf("consult location: %v", err)
	}
	if response.cacheControl != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", response.cacheControl)
	}
	return response
}

type servedCoordinate struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type servedEffectivePoint struct {
	Variable   string           `json:"variable"`
	Coordinate servedCoordinate `json:"coordinate"`
}

type servedWindow struct {
	Start             time.Time          `json:"start"`
	End               time.Time          `json:"end"`
	Category          string             `json:"category"`
	Indicators        []servedIndicator  `json:"indicators"`
	LimitingCondition *servedObservation `json:"limitingCondition"`
}

type servedIndicator struct {
	Indicator        string             `json:"indicator"`
	Category         string             `json:"category"`
	WorstKnown       *string            `json:"worstKnown"`
	WorstObservation *servedObservation `json:"worstObservation"`
	Absences         []servedAbsence    `json:"absences"`
}

type servedObservation struct {
	Indicator  string     `json:"indicator"`
	Category   string     `json:"category"`
	PointOrder int        `json:"pointOrder"`
	Instant    time.Time  `json:"instant"`
	Value      *float64   `json:"value"`
	Sunrise    *time.Time `json:"sunrise"`
	Sunset     *time.Time `json:"sunset"`
}

type servedAbsence struct {
	Indicator  string `json:"indicator"`
	PointOrder int    `json:"pointOrder"`
	SolarDate  string `json:"solarDate"`
	Cause      string `json:"cause"`
}

type servedOutcome struct {
	Status        string `json:"status"`
	Reason        string `json:"reason"`
	PolicyVersion string `json:"policyVersion"`
	Forecast      *struct {
		Model         string    `json:"model"`
		Grid          string    `json:"grid"`
		ReferenceTime time.Time `json:"referenceTime"`
	} `json:"forecast"`
	Point *struct {
		ForecastCoordinate servedCoordinate       `json:"forecastCoordinate"`
		EffectivePoints    []servedEffectivePoint `json:"effectivePoints"`
	} `json:"point"`
	Candidates []servedWindow `json:"candidates"`
}

type servedEvaluation struct {
	Selected      servedCoordinate `json:"selected"`
	DurationHours int              `json:"durationHours"`
	ConsultedAt   time.Time        `json:"consultedAt"`
	Evaluation    servedOutcome    `json:"evaluation"`
}

func decode(t *testing.T, response locationResponse) servedEvaluation {
	t.Helper()
	var served servedEvaluation
	if response.status != http.StatusOK || json.Unmarshal(response.body, &served) != nil {
		t.Fatalf("location evaluation = %d %s, want a 200 evaluation", response.status, response.body)
	}
	return served
}

func locationCode(t *testing.T, response locationResponse) string {
	t.Helper()
	var refusal struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(response.body, &refusal); err != nil {
		t.Fatalf("decode location refusal %s: %v", response.body, err)
	}
	return refusal.Code
}
