package targeteval

import (
	"fmt"

	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
)

func translate(snapshot reads.Snapshot, request hiking.Request) (hiking.Forecast, error) {
	input := hiking.Forecast{Model: snapshot.Model, Grid: snapshot.Grid, ModelRun: snapshot.ModelRun,
		Points: make([]hiking.PointForecast, len(request.Points))}
	seriesByID := make(map[hiking.TargetRevisionID]reads.Series, len(snapshot.Series))
	for _, series := range snapshot.Series {
		seriesByID[hiking.TargetRevisionID(series.TargetRevision)] = series
	}
	for i, point := range request.Points {
		series, ok := seriesByID[point.TargetRevision]
		if !ok {
			return hiking.Forecast{}, fmt.Errorf("read current hiking forecast: missing target revision series")
		}
		input.Points[i] = hiking.PointForecast{
			Reference: hiking.PointReference{Source: hiking.SourceTargetRevision,
				TargetRevision: point.TargetRevision,
				Coordinate:     hiking.Coordinate{Latitude: series.RequestedPoint.Latitude, Longitude: series.RequestedPoint.Longitude}},
			Altitude: point.Altitude,
		}
		for _, value := range series.Values {
			if value.Variable == "air_temperature" {
				input.Points[i].Values = append(input.Points[i].Values, hiking.Value{
					Variable: hiking.VariableTemperature, Instant: value.ValidInstant, Value: value.Value,
				})
			}
		}
	}
	return input, nil
}
