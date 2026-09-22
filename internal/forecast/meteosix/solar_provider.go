package meteosix

import (
	"context"
	"fmt"

	"github.com/DeJordev/saefora/internal/forecast"
)

// SolarProvider adapts the MeteoSIX client and normalizer to the
// source-independent forecast.SolarProvider port, mirroring NumericProvider.
type SolarProvider struct {
	client *Client
}

// NewSolarProvider builds a normalized solar provider over client.
func NewSolarProvider(client *Client) *SolarProvider {
	return &SolarProvider{client: client}
}

var _ forecast.SolarProvider = (*SolarProvider)(nil)

// FetchSolar requests solar information for one exact point across the
// inclusive civil-date range, normalizes the response and returns the
// resulting days and any explicit absence.
func (p *SolarProvider) FetchSolar(ctx context.Context, point forecast.Point, startDate, endDate forecast.CivilDate) ([]forecast.SolarDay, []forecast.SolarAbsence, error) {
	if p == nil || p.client == nil {
		return nil, nil, fmt.Errorf("meteosix: solar provider is not configured")
	}

	requestedPoint := Point{Longitude: point.Longitude, Latitude: point.Latitude}
	batches, err := p.client.FetchSolar(ctx, SolarRequest{
		Points:    []Point{requestedPoint},
		StartDate: CivilDate{Year: startDate.Year, Month: startDate.Month, Day: startDate.Day},
		EndDate:   CivilDate{Year: endDate.Year, Month: endDate.Month, Day: endDate.Day},
	})
	if err != nil {
		return nil, nil, err
	}
	if len(batches) != 1 {
		return nil, nil, fmt.Errorf("meteosix: expected one solar batch, got %d", len(batches))
	}

	return NormalizeSolar(batches[0], []Point{requestedPoint})
}
