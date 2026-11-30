package meteogalicia

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDailyPreservesZeroAndQualityWithoutInventingMissingMeasures(t *testing.T) {
	client := testClient(t, `{"listDatosDiarios":[{"data":"2024-02-29T00:00:00","listaEstacions":[{"idEstacion":10124,"listaMedidas":[{"codigoParametro":"PP_SUM_1.5m","lnCodigoValidacion":1,"unidade":"L/m2","valor":0},{"codigoParametro":"VV_MAX_10m","lnCodigoValidacion":9,"unidade":"m/s","valor":-9999},{"codigoParametro":"TA_MIN_1.5m","lnCodigoValidacion":5,"unidade":"ºC","valor":7.75}]}]}]}`)
	day := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	rows, err := client.Daily(context.Background(), []int32{10124}, day, day)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d measurements, want 3", len(rows))
	}
	assertMeasurement(t, rows[0].Value, rows[0].Quality, new(float64), 1)
	assertMeasurement(t, rows[1].Value, rows[1].Quality, nil, 9)
	interpolated := 7.75
	assertMeasurement(t, rows[2].Value, rows[2].Quality, &interpolated, 5)
}

func assertMeasurement(t *testing.T, value *float64, quality int16, want *float64, wantQuality int16) {
	t.Helper()
	if (value == nil) != (want == nil) || quality != wantQuality {
		t.Fatalf("unexpected availability or quality %d, want %d", quality, wantQuality)
	}
	if want != nil && *value != *want {
		t.Fatalf("value %g, want %g", *value, *want)
	}
}

func TestDailyRejectsUnexpectedSuccessfulBodies(t *testing.T) {
	day := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	for _, body := range []string{"<html>error</html>", `{}`, `{"listDatosDiarios":null}`, `{"listDatosDiarios":[]} {}`} {
		t.Run(body, func(t *testing.T) {
			if _, err := testClient(t, body).Daily(context.Background(), []int32{10124}, day, day); err == nil {
				t.Fatal("expected a provider error")
			}
		})
	}
}

func testClient(t *testing.T, body string) Client {
	t.Helper()
	return New(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("idEst") != "10124" || r.URL.Query().Get("dataIni") != "29/02/2024" {
			return nil, fmt.Errorf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
}
