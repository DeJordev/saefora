package meteogalicia

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"

	history "github.com/DeJordev/saefora/internal/observationhistory"
)

const hourlyParameters = "TA_MIN_1.5m,TA_MAX_1.5m,PP_SUM_1.5m,VV_RACHA_10m"
const hourlyBatch = 12 * time.Hour

type hourlyStation struct {
	ID       int32           `json:"idEstacion"`
	Instants []hourlyInstant `json:"listaInstantes"`
}

type hourlyInstant struct {
	Instant  string          `json:"instanteLecturaUTC"`
	Measures []sourceMeasure `json:"listaMedidas"`
}

// Hourly reads 24 labels from 01:00 UTC to 00:00 UTC the following day.
func (c Client) Hourly(ctx context.Context, station int32, date time.Time) ([]history.HourlyMeasurement, error) {
	first, err := c.hourlyBatch(ctx, station, date.Add(time.Hour))
	if err != nil {
		return nil, fmt.Errorf("read first hourly block: %w", err)
	}
	second, err := c.hourlyBatch(ctx, station, date.Add(time.Hour+hourlyBatch))
	if err != nil {
		return nil, fmt.Errorf("read second hourly block: %w", err)
	}
	return append(first, second...), nil
}

func (c Client) hourlyBatch(ctx context.Context, station int32, start time.Time) ([]history.HourlyMeasurement, error) {
	query := url.Values{
		"idEst":    {strconv.FormatInt(int64(station), 10)},
		"idParam":  {hourlyParameters},
		"dataIni":  {start.Format("02/01/2006 15:04")},
		"numHoras": {strconv.Itoa(int(hourlyBatch / time.Hour))},
	}
	var result struct {
		Stations []hourlyStation `json:"listHorarios"`
	}
	if err := c.get(ctx, "datosHorariosEstacions.action", query, &result); err != nil {
		return nil, err
	}
	switch {
	case result.Stations == nil || len(result.Stations) > 1:
		return nil, errors.New("invalid MeteoGalicia hourly series")
	case len(result.Stations) == 0:
		return nil, nil
	case result.Stations[0].ID != station || result.Stations[0].Instants == nil:
		return nil, errors.New("unexpected station in MeteoGalicia hourly series")
	default:
		return normalizeHourlyBlock(result.Stations[0].Instants, start)
	}
}

func normalizeHourlyBlock(instants []hourlyInstant, start time.Time) ([]history.HourlyMeasurement, error) {
	seen := make(map[time.Time]bool, len(instants))
	var rows []history.HourlyMeasurement
	for _, entry := range instants {
		instant, err := time.Parse("2006-01-02T15:04:05", entry.Instant)
		offset := instant.Sub(start)
		if err != nil || offset < 0 || offset >= hourlyBatch || offset%time.Hour != 0 || seen[instant] || entry.Measures == nil {
			return nil, errors.New("invalid MeteoGalicia hourly instant")
		}
		seen[instant] = true
		measures, err := normalizeHourlyMeasurements(instant, entry.Measures)
		if err != nil {
			return nil, err
		}
		rows = append(rows, measures...)
	}
	slices.SortFunc(rows, func(a, b history.HourlyMeasurement) int { return a.Instant.Compare(b.Instant) })
	return rows, nil
}

func normalizeHourlyMeasurements(instant time.Time, measures []sourceMeasure) ([]history.HourlyMeasurement, error) {
	seen := make(map[string]bool, len(measures))
	rows := make([]history.HourlyMeasurement, 0, len(measures))
	for _, measure := range measures {
		if !containsHourlyParameter(measure.Parameter) || measure.Quality == nil || measure.Unit == "" || seen[measure.Parameter] {
			return nil, errors.New("invalid MeteoGalicia hourly measurement")
		}
		seen[measure.Parameter] = true
		rows = append(rows, history.HourlyMeasurement{
			Instant: instant, Parameter: measure.Parameter, Unit: measure.Unit, Quality: *measure.Quality, Value: measure.recordedValue(),
		})
	}
	return rows, nil
}

func containsHourlyParameter(parameter string) bool {
	switch parameter {
	case "TA_MIN_1.5m", "TA_MAX_1.5m", "PP_SUM_1.5m", "VV_RACHA_10m":
		return true
	default:
		return false
	}
}
