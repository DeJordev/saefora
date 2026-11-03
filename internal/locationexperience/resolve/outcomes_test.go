package resolve

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

var galicianPoint = hiking.Coordinate{Latitude: 42.88, Longitude: -8.54}

func populationFailure(err error) populationsFunc {
	return func(context.Context, string) (locationexperience.Population, error) {
		return locationexperience.Population{}, err
	}
}

func itemFailure(err error) itemsFunc {
	return func(context.Context, string) (locationexperience.NGBEItem, error) {
		return locationexperience.NGBEItem{}, err
	}
}

func TestResolvePopulationOutcomes(t *testing.T) {
	operational := errors.New("cartociudad find unavailable: status 502")
	tests := []struct {
		name   string
		source populationsFunc
		want   error
	}{
		{"absent population", populationFailure(locationexperience.ErrSourceItemNotFound), locationexperience.ErrResultUnavailable},
		{"invalid source item", populationFailure(fmt.Errorf("%w: identity", locationexperience.ErrInvalidSourceItem)), locationexperience.ErrResultUnavailable},
		{"operational failure", populationFailure(operational), locationexperience.ErrResolutionUnavailable},
		{"another identifier", populationReply(locationexperience.Population{ID: "2", Name: "Noia", Point: galicianPoint}), locationexperience.ErrResultUnavailable},
		{"missing name", populationReply(locationexperience.Population{ID: "1", Point: galicianPoint}), locationexperience.ErrResultUnavailable},
		{"blank name", populationReply(locationexperience.Population{ID: "1", Name: " \t", Point: galicianPoint}), locationexperience.ErrResultUnavailable},
		{"placeholder point", populationReply(locationexperience.Population{ID: "1", Name: "Noia"}), locationexperience.ErrResultUnavailable},
		{"latitude out of range", populationReply(locationexperience.Population{ID: "1", Name: "Noia", Point: hiking.Coordinate{Latitude: 90.5, Longitude: -8}}), locationexperience.ErrResultUnavailable},
		{"longitude out of range", populationReply(locationexperience.Population{ID: "1", Name: "Noia", Point: hiking.Coordinate{Latitude: 42, Longitude: -180.5}}), locationexperience.ErrResultUnavailable},
		{"non-finite latitude", populationReply(locationexperience.Population{ID: "1", Name: "Noia", Point: hiking.Coordinate{Latitude: math.NaN(), Longitude: -8}}), locationexperience.ErrResultUnavailable},
		{"infinite longitude", populationReply(locationexperience.Population{ID: "1", Name: "Noia", Point: hiking.Coordinate{Latitude: 42, Longitude: math.Inf(-1)}}), locationexperience.ErrResultUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(tt.source, unusedItems(t)).Resolve(context.Background(), populationSelection("1"))

			assertFailure(t, got, err, tt.want)
		})
	}
}

func TestResolveNGBEOutcomes(t *testing.T) {
	operational := errors.New("ngbe item unavailable: response too large")
	item := func(code, name string, point hiking.Coordinate) itemsFunc {
		return itemReply(locationexperience.NGBEItem{ID: "7", Code: code, Name: name, Point: point})
	}
	tests := []struct {
		name   string
		source itemsFunc
		want   error
	}{
		{"absent item", itemFailure(fmt.Errorf("ngbe item not found: %w", locationexperience.ErrSourceItemNotFound)), locationexperience.ErrResultUnavailable},
		{"invalid item", itemFailure(fmt.Errorf("invalid ngbe item: %w", locationexperience.ErrInvalidSourceItem)), locationexperience.ErrResultUnavailable},
		{"operational failure", itemFailure(operational), locationexperience.ErrResolutionUnavailable},
		{"another identifier", itemReply(locationexperience.NGBEItem{ID: "70", Code: "4.1", Name: "Pindo", Point: galicianPoint}), locationexperience.ErrResultUnavailable},
		{"missing name", item("4.1", "", galicianPoint), locationexperience.ErrResultUnavailable},
		{"placeholder point", item("4.1", "Pindo", hiking.Coordinate{}), locationexperience.ErrResultUnavailable},
		{"non-finite point", item("4.1", "Pindo", hiking.Coordinate{Latitude: 42, Longitude: math.NaN()}), locationexperience.ErrResultUnavailable},
		{"excluded class", item("2.2.1", "Pindo", galicianPoint), locationexperience.ErrResultUnavailable},
		{"unknown class", item("9.1", "Pindo", galicianPoint), locationexperience.ErrResultUnavailable},
		{"malformed class", item("04.1", "Pindo", galicianPoint), locationexperience.ErrResultUnavailable},
		{"missing class", item("", "Pindo", galicianPoint), locationexperience.ErrResultUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(unusedPopulations(t), tt.source).Resolve(context.Background(), ngbeSelection("7"))

			assertFailure(t, got, err, tt.want)
		})
	}
}

func TestResolvePreservesTheSanitizedOperationalCause(t *testing.T) {
	cause := errors.New("ngbe item unavailable: status 503")

	_, err := New(unusedPopulations(t), itemFailure(cause)).Resolve(context.Background(), ngbeSelection("7"))

	if !errors.Is(err, locationexperience.ErrResolutionUnavailable) || !errors.Is(err, cause) {
		t.Fatalf("Resolve() error = %v; want ErrResolutionUnavailable wrapping the source cause", err)
	}
}

func TestResolveFailuresNeverNameTheSelection(t *testing.T) {
	const id = "987654321"
	tests := []struct {
		name  string
		items itemsFunc
	}{
		{"operational failure", itemFailure(errors.New("ngbe item unavailable: request"))},
		{"absent item", itemFailure(locationexperience.ErrSourceItemNotFound)},
		{"another identifier", itemReply(locationexperience.NGBEItem{ID: id + "0", Code: "4.1", Name: "Sentinela", Point: galicianPoint})},
		{"excluded class", itemReply(locationexperience.NGBEItem{ID: id, Code: "3.1", Name: "Sentinela", Point: hiking.Coordinate{Latitude: 42.7654321, Longitude: -8}})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(unusedPopulations(t), tt.items).Resolve(context.Background(), ngbeSelection(id))

			exposed := fmt.Sprintf("%v %+v %#v %#v", err, err, err, got)
			for _, sentinel := range []string{id, "Sentinela", "42.7654321"} {
				if strings.Contains(exposed, sentinel) {
					t.Errorf("failure exposes %q: %s", sentinel, exposed)
				}
			}
		})
	}
}

// assertFailure checks a failed resolution: the wanted outcome, never the
// other outcome, and no accompanying result.
func assertFailure(t *testing.T, got locationexperience.GeographicNameResolution, err, want error) {
	t.Helper()
	outcomes := []error{locationexperience.ErrResultUnavailable, locationexperience.ErrResolutionUnavailable, locationexperience.ErrInvalidResolution}
	for _, outcome := range outcomes {
		if errors.Is(err, outcome) != (outcome == want) {
			t.Fatalf("Resolve() error = %v; want only %v", err, want)
		}
	}
	if got != (locationexperience.GeographicNameResolution{}) {
		t.Fatalf("Resolve() result = %+v; want zero on failure", got)
	}
}
