package search

import (
	"math"
	"reflect"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

// pindo is an illustrative point near Monte do Pindo. The identifiers, codes
// and names follow NGBE item 55117 as recorded on 2026-11-02, whose point was
// identical to its CartoCiudad candidate's.
var pindo = hiking.Coordinate{Latitude: 42.8890285, Longitude: -9.1251383}

func pindoCandidate() locationexperience.SourceCandidate {
	point := pindo
	return locationexperience.SourceCandidate{
		Source: locationexperience.SourceNGBE, ID: "55117",
		Municipality: "Carnota", Province: "A Coruña", Point: &point,
	}
}

func pindoItem(code string) locationexperience.NGBEItem {
	return locationexperience.NGBEItem{ID: "55117", Code: code, Name: "Monte do Pindo", Point: pindo}
}

// northOf returns point moved north by metres along its meridian.
func northOf(point hiking.Coordinate, metres float64) hiking.Coordinate {
	point.Latitude += metres / earthRadiusMetres * 180 / math.Pi
	return point
}

func TestAdmitPopulationKeepsSourceIdentityWithoutPoint(t *testing.T) {
	placeholder := hiking.Coordinate{}
	candidate := locationexperience.SourceCandidate{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "1200004099",
		Name: "San Martiño", Municipality: "Baños de Molgas", Province: "Ourense", Point: &placeholder,
	}

	got, outcome := admitPopulation(candidate)

	want := locationexperience.GeographicNameCandidate{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "1200004099",
		Name: "San Martiño", Municipality: "Baños de Molgas", Province: "Ourense",
	}
	if outcome != admitted || !reflect.DeepEqual(got, want) {
		t.Fatalf("admitPopulation() = %+v, %v; want %+v, admitted", got, outcome, want)
	}
}

func TestAdmitPopulationOmitsMissingMetadata(t *testing.T) {
	candidate := locationexperience.SourceCandidate{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "1", Name: "Lugar",
	}

	got, outcome := admitPopulation(candidate)

	want := locationexperience.GeographicNameCandidate{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "1", Name: "Lugar",
	}
	if outcome != admitted || !reflect.DeepEqual(got, want) {
		t.Fatalf("admitPopulation() = %+v, %v; want %+v, admitted", got, outcome, want)
	}
}

func TestAdmitPopulationRejectsUnusableRecords(t *testing.T) {
	tests := map[string]locationexperience.SourceCandidate{
		"missing id":   {Source: locationexperience.SourceCartoCiudadPopulation, Name: "Lugar"},
		"missing name": {Source: locationexperience.SourceCartoCiudadPopulation, ID: "1"},
		"ngbe source":  {Source: locationexperience.SourceNGBE, ID: "1", Name: "Lugar"},
		"other source": {Source: "municipio", ID: "1", Name: "Lugar"},
	}
	for name, candidate := range tests {
		t.Run(name, func(t *testing.T) {
			got, outcome := admitPopulation(candidate)
			if outcome != invalidRecord || !reflect.DeepEqual(got, locationexperience.GeographicNameCandidate{}) {
				t.Fatalf("admitPopulation() = %+v, %v; want empty, invalidRecord", got, outcome)
			}
		})
	}
}

func TestAdmitNGBEAdmitsPermittedFamilies(t *testing.T) {
	for _, code := range []string{"2.1.8", "2.1.1", "4.1.1", "4.2.2", "5.1", "5.2.3", "6.2.2", "6.1"} {
		t.Run(code, func(t *testing.T) {
			candidate := pindoCandidate()
			candidate.Name = "misleading source name"

			got, outcome := admitNGBE(candidate, pindoItem(code))

			want := locationexperience.GeographicNameCandidate{
				Source: locationexperience.SourceNGBE, ID: "55117", Name: "Monte do Pindo", NGBECode: code,
				Municipality: "Carnota", Province: "A Coruña", Coordinate: &pindo,
			}
			if outcome != admitted || !reflect.DeepEqual(got, want) {
				t.Fatalf("admitNGBE() = %+v, %v; want %+v, admitted", got, outcome, want)
			}
		})
	}
}

func TestAdmitNGBEReturnsTheVerifiedItemPoint(t *testing.T) {
	candidate := pindoCandidate()
	item := pindoItem("4.1.1")
	item.Point = northOf(pindo, 3)

	got, outcome := admitNGBE(candidate, item)

	if outcome != admitted || got.Coordinate == nil || *got.Coordinate != item.Point {
		t.Fatalf("admitNGBE() = %+v, %v; want the item point, admitted", got.Coordinate, outcome)
	}
	if got.Coordinate == candidate.Point {
		t.Fatal("admitNGBE() aliases the candidate point")
	}
}

func TestAdmitNGBEOmitsMissingMetadata(t *testing.T) {
	candidate := pindoCandidate()
	candidate.Municipality, candidate.Province = "", ""

	got, outcome := admitNGBE(candidate, pindoItem("4.1.1"))

	if outcome != admitted || got.Municipality != "" || got.Province != "" {
		t.Fatalf("admitNGBE() = %+v, %v; want admitted without labels", got, outcome)
	}
}

func TestAdmitNGBEExcludesDocumentedClasses(t *testing.T) {
	for _, code := range []string{"1.1", "1.2.3", "2.2.1", "2.2.4", "2.3.1", "3.1", "3.3.2"} {
		t.Run(code, func(t *testing.T) {
			got, outcome := admitNGBE(pindoCandidate(), pindoItem(code))
			if outcome != excludedClass || !reflect.DeepEqual(got, locationexperience.GeographicNameCandidate{}) {
				t.Fatalf("admitNGBE() = %+v, %v; want empty, excludedClass", got, outcome)
			}
		})
	}
}

// A code outside the documented families, or not of their dotted shape,
// is never admitted, even when its leading digits look permitted.
func TestAdmitNGBEExcludesUnknownCodes(t *testing.T) {
	codes := []string{
		"", "4", "2", "2.1", "2.4.1", "7.1", "0.1", "10.1", "4.", "4..1", ".4.1",
		"4.1.", "4.a", "4.1 ", " 4.1", "4,1", "+4.1", "Monte", "4.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1",
	}
	for _, code := range codes {
		t.Run(code, func(t *testing.T) {
			got, outcome := admitNGBE(pindoCandidate(), pindoItem(code))
			if outcome != unknownClass || !reflect.DeepEqual(got, locationexperience.GeographicNameCandidate{}) {
				t.Fatalf("admitNGBE(%q) = %+v, %v; want empty, unknownClass", code, got, outcome)
			}
		})
	}
}

func TestAdmitNGBEJoinsWithinFiveMetresInclusive(t *testing.T) {
	tests := map[string]struct {
		metres float64
		want   admission
	}{
		"identical":    {0, admitted},
		"below":        {4.99, admitted},
		"above":        {5.01, joinMismatch},
		"far":          {6, joinMismatch},
		"other region": {250_000, joinMismatch},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			item := pindoItem("4.1.1")
			item.Point = northOf(pindo, test.metres)

			_, outcome := admitNGBE(pindoCandidate(), item)

			if outcome != test.want {
				t.Fatalf("admitNGBE() at %v m = %v; want %v", test.metres, outcome, test.want)
			}
		})
	}
}

// The boundary is checked on the distance itself: no pair of float
// coordinates is exactly five metres apart.
func TestJoinToleranceIncludesFiveMetres(t *testing.T) {
	tests := map[float64]bool{0: true, 5: true, math.Nextafter(5, 6): false, math.NaN(): false}
	for metres, want := range tests {
		if got := withinJoinTolerance(metres); got != want {
			t.Errorf("withinJoinTolerance(%v) = %v; want %v", metres, got, want)
		}
	}
}

func TestAdmitNGBEMismatchesReversedAxes(t *testing.T) {
	item := pindoItem("4.1.1")
	item.Point = hiking.Coordinate{Latitude: pindo.Longitude, Longitude: pindo.Latitude}

	got, outcome := admitNGBE(pindoCandidate(), item)

	if outcome != joinMismatch || !reflect.DeepEqual(got, locationexperience.GeographicNameCandidate{}) {
		t.Fatalf("admitNGBE() = %+v, %v; want empty, joinMismatch", got, outcome)
	}
}

func TestAdmitNGBEMismatchesAnotherIdentifier(t *testing.T) {
	item := pindoItem("4.1.1")
	item.ID = "55118"

	got, outcome := admitNGBE(pindoCandidate(), item)

	if outcome != joinMismatch || !reflect.DeepEqual(got, locationexperience.GeographicNameCandidate{}) {
		t.Fatalf("admitNGBE() = %+v, %v; want empty, joinMismatch", got, outcome)
	}
}

// Malformed records are rejected before their class or join is judged, so a
// permitted code cannot rescue them.
func TestAdmitNGBERejectsInvalidRecords(t *testing.T) {
	tests := map[string]func(*locationexperience.SourceCandidate, *locationexperience.NGBEItem){
		"population source": func(c *locationexperience.SourceCandidate, _ *locationexperience.NGBEItem) {
			c.Source = locationexperience.SourceCartoCiudadPopulation
		},
		"missing id":        func(c *locationexperience.SourceCandidate, i *locationexperience.NGBEItem) { c.ID, i.ID = "", "" },
		"missing point":     func(c *locationexperience.SourceCandidate, _ *locationexperience.NGBEItem) { c.Point = nil },
		"missing item name": func(_ *locationexperience.SourceCandidate, i *locationexperience.NGBEItem) { i.Name = "" },
		"NaN candidate": func(c *locationexperience.SourceCandidate, _ *locationexperience.NGBEItem) {
			c.Point.Latitude = math.NaN()
		},
		"infinite item": func(_ *locationexperience.SourceCandidate, i *locationexperience.NGBEItem) {
			i.Point.Longitude = math.Inf(1)
		},
		"latitude past pole": func(_ *locationexperience.SourceCandidate, i *locationexperience.NGBEItem) { i.Point.Latitude = 90.5 },
		"longitude past line": func(c *locationexperience.SourceCandidate, _ *locationexperience.NGBEItem) {
			c.Point.Longitude = -180.5
		},
	}
	for name, corrupt := range tests {
		t.Run(name, func(t *testing.T) {
			candidate, item := pindoCandidate(), pindoItem("4.1.1")
			corrupt(&candidate, &item)

			got, outcome := admitNGBE(candidate, item)

			if outcome != invalidRecord || !reflect.DeepEqual(got, locationexperience.GeographicNameCandidate{}) {
				t.Fatalf("admitNGBE() = %+v, %v; want empty, invalidRecord", got, outcome)
			}
		})
	}
}

// Identical names from both sources stay two results: admission never
// merges or drops a candidate because another one looks the same.
func TestAdmissionKeepsCrossSourceDuplicates(t *testing.T) {
	population := locationexperience.SourceCandidate{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "1200004099",
		Name: "San Martiño", Municipality: "Boborás", Province: "Ourense",
	}
	point := hiking.Coordinate{Latitude: 42.4498907980001, Longitude: -8.22082496699994}
	ngbe := locationexperience.SourceCandidate{
		Source: locationexperience.SourceNGBE, ID: "1849158", Municipality: "Boborás", Province: "Ourense", Point: &point,
	}
	item := locationexperience.NGBEItem{ID: "1849158", Code: "2.1.8", Name: "San Martiño", Point: point}

	first, firstOutcome := admitPopulation(population)
	second, secondOutcome := admitNGBE(ngbe, item)

	if firstOutcome != admitted || secondOutcome != admitted {
		t.Fatalf("outcomes = %v, %v; want both admitted", firstOutcome, secondOutcome)
	}
	if first.Name != second.Name || first.Source == second.Source || first.ID == second.ID {
		t.Fatalf("results = %+v, %+v; want two distinguishable sources with the same name", first, second)
	}
}

func TestAdmissionIncompleteness(t *testing.T) {
	tests := map[admission]bool{
		admitted:      false,
		excludedClass: false,
		unknownClass:  true,
		invalidRecord: true,
		joinMismatch:  true,
	}
	for outcome, want := range tests {
		if got := outcome.marksIncomplete(); got != want {
			t.Errorf("%v.marksIncomplete() = %v; want %v", outcome, got, want)
		}
	}
}

func TestDistanceMetresFollowsTheMeridian(t *testing.T) {
	for _, metres := range []float64{0, 1, 5, 1000} {
		if got := distanceMetres(pindo, northOf(pindo, metres)); math.Abs(got-metres) > 1e-6 {
			t.Errorf("distanceMetres(%v m north) = %v", metres, got)
		}
	}
}
