package app

import (
	"context"

	api "github.com/DeJordev/saefora/internal/generated"
	observationapi "github.com/DeJordev/saefora/internal/observationhistory/publicapi"
)

// WithObservationArchive serves station observations from archive.
func WithObservationArchive(archive observationapi.Reader) Option {
	return func(h *apiHandler) { h.observations = observationapi.New(archive) }
}

// ListObservationStations delegates to the observation archive.
func (h apiHandler) ListObservationStations(ctx context.Context, request api.ListObservationStationsRequestObject) (api.ListObservationStationsResponseObject, error) {
	return h.observations.ListObservationStations(ctx, request)
}

// GetObservationDay delegates to the observation archive.
func (h apiHandler) GetObservationDay(ctx context.Context, request api.GetObservationDayRequestObject) (api.GetObservationDayResponseObject, error) {
	return h.observations.GetObservationDay(ctx, request)
}
