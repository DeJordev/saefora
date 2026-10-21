// Package eligibility decides whether one selected coordinate lies in Galicia
// under the pinned official boundary. A point is inside when the boundary
// covers it, including exactly on an edge or vertex; there is no buffer,
// review band, tolerance or relocation. The route catalogue's 40 m review
// semantics do not apply here.
package eligibility

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync/atomic"

	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/galiciaboundary"
)

// Outcome is the eligibility of a selected coordinate.
type Outcome string

const (
	// Inside means the official boundary covers the selected coordinate.
	Inside Outcome = "inside"
	// Outside means the official boundary does not cover the selected coordinate.
	Outside Outcome = "outside"
)

// ErrUnavailable reports that eligibility could not be decided: the pinned
// boundary is missing, corrupt, invalid or empty, or PostgreSQL failed or the
// context ended. It is never an Outside outcome. The cause stays wrapped, so
// callers can still recognize their own cancellation.
var ErrUnavailable = errors.New("galicia eligibility is unavailable")

var errInvalidCoordinate = errors.New("coordinate is outside WGS 84 bounds")

// Result reports the outcome and the boundary edition that decided it.
type Result struct {
	Outcome         Outcome
	BoundaryEdition string
}

// Querier runs one PostGIS query; a *pgxpool.Pool satisfies it.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// The point is read as ETRS89 (EPSG:4258) without transformation: the
// WGS 84 drift is below 1 m, and reprojecting would bend the source edges.
// The parts are not dissolved, because the pinned geometry is already valid
// and a per-request union costs seconds. Until one call proves validity, the
// CASE checks it in the same round trip; CASE fixes the evaluation order.
const coverageQuery = `
WITH boundary AS MATERIALIZED (
    SELECT ST_GeomFromWKB($1::bytea, 4258) AS geom
)
SELECT CASE WHEN $4::boolean THEN true
            ELSE ST_IsValid(geom) AND NOT ST_IsEmpty(geom) END,
       ST_Covers(geom, ST_SetSRID(ST_MakePoint($2::float8, $3::float8), 4258))
FROM boundary
`

// Validator checks selected coordinates against the pinned boundary. It is
// safe for concurrent use and proves the geometry valid once per process.
type Validator struct {
	db            Querier
	boundary      []byte
	loadErr       error
	validityKnown atomic.Bool
}

// New returns a Validator over db. A boundary that fails to load is reported
// as ErrUnavailable by every Validate call rather than here, so composition
// does not fail and each request receives the same safe failure.
func New(db Querier) *Validator {
	return newValidator(db, galiciaboundary.Load)
}

func newValidator(db Querier, load func() ([]byte, error)) *Validator {
	boundary, err := load()
	return &Validator{db: db, boundary: boundary, loadErr: err}
}

// Validate decides whether the selected WGS 84 coordinate lies in Galicia.
// The caller must pass finite, in-range degrees; any other input is an error
// that is neither an outcome nor ErrUnavailable. Errors never contain the
// coordinate.
func (v *Validator) Validate(ctx context.Context, longitude, latitude float64) (Result, error) {
	if !inRange(longitude, 180) || !inRange(latitude, 90) {
		return Result{}, errInvalidCoordinate
	}
	if v.loadErr != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrUnavailable, v.loadErr)
	}
	var valid, covered bool
	err := v.db.QueryRow(ctx, coverageQuery, v.boundary, longitude, latitude, v.validityKnown.Load()).
		Scan(&valid, &covered)
	if err != nil {
		return Result{}, fmt.Errorf("%w: query boundary coverage: %w", ErrUnavailable, err)
	}
	if !valid {
		return Result{}, fmt.Errorf("%w: pinned boundary is invalid or empty", ErrUnavailable)
	}
	v.validityKnown.Store(true)
	result := Result{Outcome: Outside, BoundaryEdition: galiciaboundary.Edition}
	if covered {
		result.Outcome = Inside
	}
	return result, nil
}

func inRange(value, limit float64) bool {
	return !math.IsNaN(value) && value >= -limit && value <= limit
}
