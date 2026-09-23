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

// FetchNumeric requests all monitored WRF 1 km variables for one exact
// point, normalizes the response and returns the original bytes, canonical
// values and any explicit absence (FC-16). Model and Grid are always the
// fixed WRF/1 km request constants — true of the request regardless of what
// the source returned — so a response that is entirely absent (e.g. one
// target_error) still carries a valid Model/Grid. Only ModelRun is
// data-dependent: it is the zero time.Time when no value or sky condition
// confirmed one.
func (p *NumericProvider) FetchNumeric(ctx context.Context, point forecast.Point) (forecast.NumericForecast, error) {
	return p.fetchNumeric(ctx, point, []Variable{
		temperatureVariable,
		precipitationAmountVariable,
		windVariable,
		relativeHumidityVariable,
		cloudAreaFractionVariable,
		airPressureAtSeaLevelVariable,
		snowLevelVariable,
		skyStateVariable,
	})
}

// FetchPointNumeric requests the reduced numeric variable set used by
// ephemeral point queries.
func (p *NumericProvider) FetchPointNumeric(ctx context.Context, point forecast.Point) (forecast.NumericForecast, error) {
	return p.fetchNumeric(ctx, point, []Variable{
		temperatureVariable,
		precipitationAmountVariable,
		windVariable,
		snowLevelVariable,
	})
}

func (p *NumericProvider) fetchNumeric(ctx context.Context, point forecast.Point, variables []Variable) (forecast.NumericForecast, error) {
	if p == nil || p.client == nil {
		return forecast.NumericForecast{}, fmt.Errorf("meteosix: numeric provider is not configured")
	}

	requestedPoint := Point{Longitude: point.Longitude, Latitude: point.Latitude}
	batches, err := p.client.FetchNumeric(ctx, NumericRequest{
		Points:    []Point{requestedPoint},
		Variables: variables,
	})
	if err != nil {
		return forecast.NumericForecast{}, err
	}
	if len(batches) != 1 {
		return forecast.NumericForecast{}, fmt.Errorf("meteosix: expected one numeric batch, got %d", len(batches))
	}

	batch := batches[0]
	values, skyConditions, absences, err := NormalizeNumeric(batch, []Point{requestedPoint})
	if err != nil {
		return forecast.NumericForecast{}, err
	}
	if len(values) == 0 && len(skyConditions) == 0 && len(absences) == 0 {
		return forecast.NumericForecast{}, fmt.Errorf("meteosix: normalized response contains no values")
	}
	modelRun, err := normalizedModelRun(values, skyConditions)
	if err != nil {
		return forecast.NumericForecast{}, err
	}

	return forecast.NumericForecast{
		Model:         wrfModel,
		Grid:          wrf1KmGrid,
		ModelRun:      modelRun,
		RawResponse:   batch.RawResponse,
		Values:        values,
		SkyConditions: skyConditions,
		Absences:      absences,
	}, nil
}

// normalizedModelRun proves every successful value/sky condition agrees on
// one ModelRun and returns it, or the zero time.Time when none exist (a
// response that is entirely absences never confirms a run instant).
func normalizedModelRun(values []forecast.NumericValue, skyConditions []forecast.SkyCondition) (time.Time, error) {
	var modelRun time.Time
	set := func(candidateRun time.Time) error {
		if modelRun.IsZero() {
			modelRun = candidateRun
			return nil
		}
		if !modelRun.Equal(candidateRun) {
			return fmt.Errorf("meteosix: normalized response has inconsistent run identity")
		}
		return nil
	}

	for _, value := range values {
		if err := set(value.ModelRun); err != nil {
			return time.Time{}, err
		}
	}
	for _, condition := range skyConditions {
		if err := set(condition.ModelRun); err != nil {
			return time.Time{}, err
		}
	}
	return modelRun, nil
}
