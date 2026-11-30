package meteogalicia

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHourlyPreservesWindowAndSourceQuality(t *testing.T) {
	date := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	var starts []string
	client := New(&http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		query := request.URL.Query()
		starts = append(starts, query.Get("dataIni"))
		if query.Get("numHoras") != "12" || query.Get("idEst") != "10124" || !strings.Contains(query.Get("idParam"), "VV_RACHA_10m") {
			t.Errorf("unexpected request: %s", request.URL)
		}
		body := `{"listHorarios":[{"idEstacion":10124,"listaInstantes":[{"instanteLecturaUTC":"2026-10-25T01:00:00","listaMedidas":[{"codigoParametro":"PP_SUM_1.5m","lnCodigoValidacion":1,"unidade":"L/m2","valor":0}]}]}]}`
		if len(starts) == 2 {
			body = `{"listHorarios":[{"idEstacion":10124,"listaInstantes":[{"instanteLecturaUTC":"2026-10-26T00:00:00","listaMedidas":[{"codigoParametro":"VV_RACHA_10m","lnCodigoValidacion":5,"unidade":"m/s","valor":7},{"codigoParametro":"TA_MIN_1.5m","lnCodigoValidacion":9,"unidade":"ºC","valor":-9999}]}]}]}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
	got, err := client.Hourly(context.Background(), 10124, date)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(starts, []string{"25/10/2026 01:00", "25/10/2026 13:00"}) {
		t.Fatalf("unexpected request windows: %v", starts)
	}
	if len(got) != 3 || !got[0].Instant.Equal(date.Add(time.Hour)) || !got[1].Instant.Equal(date.Add(24*time.Hour)) {
		t.Fatalf("unexpected series: %+v", got)
	}
	assertMeasurement(t, got[0].Value, got[0].Quality, new(float64), 1)
	gust := 7.0
	assertMeasurement(t, got[1].Value, got[1].Quality, &gust, 5)
	assertMeasurement(t, got[2].Value, got[2].Quality, nil, 9)
}

func TestHourlyRejectsInvalidProviderSeries(t *testing.T) {
	date := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	for _, body := range []string{
		`<html>error</html>`,
		`{}`,
		`{"listHorarios":[{"idEstacion":999,"listaInstantes":[]}]}`,
		`{"listHorarios":[{"idEstacion":10124,"listaInstantes":[{"instanteLecturaUTC":"2026-10-25T00:00:00","listaMedidas":[]}]}]}`,
		`{"listHorarios":[{"idEstacion":10124,"listaInstantes":[{"instanteLecturaUTC":"2026-10-25T13:00:00","listaMedidas":[]}]}]}`,
	} {
		t.Run(body, func(t *testing.T) {
			client := New(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})})
			if rows, err := client.Hourly(context.Background(), 10124, date); err == nil || len(rows) != 0 {
				t.Fatalf("expected provider error without measurements, got %v, %v", rows, err)
			}
		})
	}
}
