package postgres

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/DeJordev/saefora/internal/forecast"
)

func TestPointGridNormalizerRejectsInvalidInputBeforeDatabaseIO(t *testing.T) {
	normalizer := NewPointGridNormalizer(nil)
	_, err := normalizer.Normalize(context.Background(), forecast.Point{Latitude: 42.5, Longitude: math.Inf(1)})
	if !errors.Is(err, forecast.ErrInvalidPoint) {
		t.Fatalf("Normalize() error = %v, want ErrInvalidPoint", err)
	}
}

func TestPointGridNormalizerSafelyReturnsProjectionFailure(t *testing.T) {
	cause := errors.New("transform input coordinate 42.5,-8.5 failed: private SQL detail")
	normalizer := NewPointGridNormalizer(failedPointGridDB{
		err: cause,
	})
	_, err := normalizer.Normalize(context.Background(), forecast.Point{Latitude: 42.5, Longitude: -8.5})
	if !errors.Is(err, ErrPointGridNormalization) {
		t.Fatalf("Normalize() error = %v, want ErrPointGridNormalization", err)
	}
	if err.Error() != ErrPointGridNormalization.Error() {
		t.Fatalf("Normalize() exposed failure details: %v", err)
	}
	if errors.Unwrap(err) != cause {
		t.Fatal("Normalize() did not preserve the cause for internal diagnosis")
	}
}

func TestPointGridNormalizerRejectsNonFiniteProjectionAsInvalidPoint(t *testing.T) {
	normalizer := NewPointGridNormalizer(failedPointGridDB{err: pgx.ErrNoRows})
	_, err := normalizer.Normalize(context.Background(), forecast.Point{Latitude: 42.5, Longitude: -8.5})
	if !errors.Is(err, forecast.ErrInvalidPoint) {
		t.Fatalf("Normalize() error = %v, want ErrInvalidPoint", err)
	}
	if errors.Is(err, ErrPointGridNormalization) {
		t.Fatal("Normalize() classified an unprojectable point as an infrastructure failure")
	}
	if err.Error() != forecast.ErrInvalidPoint.Error() {
		t.Fatalf("Normalize() exposed failure details: %v", err)
	}
}

type failedPointGridDB struct{ err error }

func (failedPointGridDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	panic("unexpected Exec")
}
func (failedPointGridDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("unexpected Query")
}
func (db failedPointGridDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return failedPointGridRow{err: db.err}
}

type failedPointGridRow struct{ err error }

func (row failedPointGridRow) Scan(...any) error { return row.err }
