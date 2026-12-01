// Package publicapi exposes public service-status information.
package publicapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking/windows"
)

const archiveReadTimeout = 2 * time.Second

// PromotedRunReader reads the reference time for one model and grid. A nil
// time and nil error indicate that the series has no promoted run.
type PromotedRunReader interface {
	PromotedRunTime(ctx context.Context, model, grid string) (*time.Time, error)
}

// ForecastStatusHandler serves the public summary of the monitored archive.
type ForecastStatusHandler struct {
	archive PromotedRunReader
	now     func() time.Time
}

// NewForecastStatusHandler uses archive for the local read and now for its age.
func NewForecastStatusHandler(archive PromotedRunReader, now func() time.Time) ForecastStatusHandler {
	return ForecastStatusHandler{archive: archive, now: now}
}

// GetForecastStatus reports only the promoted run of WRF 1 km.
func (h ForecastStatusHandler) GetForecastStatus(ctx context.Context, _ api.GetForecastStatusRequestObject) (api.GetForecastStatusResponseObject, error) {
	if h.archive == nil {
		return nil, errors.New("forecast archive is not composed")
	}
	ctx, cancel := context.WithTimeout(ctx, archiveReadTimeout)
	defer cancel()
	referenceTime, err := h.archive.PromotedRunTime(ctx, "WRF", "1km")
	if err != nil {
		return nil, fmt.Errorf("read promoted forecast status: %w", err)
	}

	response := api.GetForecastStatus200JSONResponse{
		Headers: api.GetForecastStatus200ResponseHeaders{CacheControl: "no-store"},
	}
	if referenceTime != nil {
		response.Body.PromotedRun = &api.PromotedForecastRun{
			ReferenceTime: referenceTime.UTC(),
			Stale:         windows.IsStaleRunAge(h.now().Sub(*referenceTime)),
		}
	}
	return response, nil
}
