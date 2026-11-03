package publicapi

import (
	"errors"
	"fmt"
	"unicode/utf8"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbeclassification"
)

// ErrResolutionProjection means a resolution breaks an invariant the public
// contract relies on. The wrapped detail names only the broken rule, never an
// identifier, name, label or coordinate.
var ErrResolutionProjection = errors.New("geographic name resolution cannot be projected")

func resolutionDefect(rule string) error {
	return fmt.Errorf("%w: %s", ErrResolutionProjection, rule)
}

// ResolutionResponse returns the public form of the resolution of selection.
// It keeps the identity, labels and point as resolved, so a usable point
// outside Galicia stays valid: eligibility belongs to the later confirmation.
// It neither filters nor repairs: a result that is not the selected one or any
// incoherent field yields ErrResolutionProjection and no response.
func ResolutionResponse(selection locationexperience.GeographicNameSelection, resolution locationexperience.GeographicNameResolution,
) (api.ResolvedGeographicName, error) {
	if selection.Validate() != nil {
		return api.ResolvedGeographicName{}, resolutionDefect("selection")
	}
	if resolution.Source != selection.Source || resolution.ID != selection.ID {
		return api.ResolvedGeographicName{}, resolutionDefect("identity")
	}
	municipality, municipalityOK := label(resolution.Municipality)
	province, provinceOK := label(resolution.Province)
	if resolution.Name == "" || !utf8.ValidString(resolution.Name) || !municipalityOK || !provinceOK {
		return api.ResolvedGeographicName{}, resolutionDefect("name or label")
	}
	if !usableSearchPoint(resolution.Coordinate) {
		return api.ResolvedGeographicName{}, resolutionDefect("point")
	}
	coordinate := api.Coordinate{Latitude: resolution.Coordinate.Latitude, Longitude: resolution.Coordinate.Longitude}
	if resolution.Source == locationexperience.SourceCartoCiudadPopulation {
		return resolvedPopulationName(resolution, coordinate, municipality, province)
	}
	return resolvedNGBEName(resolution, coordinate, municipality, province)
}

// resolvedPopulationName refuses an NGBE code, which a population never has.
func resolvedPopulationName(resolution locationexperience.GeographicNameResolution, coordinate api.Coordinate, municipality, province *string,
) (api.ResolvedGeographicName, error) {
	if resolution.NGBECode != "" {
		return api.ResolvedGeographicName{}, resolutionDefect("population carries ngbe fields")
	}
	var projected api.ResolvedGeographicName
	err := projected.FromResolvedPopulationGeographicName(api.ResolvedPopulationGeographicName{
		Source: api.ResolvedPopulationSource, Id: resolution.ID, Kind: api.PopulationGeographicNameKind{Code: api.Population},
		Name: resolution.Name, Municipality: municipality, Province: province, Coordinate: coordinate,
	})
	return encodedResolution(projected, err)
}

// resolvedNGBEName rechecks the official class with the shared classification.
func resolvedNGBEName(resolution locationexperience.GeographicNameResolution, coordinate api.Coordinate, municipality, province *string,
) (api.ResolvedGeographicName, error) {
	if ngbeclassification.Classify(resolution.NGBECode) != ngbeclassification.Permitted {
		return api.ResolvedGeographicName{}, resolutionDefect("ngbe class")
	}
	var projected api.ResolvedGeographicName
	err := projected.FromResolvedNGBEGeographicName(api.ResolvedNGBEGeographicName{
		Source: api.ResolvedNGBEGeographicNameSourceNgbe, Id: resolution.ID,
		Kind: api.NGBEGeographicNameKind{Code: api.NGBEGeographicNameKindCodeNgbe, NgbeCode: resolution.NGBECode},
		Name: resolution.Name, Municipality: municipality, Province: province, Coordinate: coordinate,
	})
	return encodedResolution(projected, err)
}

// encodedResolution reports a result variant that could not be encoded.
func encodedResolution(projected api.ResolvedGeographicName, err error) (api.ResolvedGeographicName, error) {
	if err != nil {
		return api.ResolvedGeographicName{}, resolutionDefect("encode result")
	}
	return projected, nil
}
