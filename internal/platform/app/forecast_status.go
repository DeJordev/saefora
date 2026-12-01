package app

import (
	"time"

	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	statusapi "github.com/DeJordev/saefora/internal/trustandmethodology/publicapi"
)

// WithForecastStatus serves the forecast summary from the promoted archive.
func WithForecastStatus(archive statusapi.PromotedRunReader, now func() time.Time) Option {
	return func(h *apiHandler) { h.ForecastStatusHandler = statusapi.NewForecastStatusHandler(archive, now) }
}

// ForecastStatusArchive reads the promoted run from the shared archive.
func (d postgresDependencies) ForecastStatusArchive() statusapi.PromotedRunReader {
	return forecastpostgres.NewSeriesReader(d.pool)
}
