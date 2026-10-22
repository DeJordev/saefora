package publicapi

import (
	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
)

func forecastRun(result hiking.Result) (api.ForecastRun, error) {
	warnings, err := mapAll(result.Warnings, func(w hiking.ResultWarning) (api.RunWarning, error) {
		if w.Code != hiking.WarningStaleRun {
			return api.RunWarning{}, defect("run warning %q", w.Code)
		}
		return api.RunWarning{Code: api.StaleRun, AgeSeconds: w.Age.Seconds()}, nil
	})
	return api.ForecastRun{
		Model: result.Model, Grid: result.Grid, ReferenceTime: result.ModelRun.UTC(),
		RunAgeSeconds: result.RunAge.Seconds(), Warnings: warnings,
	}, err
}

// forecastPoint requires exactly the single ad-hoc point a location
// evaluates, at position 0, so no monitored target or other point is ever
// presented as the selected location. Its normalized and effective
// coordinates are copied even when they lie outside Galicia.
func forecastPoint(results []hiking.PointResult) (api.LocationForecastPoint, error) {
	if len(results) != 1 {
		return api.LocationForecastPoint{}, defect("%d evaluated points for one location", len(results))
	}
	result := results[0]
	reference := result.Reference
	if result.Order != 0 || reference.Source != hiking.SourceCoordinate || reference.TargetRevision != 0 {
		return api.LocationForecastPoint{}, defect("evaluated point is not the location's ad-hoc point")
	}
	normalized, err := coordinate(reference.Coordinate)
	if err != nil {
		return api.LocationForecastPoint{}, err
	}
	effective, err := mapAll(result.EffectivePoints, effectivePoint)
	return api.LocationForecastPoint{ForecastCoordinate: normalized, EffectivePoints: effective}, err
}

func effectivePoint(point hiking.EffectivePoint) (api.EffectiveForecastPoint, error) {
	variable := api.EffectiveForecastPointVariable(point.Variable)
	if !variable.Valid() {
		return api.EffectiveForecastPoint{}, defect("effective point variable %q", point.Variable)
	}
	c, err := coordinate(point.Coordinate)
	return api.EffectiveForecastPoint{Variable: variable, Coordinate: c}, err
}

// coordinate rejects values outside WGS 84 ranges, including NaN, without
// naming the value.
func coordinate(c hiking.Coordinate) (api.Coordinate, error) {
	if !(c.Latitude >= -90 && c.Latitude <= 90 && c.Longitude >= -180 && c.Longitude <= 180) {
		return api.Coordinate{}, defect("coordinate outside WGS 84 ranges")
	}
	return api.Coordinate{Latitude: c.Latitude, Longitude: c.Longitude}, nil
}

// mapAll projects every item in order and never returns a nil slice, so an
// empty list encodes as [] rather than null.
func mapAll[S, T any](items []S, project func(S) (T, error)) ([]T, error) {
	projected := make([]T, 0, len(items))
	for _, item := range items {
		value, err := project(item)
		if err != nil {
			return nil, err
		}
		projected = append(projected, value)
	}
	return projected, nil
}
