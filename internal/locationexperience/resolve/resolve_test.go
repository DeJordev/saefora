package resolve

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

type populationsFunc func(context.Context, string) (locationexperience.Population, error)

func (f populationsFunc) Population(ctx context.Context, id string) (locationexperience.Population, error) {
	return f(ctx, id)
}

type itemsFunc func(context.Context, string) (locationexperience.NGBEItem, error)

func (f itemsFunc) Item(ctx context.Context, id string) (locationexperience.NGBEItem, error) {
	return f(ctx, id)
}

func unusedPopulations(t *testing.T) populationsFunc {
	return func(context.Context, string) (locationexperience.Population, error) {
		t.Error("unexpected population request")
		return locationexperience.Population{}, nil
	}
}

func unusedItems(t *testing.T) itemsFunc {
	return func(context.Context, string) (locationexperience.NGBEItem, error) {
		t.Error("unexpected NGBE item request")
		return locationexperience.NGBEItem{}, nil
	}
}

func populationReply(p locationexperience.Population) populationsFunc {
	return func(context.Context, string) (locationexperience.Population, error) { return p, nil }
}

func itemReply(item locationexperience.NGBEItem) itemsFunc {
	return func(context.Context, string) (locationexperience.NGBEItem, error) { return item, nil }
}

func populationSelection(id string) locationexperience.GeographicNameSelection {
	return locationexperience.GeographicNameSelection{Source: locationexperience.SourceCartoCiudadPopulation, ID: id}
}

func ngbeSelection(id string) locationexperience.GeographicNameSelection {
	return locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: id}
}

func TestResolveReturnsTheSelectedPopulation(t *testing.T) {
	var requested []string
	populations := populationsFunc(func(_ context.Context, id string) (locationexperience.Population, error) {
		requested = append(requested, id)
		return locationexperience.Population{
			ID: "15078:Pob_1", Name: "Santiago", Municipality: "Santiago de Compostela", Province: "A Coruña",
			Point: hiking.Coordinate{Latitude: 42.88, Longitude: -8.54},
		}, nil
	})

	got, err := New(populations, unusedItems(t)).Resolve(context.Background(), populationSelection("15078:Pob_1"))

	want := locationexperience.GeographicNameResolution{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "15078:Pob_1", Name: "Santiago",
		Municipality: "Santiago de Compostela", Province: "A Coruña",
		Coordinate: hiking.Coordinate{Latitude: 42.88, Longitude: -8.54},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Resolve() = %+v, %v; want %+v, nil", got, err, want)
	}
	if !reflect.DeepEqual(requested, []string{"15078:Pob_1"}) {
		t.Fatalf("population requests = %q, want exactly the selected identifier once", requested)
	}
}

func TestResolveReturnsTheSelectedOfficialNGBEItem(t *testing.T) {
	var requested []string
	items := itemsFunc(func(_ context.Context, id string) (locationexperience.NGBEItem, error) {
		requested = append(requested, id)
		return locationexperience.NGBEItem{
			ID: "00012345", Code: "4.1.1", Name: "Monte Pindo",
			Point: hiking.Coordinate{Latitude: 42.89, Longitude: -9.13},
		}, nil
	})

	got, err := New(unusedPopulations(t), items).Resolve(context.Background(), ngbeSelection("00012345"))

	want := locationexperience.GeographicNameResolution{
		Source: locationexperience.SourceNGBE, ID: "00012345", Name: "Monte Pindo", NGBECode: "4.1.1",
		Coordinate: hiking.Coordinate{Latitude: 42.89, Longitude: -9.13},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Resolve() = %+v, %v; want %+v, nil", got, err, want)
	}
	if !reflect.DeepEqual(requested, []string{"00012345"}) {
		t.Fatalf("NGBE item requests = %q, want exactly the selected identifier once", requested)
	}
}

func TestResolveRefusesAnInvalidSelectionBeforeAnyRequest(t *testing.T) {
	tests := []struct {
		name      string
		selection locationexperience.GeographicNameSelection
	}{
		{"zero value", locationexperience.GeographicNameSelection{}},
		{"unknown source", locationexperience.GeographicNameSelection{Source: "elsewhere", ID: "1"}},
		{"population identifier with a path", populationSelection("../1")},
		{"population identifier too long", populationSelection(strings.Repeat("a", 65))},
		{"untrimmed population identifier", populationSelection(" 1")},
		{"non-numeric NGBE item", ngbeSelection("12a")},
		{"NGBE item too long", ngbeSelection(strings.Repeat("1", 21))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(unusedPopulations(t), unusedItems(t)).Resolve(context.Background(), tt.selection)

			if !errors.Is(err, locationexperience.ErrInvalidResolution) || got != (locationexperience.GeographicNameResolution{}) {
				t.Fatalf("Resolve() = %+v, %v; want zero, ErrInvalidResolution", got, err)
			}
		})
	}
}

func TestResolveKeepsAUsablePointOutsideGalicia(t *testing.T) {
	madrid := hiking.Coordinate{Latitude: 40.4168, Longitude: -3.7038}
	populations := populationReply(locationexperience.Population{ID: "28079:Pob_1", Name: "Madrid", Point: madrid})

	got, err := New(populations, unusedItems(t)).Resolve(context.Background(), populationSelection("28079:Pob_1"))

	if err != nil || got.Coordinate != madrid {
		t.Fatalf("Resolve() = %+v, %v; want the exterior point unchanged, nil", got, err)
	}
}

func TestResolveKeepsAPointWithOnlyOneZeroAxis(t *testing.T) {
	equator := hiking.Coordinate{Latitude: 0, Longitude: -8.5}
	items := itemReply(locationexperience.NGBEItem{ID: "7", Code: "4.1", Name: "Punta", Point: equator})

	got, err := New(unusedPopulations(t), items).Resolve(context.Background(), ngbeSelection("7"))

	if err != nil || got.Coordinate != equator {
		t.Fatalf("Resolve() = %+v, %v; want the single-zero-axis point unchanged, nil", got, err)
	}
}

// TestResolveDependsOnNoEligibilityForecastOrStorage proves structurally that
// resolution can perform no eligibility, forecast, archive or database effect:
// the package imports none of their packages.
func TestResolveDependsOnNoEligibilityForecastOrStorage(t *testing.T) {
	allowed := map[string]bool{
		"context": true, "errors": true, "fmt": true, "math": true, "strings": true, "time": true,
		"github.com/DeJordev/saefora/internal/locationexperience":                    true,
		"github.com/DeJordev/saefora/internal/locationexperience/ngbeclassification": true,
	}
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), source, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			if !allowed[path] {
				t.Errorf("%s imports %q, outside the resolution's allowed dependencies", source, path)
			}
		}
	}
}
