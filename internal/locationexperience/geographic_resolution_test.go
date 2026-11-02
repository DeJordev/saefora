package locationexperience_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/locationexperience"
)

func TestGeographicNameSelectionAcceptsSelectedIdentifiers(t *testing.T) {
	tests := []struct {
		name   string
		source locationexperience.GeographicNameSource
		id     string
	}{
		{name: "one character population", source: locationexperience.SourceCartoCiudadPopulation, id: "a"},
		{name: "sixty-four character population", source: locationexperience.SourceCartoCiudadPopulation, id: strings.Repeat("A", 64)},
		{name: "allowed punctuation", source: locationexperience.SourceCartoCiudadPopulation, id: "15030_000100.a:B-9"},
		{name: "one digit ngbe item", source: locationexperience.SourceNGBE, id: "7"},
		{name: "twenty digit ngbe item", source: locationexperience.SourceNGBE, id: strings.Repeat("9", 20)},
		{name: "leading zero ngbe item is preserved", source: locationexperience.SourceNGBE, id: "0055117"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selection := locationexperience.GeographicNameSelection{Source: tt.source, ID: tt.id}
			if err := selection.Validate(); err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if selection.ID != tt.id {
				t.Fatalf("ID = %q, want it unchanged as %q", selection.ID, tt.id)
			}
		})
	}
}

func TestGeographicNameSelectionRejectsInvalidSelections(t *testing.T) {
	population := locationexperience.SourceCartoCiudadPopulation
	tests := []struct {
		name   string
		source locationexperience.GeographicNameSource
		id     string
	}{
		{name: "zero value", source: "", id: ""},
		{name: "missing source", source: "", id: "1"},
		{name: "unknown source", source: "cartociudad_municipio", id: "1"},
		{name: "source differing in case", source: "NGBE", id: "1"},
		{name: "empty identifier", source: population, id: ""},
		{name: "sixty-five characters", source: population, id: strings.Repeat("A", 65)},
		{name: "surrounding space is not trimmed", source: population, id: " 15030 "},
		{name: "inner space", source: population, id: "150 30"},
		{name: "tab", source: population, id: "15030\t"},
		{name: "NUL", source: population, id: "15030\x00"},
		{name: "DEL", source: population, id: "15030\x7f"},
		{name: "non-ASCII letter", source: population, id: "Martiño"},
		{name: "invalid UTF-8", source: population, id: "15030\xff"},
		{name: "path separator", source: population, id: "../15030"},
		{name: "query delimiter", source: population, id: "15030?type=x"},
		{name: "percent escape", source: population, id: "15030%2F"},
		{name: "empty ngbe item", source: locationexperience.SourceNGBE, id: ""},
		{name: "twenty-one digit ngbe item", source: locationexperience.SourceNGBE, id: strings.Repeat("9", 21)},
		{name: "ngbe item with letter", source: locationexperience.SourceNGBE, id: "55117a"},
		{name: "ngbe item with allowed punctuation", source: locationexperience.SourceNGBE, id: "55.117"},
		{name: "ngbe item with sign", source: locationexperience.SourceNGBE, id: "-55117"},
		{name: "ngbe item with non-ASCII digit", source: locationexperience.SourceNGBE, id: "５５１１７"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selection := locationexperience.GeographicNameSelection{Source: tt.source, ID: tt.id}
			if err := selection.Validate(); !errors.Is(err, locationexperience.ErrInvalidResolution) {
				t.Fatalf("Validate() error = %v, want ErrInvalidResolution", err)
			}
		})
	}
}

func TestGeographicNameSelectionErrorsNeverEchoInput(t *testing.T) {
	const sentinel = "Zzsentinelzz"
	for _, selection := range []locationexperience.GeographicNameSelection{
		{Source: locationexperience.SourceCartoCiudadPopulation, ID: sentinel + "/"},
		{Source: locationexperience.SourceCartoCiudadPopulation, ID: sentinel + strings.Repeat("x", 64)},
		{Source: locationexperience.SourceNGBE, ID: sentinel},
		{Source: sentinel, ID: "1"},
	} {
		err := selection.Validate()
		if err == nil {
			t.Fatalf("Validate() error = nil for an invalid selection")
		}
		if strings.Contains(err.Error(), sentinel) {
			t.Fatalf("error %q echoes the selection", err)
		}
	}
}

func TestGeographicNameSelectionFormattingIsRedacted(t *testing.T) {
	const sentinel = "Zzsentinelzz"
	selection := locationexperience.GeographicNameSelection{
		Source: locationexperience.SourceCartoCiudadPopulation,
		ID:     sentinel,
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
		if got := fmt.Sprintf(verb, selection); strings.Contains(got, sentinel) {
			t.Fatalf("Sprintf(%s) = %q, leaks the identifier", verb, got)
		}
	}
	request := struct {
		Selection locationexperience.GeographicNameSelection
	}{Selection: selection}
	if got := fmt.Sprintf("%+v", request); strings.Contains(got, sentinel) {
		t.Fatalf("Sprintf of an enclosing struct = %q, leaks the identifier", got)
	}
}

func TestGeographicNameResolutionErrorsAreDistinct(t *testing.T) {
	outcomes := []error{
		locationexperience.ErrInvalidResolution,
		locationexperience.ErrResultUnavailable,
		locationexperience.ErrResolutionUnavailable,
		locationexperience.ErrSourceItemNotFound,
		locationexperience.ErrInvalidSourceItem,
	}
	for i, err := range outcomes {
		for j, other := range outcomes {
			if i != j && errors.Is(err, other) {
				t.Fatalf("%v matches %v; every outcome must stay distinguishable", err, other)
			}
		}
	}
}
