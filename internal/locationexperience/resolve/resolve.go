// Package resolve resolves one explicitly selected geographic-name candidate
// into its current source metadata and representative point. It reads one
// source item, rechecks what the source returned and stops there: it never
// checks Galicia eligibility, evaluates a forecast or stores anything, so the
// resolved point still needs the later confirmation's own eligibility check.
package resolve

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbeclassification"
)

// resolutionBudget bounds one whole resolution, rechecks included; an
// earlier caller deadline wins.
const resolutionBudget = 3 * time.Second

// errBudgetExpired is the private cause of a resolution whose own budget ran
// out. It is deliberately not a context error, so it is never mistaken for
// the caller's cancellation or deadline.
var errBudgetExpired = errors.New("resolution budget expired")

// Resolver resolves one selection at a time through the source it names. It
// is safe for concurrent use and does not bound how many resolutions run at
// once.
type Resolver struct {
	populations locationexperience.PopulationSource
	items       locationexperience.NGBEItemSource
	// withBudget derives the resolution's own budget; tests expire it on
	// demand.
	withBudget func(context.Context) (context.Context, context.CancelFunc)
}

// New returns a Resolver reading CartoCiudad populations and official NGBE
// items from the given sources.
func New(populations locationexperience.PopulationSource, items locationexperience.NGBEItemSource) *Resolver {
	return &Resolver{
		populations: populations,
		items:       items,
		withBudget: func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, resolutionBudget)
		},
	}
}

// Resolve reads the selected item from its source with exactly one request
// and returns it once its identity, name, point and, for NGBE, admitted class
// are rechecked. A usable point outside Galicia resolves.
//
// An invalid selection is ErrInvalidResolution and an already ended caller
// context its own error, both before any request. An absent or unusable item
// is ErrResultUnavailable; a source failure or the expiry of the resolution's
// own budget is ErrResolutionUnavailable, wrapping the source's sanitized
// cause. The caller's cancellation or deadline always returns the context's
// own error, even after a late success. No result accompanies an error, and
// no failure names the selection. Resolve logs nothing.
func (r *Resolver) Resolve(ctx context.Context, selection locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
	if err := selection.Validate(); err != nil {
		return locationexperience.GeographicNameResolution{}, err
	}
	if err := ctx.Err(); err != nil {
		return locationexperience.GeographicNameResolution{}, err
	}
	budget, cancel := r.withBudget(ctx)
	defer cancel()

	resolution, err := r.read(budget, selection)
	if err := ctx.Err(); err != nil {
		return locationexperience.GeographicNameResolution{}, err
	}
	if budget.Err() != nil {
		return locationexperience.GeographicNameResolution{}, fmt.Errorf("%w: %w", locationexperience.ErrResolutionUnavailable, errBudgetExpired)
	}
	if err != nil {
		return locationexperience.GeographicNameResolution{}, err
	}
	return resolution, nil
}

// read dispatches the validated selection to the one source it names.
func (r *Resolver) read(ctx context.Context, selection locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
	if selection.Source == locationexperience.SourceNGBE {
		item, err := r.items.Item(ctx, selection.ID)
		if err != nil {
			return locationexperience.GeographicNameResolution{}, sourceFailure(err)
		}
		return ngbeResolution(selection.ID, item)
	}
	population, err := r.populations.Population(ctx, selection.ID)
	if err != nil {
		return locationexperience.GeographicNameResolution{}, sourceFailure(err)
	}
	return populationResolution(selection.ID, population)
}

// sourceFailure maps a source error: semantic absence is an unavailable
// result, anything else an unavailable resolution.
func sourceFailure(err error) error {
	if errors.Is(err, locationexperience.ErrSourceItemNotFound) || errors.Is(err, locationexperience.ErrInvalidSourceItem) {
		return fmt.Errorf("%w: %w", locationexperience.ErrResultUnavailable, err)
	}
	return fmt.Errorf("%w: %w", locationexperience.ErrResolutionUnavailable, err)
}

func populationResolution(id string, population locationexperience.Population) (locationexperience.GeographicNameResolution, error) {
	if err := recheck(id, population.ID, population.Name, population.Point.Latitude, population.Point.Longitude); err != nil {
		return locationexperience.GeographicNameResolution{}, err
	}
	return locationexperience.GeographicNameResolution{
		Source:       locationexperience.SourceCartoCiudadPopulation,
		ID:           population.ID,
		Name:         population.Name,
		Municipality: population.Municipality,
		Province:     population.Province,
		Coordinate:   population.Point,
	}, nil
}

// ngbeResolution keeps only the official item: an NGBE item carries no
// municipality or province, so none is reported.
func ngbeResolution(id string, item locationexperience.NGBEItem) (locationexperience.GeographicNameResolution, error) {
	if err := recheck(id, item.ID, item.Name, item.Point.Latitude, item.Point.Longitude); err != nil {
		return locationexperience.GeographicNameResolution{}, err
	}
	if ngbeclassification.Classify(item.Code) != ngbeclassification.Permitted {
		return locationexperience.GeographicNameResolution{}, fmt.Errorf("%w: class", locationexperience.ErrResultUnavailable)
	}
	return locationexperience.GeographicNameResolution{
		Source:     locationexperience.SourceNGBE,
		ID:         item.ID,
		Name:       item.Name,
		NGBECode:   item.Code,
		Coordinate: item.Point,
	}, nil
}

// recheck rejects a returned item that is not the selected one, has no name
// or has no usable point, naming only the failed rule.
func recheck(selectedID, id, name string, latitude, longitude float64) error {
	switch {
	case id != selectedID:
		return fmt.Errorf("%w: identity", locationexperience.ErrResultUnavailable)
	case strings.TrimSpace(name) == "":
		return fmt.Errorf("%w: name", locationexperience.ErrResultUnavailable)
	case !usablePoint(latitude, longitude):
		return fmt.Errorf("%w: point", locationexperience.ErrResultUnavailable)
	}
	return nil
}

// usablePoint reports a finite WGS 84 point other than the 0,0 placeholder;
// a zero in only one axis is a real point. NaN fails every comparison.
func usablePoint(latitude, longitude float64) bool {
	inRange := math.Abs(latitude) <= 90 && math.Abs(longitude) <= 180
	return inRange && (latitude != 0 || longitude != 0)
}
