// Package publicapi projects station observations into the public HTTP contract.
package publicapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	history "github.com/DeJordev/saefora/internal/observationhistory"
	types "github.com/oapi-codegen/runtime/types"
)

const sourceURL = "https://abertos.xunta.gal/catalogo/medio-ambiente/-/dataset/0114/estacions-meteoroloxicas"
const licenseURL = "https://creativecommons.org/licenses/by-sa/4.0/"

// Reader reads the daily station archive.
type Reader interface {
	Stations(context.Context) ([]history.Station, error)
	Day(context.Context, int32, time.Time) (history.Day, error)
	Comparisons(context.Context, int32, time.Time) ([]history.ComparisonSeries, error)
}

// Handler serves station observation operations. The zero value fails closed.
type Handler struct {
	archive Reader
	hours   HourlyReader
}

// New constructs the public archive adapter.
func New(archive Reader) Handler { return Handler{archive: archive} }

// WithArchive enables station inventory, daily summaries and comparisons.
func (h Handler) WithArchive(archive Reader) Handler {
	h.archive = archive
	return h
}

// ListObservationStations returns the archived inventory, including stations
// without data, whose archived date range is then omitted.
func (h Handler) ListObservationStations(ctx context.Context, _ api.ListObservationStationsRequestObject) (api.ListObservationStationsResponseObject, error) {
	if h.archive == nil {
		return nil, errors.New("observation archive is not composed")
	}
	stations, err := h.archive.Stations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list observation stations: %w", err)
	}
	items := make(api.ListObservationStations200JSONResponse, 0, len(stations))
	for _, station := range stations {
		if station.Latitude == nil || station.Longitude == nil {
			return nil, fmt.Errorf("observation station %d has no position", station.ID)
		}
		item := api.ObservationStationInventoryItem{
			Id: station.ID, Name: station.Name, Latitude: *station.Latitude, Longitude: *station.Longitude,
			AltitudeMeters: station.Altitude,
		}
		if station.Archived != nil {
			item.FirstDate = &types.Date{Time: station.Archived.First}
			item.LastDate = &types.Date{Time: station.Archived.Last}
		}
		items = append(items, item)
	}
	return items, nil
}

// GetObservationDay reads a station date, preserving partial and empty days.
func (h Handler) GetObservationDay(ctx context.Context, request api.GetObservationDayRequestObject) (api.GetObservationDayResponseObject, error) {
	if h.archive == nil {
		return nil, errors.New("observation archive is not composed")
	}
	if request.StationId <= 0 || request.Date.Year() < 1 {
		return invalidRequest(), nil
	}
	day, err := h.archive.Day(ctx, request.StationId, request.Date.Time)
	if errors.Is(err, history.ErrUnknownStation) || errors.Is(err, history.ErrDateNotArchived) {
		return invalidRequest(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read observation day: %w", err)
	}
	measurements := make([]api.ObservationMeasurement, 0, len(day.Measurements))
	for _, measure := range day.Measurements {
		item := api.ObservationMeasurement{Parameter: measure.Parameter, Unit: measure.Unit, Quality: int(measure.Quality)}
		if measure.Quality == 1 || measure.Quality == 5 {
			item.Value = measure.Value
		}
		measurements = append(measurements, item)
	}
	return api.GetObservationDay200JSONResponse{
		Station: api.ObservationStation{Id: day.StationID, Name: day.StationName}, Date: request.Date,
		SourceUrl: sourceURL, LicenseUrl: licenseURL, Measurements: measurements, Coverage: projectCoverage(day.Coverage),
	}, nil
}

func invalidRequest() api.GetObservationDay400JSONResponse {
	return api.GetObservationDay400JSONResponse{InvalidRequestJSONResponse: api.InvalidRequestJSONResponse{
		Body:    api.ApiError{Code: api.ApiErrorCodeInvalidRequest},
		Headers: api.InvalidRequestResponseHeaders{CacheControl: "no-store"},
	}}
}

func projectCoverage(rows []history.Coverage) []api.ObservationCoverage {
	items := make([]api.ObservationCoverage, 0, len(rows))
	for _, row := range rows {
		items = append(items, api.ObservationCoverage{
			Parameter: row.Parameter, FirstDate: types.Date{Time: row.First},
			LastDate: types.Date{Time: row.Last}, Days: row.Days,
		})
	}
	return items
}
