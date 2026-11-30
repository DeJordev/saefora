package publicapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	history "github.com/DeJordev/saefora/internal/observationhistory"
	"github.com/DeJordev/saefora/internal/observationhistory/readhourly"
)

const hourlySourceURL = "https://abertos.xunta.gal/catalogo/medio-abiente/-/dataset/0689/datos-horarios-historicos-estacions-meteoroloxicas"

// HourlyReader opens the detail for one archived station day.
type HourlyReader interface {
	Hours(context.Context, int32, time.Time) ([]history.HourlyMeasurement, error)
}

// WithHours enables separate hourly reads.
func (h Handler) WithHours(reader HourlyReader) Handler {
	h.hours = reader
	return h
}

// GetObservationHours returns source-labelled readings independently of the daily summary.
func (h Handler) GetObservationHours(ctx context.Context, req api.GetObservationHoursRequestObject) (api.GetObservationHoursResponseObject, error) {
	if h.hours == nil {
		return nil, errors.New("hourly observation archive is not composed")
	}
	if req.StationId <= 0 || req.Date.Year() < 1 {
		return invalidHourlyRequest(), nil
	}
	measures, err := h.hours.Hours(ctx, req.StationId, req.Date.Time)
	switch {
	case errors.Is(err, history.ErrUnknownStation), errors.Is(err, history.ErrDateNotArchived),
		errors.Is(err, history.ErrDayWithoutRecords):
		return invalidHourlyRequest(), nil
	case errors.Is(err, readhourly.ErrBusy):
		return unavailableHours(api.ObservationHoursApiErrorCodeBusy), nil
	case errors.Is(err, readhourly.ErrSourceUnavailable):
		slog.WarnContext(ctx, "hourly observation source unavailable", "error", err)
		return unavailableHours(api.ObservationHoursApiErrorCodeSourceUnavailable), nil
	case err != nil:
		return nil, fmt.Errorf("read hourly observations: %w", err)
	default:
		return api.GetObservationHours200JSONResponse{
			Measurements: projectHours(measures), SourceUrl: hourlySourceURL, LicenseUrl: licenseURL,
		}, nil
	}
}

func unavailableHours(code api.ObservationHoursApiErrorCode) api.GetObservationHours503JSONResponse {
	return api.GetObservationHours503JSONResponse{
		Body:    api.ObservationHoursApiError{Code: code},
		Headers: api.GetObservationHours503ResponseHeaders{CacheControl: "no-store"},
	}
}

func invalidHourlyRequest() api.GetObservationHours400JSONResponse {
	return api.GetObservationHours400JSONResponse{InvalidRequestJSONResponse: invalidRequest().InvalidRequestJSONResponse}
}

func projectHours(measures []history.HourlyMeasurement) []api.ObservationHourlyMeasurement {
	rows := make([]api.ObservationHourlyMeasurement, 0, len(measures))
	for _, measure := range measures {
		row := api.ObservationHourlyMeasurement{
			Instant: measure.Instant.UTC(), Parameter: measure.Parameter, Unit: measure.Unit, Quality: int(measure.Quality),
		}
		if measure.Quality == 1 || measure.Quality == 5 {
			row.Value = measure.Value
		}
		rows = append(rows, row)
	}
	return rows
}
