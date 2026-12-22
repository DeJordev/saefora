package galiciaboundary

import (
	"maps"
	"slices"
	"testing"
)

func TestMunicipalitiesReturnsEveryPinnedConcello(t *testing.T) {
	municipalities, err := Municipalities()
	if err != nil {
		t.Fatalf("Municipalities() error = %v", err)
	}
	codes := make([]string, len(municipalities))
	perProvince := map[string]int{}
	for i, m := range municipalities {
		codes[i] = m.Code
		perProvince[m.Province]++
		assertComplete(t, m)
	}
	if len(codes) != 313 || !slices.IsSorted(codes) || len(slices.Compact(slices.Clone(codes))) != 313 {
		t.Fatalf("got %d codes, want 313 unique ones in order", len(codes))
	}
	want := map[string]int{"A Coruña": 93, "Lugo": 67, "Ourense": 92, "Pontevedra": 61}
	if !maps.Equal(perProvince, want) {
		t.Fatalf("municipalities per province = %v, want %v", perProvince, want)
	}
}

func assertComplete(t *testing.T, m Municipality) {
	t.Helper()
	if len(m.Code) != 5 || m.Name == "" || len(m.WKB) == 0 {
		t.Fatalf("incomplete municipality: code=%q name=%q wkb=%d bytes", m.Code, m.Name, len(m.WKB))
	}
}
