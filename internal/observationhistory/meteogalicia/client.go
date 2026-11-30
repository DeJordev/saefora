// Package meteogalicia reads the public MeteoGalicia station and daily feeds.
package meteogalicia

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	history "github.com/DeJordev/saefora/internal/observationhistory"
)

const baseURL = "https://servizos.meteogalicia.gal/mgrss/observacion/"
const maxBody = 8 << 20
const parameters = "TA_MIN_1.5m,TA_MAX_1.5m,PP_SUM_1.5m,VV_MAX_10m"

// Client fetches bounded responses using its caller's HTTP client.
type Client struct {
	http    *http.Client
	capture func(context.Context, string, []byte) error
}

// New constructs a client for the official public feed.
func New(client *http.Client) Client { return Client{http: client} }

// WithCapture records each decodable original response before normalizing it.
func (c Client) WithCapture(record func(context.Context, string, []byte) error) Client {
	c.capture = record
	return c
}

// Stations reads the current station inventory.
func (c Client) Stations(ctx context.Context) ([]history.Station, error) {
	var result struct {
		Stations []history.Station `json:"listaEstacionsMeteo"`
	}
	if err := c.get(ctx, "listaEstacionsMeteo.action", nil, &result); err != nil {
		return nil, err
	}
	if len(result.Stations) == 0 {
		return nil, errors.New("empty MeteoGalicia station inventory")
	}
	for _, station := range result.Stations {
		if err := validateStation(station); err != nil {
			return nil, err
		}
	}
	return result.Stations, nil
}

func validateStation(station history.Station) error {
	if station.ID <= 0 || strings.TrimSpace(station.Name) == "" || station.Latitude == nil || station.Longitude == nil {
		return errors.New("incomplete MeteoGalicia station")
	}
	if *station.Latitude < -90 || *station.Latitude > 90 || *station.Longitude < -180 || *station.Longitude > 180 {
		return errors.New("invalid MeteoGalicia station coordinates")
	}
	return nil
}

type dailyDay struct {
	Date     string `json:"data"`
	Stations []struct {
		ID       int32          `json:"idEstacion"`
		Measures []dailyMeasure `json:"listaMedidas"`
	} `json:"listaEstacions"`
}

type dailyMeasure struct {
	Parameter string   `json:"codigoParametro"`
	Quality   *int16   `json:"lnCodigoValidacion"`
	Unit      string   `json:"unidade"`
	Value     *float64 `json:"valor"`
}

// Daily fetches the four daily parameters for an inclusive date range.
func (c Client) Daily(ctx context.Context, ids []int32, from, through time.Time) ([]history.Measurement, error) {
	if len(ids) == 0 || len(ids) > 5 || from.After(through) {
		return nil, errors.New("invalid MeteoGalicia daily batch")
	}
	stationIDs := make([]string, len(ids))
	for i, id := range ids {
		stationIDs[i] = strconv.FormatInt(int64(id), 10)
	}
	query := url.Values{
		"idEst": {strings.Join(stationIDs, ",")}, "idParam": {parameters},
		"dataIni": {from.Format("02/01/2006")}, "dataFin": {through.Format("02/01/2006")},
	}
	var result struct {
		Days []dailyDay `json:"listDatosDiarios"`
	}
	if err := c.get(ctx, "datosDiariosEstacionsMeteo.action", query, &result); err != nil {
		return nil, err
	}
	if result.Days == nil {
		return nil, errors.New("missing MeteoGalicia daily series")
	}
	var measurements []history.Measurement
	for _, day := range result.Days {
		rows, err := day.measurements(ids, from, through)
		if err != nil {
			return nil, err
		}
		measurements = append(measurements, rows...)
	}
	return measurements, nil
}

func (d dailyDay) measurements(ids []int32, from, through time.Time) ([]history.Measurement, error) {
	day, err := time.Parse("2006-01-02T00:00:00", d.Date)
	if err != nil || day.Before(from) || day.After(through) || d.Stations == nil {
		return nil, errors.New("invalid MeteoGalicia daily entry")
	}
	var rows []history.Measurement
	for _, station := range d.Stations {
		if !containsStation(ids, station.ID) || station.Measures == nil {
			return nil, errors.New("unexpected station in MeteoGalicia daily entry")
		}
		for _, measure := range station.Measures {
			row, err := measure.normalized(station.ID, day)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func containsStation(ids []int32, id int32) bool {
	for _, requested := range ids {
		if requested == id {
			return true
		}
	}
	return false
}

func containsParameter(parameter string) bool {
	switch parameter {
	case "TA_MIN_1.5m", "TA_MAX_1.5m", "PP_SUM_1.5m", "VV_MAX_10m":
		return true
	default:
		return false
	}
}

func (m dailyMeasure) normalized(station int32, day time.Time) (history.Measurement, error) {
	if !containsParameter(m.Parameter) || m.Unit == "" || m.Quality == nil {
		return history.Measurement{}, errors.New("invalid MeteoGalicia daily measurement")
	}
	value := m.Value
	if *m.Quality == 9 || (value != nil && *value == -9999) {
		value = nil
	}
	return history.Measurement{StationID: station, Day: day, Parameter: m.Parameter, Unit: m.Unit, Quality: *m.Quality, Value: value}, nil
}

func (c Client) get(ctx context.Context, endpoint string, query url.Values, result any) error {
	target := baseURL + endpoint
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("create MeteoGalicia request: %w", err)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request MeteoGalicia: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("MeteoGalicia returned HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return fmt.Errorf("read MeteoGalicia response: %w", err)
	}
	if len(body) > maxBody {
		return errors.New("MeteoGalicia response exceeds limit")
	}
	if err := json.Unmarshal(body, result); err != nil {
		return fmt.Errorf("decode MeteoGalicia response: %w", err)
	}
	if c.capture != nil {
		return c.capture(ctx, target, body)
	}
	return nil
}
