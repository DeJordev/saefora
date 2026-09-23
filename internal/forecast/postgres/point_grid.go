package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// ErrPointGridNormalization reports a failed PostGIS projection without
// exposing the input point or database details.
var ErrPointGridNormalization = errors.New("forecast: point could not be normalized")

// PointGridNormalizer implements the forecast point-grid contract with PostGIS.
type PointGridNormalizer struct {
	queries *generated.Queries
}

// NewPointGridNormalizer builds a PostGIS-backed point-grid normalizer.
func NewPointGridNormalizer(db generated.DBTX) *PointGridNormalizer {
	return &PointGridNormalizer{queries: generated.New(db)}
}

// Normalize validates a transient WGS 84 point and returns its EPSG:25829
// 500 m cell identity and WGS 84 centre. It does not retain or log the input.
func (n *PointGridNormalizer) Normalize(ctx context.Context, point forecast.Point) (forecast.PointGridCell, error) {
	if err := forecast.ValidatePointInput(point); err != nil {
		return forecast.PointGridCell{}, err
	}

	row, err := n.queries.NormalizeForecastPointGrid(ctx, generated.NormalizeForecastPointGridParams{
		Latitude: point.Latitude, Longitude: point.Longitude,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return forecast.PointGridCell{}, forecast.ErrInvalidPoint
	}
	if err != nil {
		return forecast.PointGridCell{}, pointGridNormalizationError{cause: err}
	}
	center := forecast.Point{Latitude: row.CenterLatitude, Longitude: row.CenterLongitude}
	if err := forecast.ValidatePointInput(center); err != nil {
		return forecast.PointGridCell{}, forecast.ErrInvalidPoint
	}
	return forecast.PointGridCell{
		EastingIndex: row.EastingIndex, NorthingIndex: row.NorthingIndex, Center: center,
	}, nil
}

type pointGridNormalizationError struct{ cause error }

func (e pointGridNormalizationError) Error() string { return ErrPointGridNormalization.Error() }
func (e pointGridNormalizationError) Unwrap() error { return e.cause }
func (e pointGridNormalizationError) Is(target error) bool {
	return target == ErrPointGridNormalization
}
