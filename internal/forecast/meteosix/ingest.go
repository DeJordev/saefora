package meteosix

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// NumericProvider adapts the MeteoSIX client and normalizer to the
// source-independent forecast.NumericProvider port used by ingestion.
type NumericProvider struct {
	client *Client
}

// NewNumericProvider builds a normalized numeric provider over client.
func NewNumericProvider(client *Client) *NumericProvider {
	return &NumericProvider{client: client}
}

var _ forecast.NumericProvider = (*NumericProvider)(nil)

// FetchNumeric requests all monitored WRF 1 km variables for one exact point,
// normalizes the response and returns both the original bytes and canonical
// values. Incomplete elements are rejected here until FC-16 adds persistence
// for explicit absences.
func (p *NumericProvider) FetchNumeric(ctx context.Context, point forecast.Point) (forecast.NumericForecast, error) {
	if p == nil || p.client == nil {
		return forecast.NumericForecast{}, fmt.Errorf("meteosix: numeric provider is not configured")
	}

	batches, err := p.client.FetchNumeric(ctx, NumericRequest{
		Points: []Point{{Longitude: point.Longitude, Latitude: point.Latitude}},
		Variables: []Variable{
			temperatureVariable,
			precipitationAmountVariable,
			windVariable,
			relativeHumidityVariable,
			cloudAreaFractionVariable,
			airPressureAtSeaLevelVariable,
			snowLevelVariable,
			skyStateVariable,
		},
	})
	if err != nil {
		return forecast.NumericForecast{}, err
	}
	if len(batches) != 1 {
		return forecast.NumericForecast{}, fmt.Errorf("meteosix: expected one numeric batch, got %d", len(batches))
	}

	batch := batches[0]
	values, skyConditions, absences, err := NormalizeNumeric(batch, []Point{{Longitude: point.Longitude, Latitude: point.Latitude}})
	if err != nil {
		return forecast.NumericForecast{}, err
	}
	if len(absences) != 0 {
		return forecast.NumericForecast{}, fmt.Errorf("meteosix: numeric response contains incomplete elements")
	}
	model, grid, modelRun, err := normalizedRunIdentity(values, skyConditions)
	if err != nil {
		return forecast.NumericForecast{}, err
	}

	return forecast.NumericForecast{
		Model:         model,
		Grid:          grid,
		ModelRun:      modelRun,
		RawResponse:   batch.RawResponse,
		Values:        values,
		SkyConditions: skyConditions,
	}, nil
}

func normalizedRunIdentity(values []forecast.NumericValue, skyConditions []forecast.SkyCondition) (string, string, time.Time, error) {
	if len(values) == 0 && len(skyConditions) == 0 {
		return "", "", time.Time{}, fmt.Errorf("meteosix: normalized response contains no values")
	}

	var model, grid string
	var modelRun time.Time
	set := func(candidateModel, candidateGrid string, candidateRun time.Time) error {
		if model == "" {
			model, grid, modelRun = candidateModel, candidateGrid, candidateRun
			return nil
		}
		if model != candidateModel || grid != candidateGrid || !modelRun.Equal(candidateRun) {
			return fmt.Errorf("meteosix: normalized response has inconsistent run identity")
		}
		return nil
	}

	for _, value := range values {
		if err := set(value.Model, value.Grid, value.ModelRun); err != nil {
			return "", "", time.Time{}, err
		}
	}
	for _, condition := range skyConditions {
		if err := set(condition.Model, condition.Grid, condition.ModelRun); err != nil {
			return "", "", time.Time{}, err
		}
	}
	return model, grid, modelRun, nil
}
