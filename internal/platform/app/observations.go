package app

import (
	"context"
	"net/http"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	observationfeed "github.com/DeJordev/saefora/internal/observationhistory/meteogalicia"
	observationpostgres "github.com/DeJordev/saefora/internal/observationhistory/postgres"
	observationapi "github.com/DeJordev/saefora/internal/observationhistory/publicapi"
	"github.com/DeJordev/saefora/internal/observationhistory/readhourly"
)

// WithObservationArchive serves station observations from archive.
func WithObservationArchive(archive observationapi.Reader) Option {
	return func(h *apiHandler) { h.observations = h.observations.WithArchive(archive) }
}

// ListObservationStations delegates to the observation archive.
func (h apiHandler) ListObservationStations(ctx context.Context, request api.ListObservationStationsRequestObject) (api.ListObservationStationsResponseObject, error) {
	return h.observations.ListObservationStations(ctx, request)
}

// GetObservationDay delegates to the observation archive.
func (h apiHandler) GetObservationDay(ctx context.Context, request api.GetObservationDayRequestObject) (api.GetObservationDayResponseObject, error) {
	return h.observations.GetObservationDay(ctx, request)
}

// GetObservationComparisons delegates to the daily station archive.
func (h apiHandler) GetObservationComparisons(ctx context.Context, request api.GetObservationComparisonsRequestObject) (api.GetObservationComparisonsResponseObject, error) {
	return h.observations.GetObservationComparisons(ctx, request)
}

// WithObservationHours enables the separate hourly observation operation.
func WithObservationHours(reader observationapi.HourlyReader) Option {
	return func(h *apiHandler) { h.observations = h.observations.WithHours(reader) }
}

// GetObservationHours delegates to the on-demand hourly reader.
func (h apiHandler) GetObservationHours(ctx context.Context, request api.GetObservationHoursRequestObject) (api.GetObservationHoursResponseObject, error) {
	return h.observations.GetObservationHours(ctx, request)
}

// ObservationArchive reads station days from the shared database.
func (d postgresDependencies) ObservationArchive() observationapi.Reader {
	return observationpostgres.New(d.pool)
}

// ObservationHours fills archived station days from the official hourly feed.
func (d postgresDependencies) ObservationHours() observationapi.HourlyReader {
	archive := observationpostgres.New(d.pool)
	source := observationfeed.New(d.observationClient).WithCapture(archive.SaveCapture)
	return readhourly.New(archive, source)
}

func newObservationClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxConnsPerHost = 8
	return &http.Client{Timeout: 3 * time.Second, Transport: transport}
}
