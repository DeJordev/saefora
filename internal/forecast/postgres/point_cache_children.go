package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

func storePointGenerationChildren(ctx context.Context, queries *generated.Queries, id int64, generation forecast.PointGeneration) error {
	if err := storePointNumericChildren(ctx, queries, id, generation); err != nil {
		return err
	}
	if err := storePointSolarChildren(ctx, queries, id, generation); err != nil {
		return err
	}
	return storePointRawResponses(ctx, queries, id, generation.RawResponses)
}

func storePointNumericChildren(ctx context.Context, queries *generated.Queries, id int64, generation forecast.PointGeneration) error {
	for _, value := range generation.Values {
		if err := queries.InsertForecastPointValue(ctx, generated.InsertForecastPointValueParams{
			GenerationID: id, ValidInstant: toTimestamptz(value.ValidInstant),
			Variable: string(value.Variable), Unit: string(value.Unit), Value: value.Value,
			EffectiveLatitude: value.EffectivePoint.Latitude, EffectiveLongitude: value.EffectivePoint.Longitude,
			SourceField: value.Provenance.SourceField, SourceVersion: value.Provenance.SourceVersion,
		}); err != nil {
			return pointCacheStorageError{cause: err}
		}
	}
	for _, absence := range generation.Absences {
		if err := queries.InsertForecastPointValueAbsence(ctx, generated.InsertForecastPointValueAbsenceParams{
			GenerationID: id, ValidInstant: toTimestamptz(absence.ValidInstant),
			SourceField: absence.SourceField, Cause: string(absence.Cause), Detail: absence.Detail,
		}); err != nil {
			return pointCacheStorageError{cause: err}
		}
	}
	return nil
}

func storePointSolarChildren(ctx context.Context, queries *generated.Queries, id int64, generation forecast.PointGeneration) error {
	for _, day := range generation.SolarDays {
		if err := queries.InsertForecastPointSolarDay(ctx, generated.InsertForecastPointSolarDayParams{
			GenerationID: id, CivilDate: toDate(day.Date), Sunrise: toTimestamptz(day.Sunrise),
			SolarNoon: toTimestamptz(day.SolarNoon), Sunset: toTimestamptz(day.Sunset),
			DurationSeconds: int32(day.Duration / time.Second),
			SourceField:     day.Provenance.SourceField, SourceVersion: day.Provenance.SourceVersion,
		}); err != nil {
			return pointCacheStorageError{cause: err}
		}
	}
	for _, absence := range generation.SolarAbsences {
		if err := queries.InsertForecastPointSolarAbsence(ctx, generated.InsertForecastPointSolarAbsenceParams{
			GenerationID: id, CivilDate: toDate(absence.Date), Cause: string(absence.Cause), Detail: absence.Detail,
		}); err != nil {
			return pointCacheStorageError{cause: err}
		}
	}
	return nil
}

func storePointRawResponses(ctx context.Context, queries *generated.Queries, id int64, responses []forecast.PointRawResponse) error {
	for _, response := range responses {
		compressed, err := compressRawResponse(response.Response)
		if err != nil {
			return pointCacheStorageError{cause: err}
		}
		if err := queries.InsertForecastPointRawResponse(ctx, generated.InsertForecastPointRawResponseParams{
			GenerationID: id, RetrievedAt: toTimestamptz(response.RetrievedAt), CompressedResponse: compressed,
		}); err != nil {
			return pointCacheStorageError{cause: err}
		}
	}
	return nil
}

func readPointGenerationChildren(ctx context.Context, queries *generated.Queries, header generated.GetForecastPointGenerationRow, cell forecast.PointGridCell) (forecast.PointGeneration, error) {
	generation := forecast.PointGeneration{RunID: forecast.RunID(header.RunID), Cell: cell}
	if err := readPointNumericChildren(ctx, queries, header, &generation); err != nil {
		return forecast.PointGeneration{}, err
	}
	if err := readPointSolarChildren(ctx, queries, header.ID, &generation); err != nil {
		return forecast.PointGeneration{}, err
	}
	if err := readPointRawResponses(ctx, queries, header.ID, &generation); err != nil {
		return forecast.PointGeneration{}, err
	}
	if generation.RunID <= 0 {
		return forecast.PointGeneration{}, fmt.Errorf("invalid point cache generation identity")
	}
	return generation, nil
}

// readPointNumericChildren appends header's values and absences to
// generation, restoring the run identity and requested point they share.
func readPointNumericChildren(ctx context.Context, queries *generated.Queries, header generated.GetForecastPointGenerationRow, generation *forecast.PointGeneration) error {
	center := generation.Cell.Center
	valueRows, err := queries.ListForecastPointValues(ctx, header.ID)
	if err != nil {
		return pointCacheStorageError{cause: err}
	}
	for _, row := range valueRows {
		generation.Values = append(generation.Values, forecast.NumericValue{
			Model: header.Model, Grid: header.Grid, ModelRun: header.ModelRun.Time.UTC(), ValidInstant: row.ValidInstant.Time.UTC(),
			Variable: forecast.CanonicalVariable(row.Variable), Unit: forecast.Unit(row.Unit), Value: row.Value,
			RequestedPoint: center,
			EffectivePoint: forecast.Point{Latitude: row.EffectiveLatitude, Longitude: row.EffectiveLongitude},
			Provenance:     forecast.Provenance{SourceField: row.SourceField, SourceVersion: row.SourceVersion},
		})
	}
	absenceRows, err := queries.ListForecastPointValueAbsences(ctx, header.ID)
	if err != nil {
		return pointCacheStorageError{cause: err}
	}
	for _, row := range absenceRows {
		generation.Absences = append(generation.Absences, forecast.NumericAbsence{
			Cause: forecast.AbsenceCause(row.Cause), SourceField: row.SourceField,
			RequestedPoint: center, ValidInstant: row.ValidInstant.Time.UTC(), Detail: row.Detail,
		})
	}
	return nil
}

func readPointSolarChildren(ctx context.Context, queries *generated.Queries, id int64, generation *forecast.PointGeneration) error {
	center := generation.Cell.Center
	solarRows, err := queries.ListForecastPointSolarDays(ctx, id)
	if err != nil {
		return pointCacheStorageError{cause: err}
	}
	for _, row := range solarRows {
		generation.SolarDays = append(generation.SolarDays, forecast.SolarDay{
			Point: center, Date: fromReadDate(row.CivilDate), Sunrise: row.Sunrise.Time.UTC(),
			SolarNoon: row.SolarNoon.Time.UTC(), Sunset: row.Sunset.Time.UTC(),
			Duration:   time.Duration(row.DurationSeconds) * time.Second,
			Provenance: forecast.Provenance{SourceField: row.SourceField, SourceVersion: row.SourceVersion},
		})
	}
	solarAbsenceRows, err := queries.ListForecastPointSolarAbsences(ctx, id)
	if err != nil {
		return pointCacheStorageError{cause: err}
	}
	for _, row := range solarAbsenceRows {
		generation.SolarAbsences = append(generation.SolarAbsences, forecast.SolarAbsence{
			Cause: forecast.AbsenceCause(row.Cause), Point: center,
			Date: fromReadDate(row.CivilDate), Detail: row.Detail,
		})
	}
	return nil
}

func readPointRawResponses(ctx context.Context, queries *generated.Queries, id int64, generation *forecast.PointGeneration) error {
	rawRows, err := queries.ListForecastPointRawResponses(ctx, id)
	if err != nil {
		return pointCacheStorageError{cause: err}
	}
	for _, row := range rawRows {
		response, err := decompressRawResponse(row.CompressedResponse)
		if err != nil {
			return pointCacheStorageError{cause: err}
		}
		generation.RawResponses = append(generation.RawResponses, forecast.PointRawResponse{
			RetrievedAt: row.RetrievedAt.Time.UTC(), Response: response,
		})
	}
	return nil
}
