package publicapi

import (
	"errors"
	"fmt"
	"unicode/utf8"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbeclassification"
)

// ErrSearchProjection means an admitted search result breaks an invariant
// the public contract relies on. The wrapped detail names only the broken
// rule, never an identifier, name, label or coordinate.
var ErrSearchProjection = errors.New("geographic name search cannot be projected")

func searchDefect(rule string) error {
	return fmt.Errorf("%w: %s", ErrSearchProjection, rule)
}

// SearchResponse returns the public response of an admitted search. It
// keeps the candidates in their given order and the incompleteness flag
// as is, and never projects diagnostics or a population point. It neither
// filters, truncates nor repairs: more than MaxGeographicNameResults
// candidates or any incoherent one yields ErrSearchProjection and no
// response.
func SearchResponse(result locationexperience.GeographicNameSearchResult) (api.GeographicNameSearchResponse, error) {
	if len(result.Candidates) > locationexperience.MaxGeographicNameResults {
		return api.GeographicNameSearchResponse{}, searchDefect("too many results")
	}
	results, err := mapAll(result.Candidates, searchCandidate)
	if err != nil {
		return api.GeographicNameSearchResponse{}, err
	}
	return api.GeographicNameSearchResponse{Results: results, MayBeIncomplete: result.MayBeIncomplete}, nil
}

// searchCandidate checks the identity, name and labels shared by both
// sources, then the fields that only one source may carry.
func searchCandidate(c locationexperience.GeographicNameCandidate) (api.GeographicNameCandidate, error) {
	selection := locationexperience.GeographicNameSelection{Source: c.Source, ID: c.ID}
	if selection.Validate() != nil {
		return api.GeographicNameCandidate{}, searchDefect("source or identifier")
	}
	name, nameOK := label(c.Name)
	municipality, municipalityOK := label(c.Municipality)
	province, provinceOK := label(c.Province)
	if name == nil || !nameOK || !municipalityOK || !provinceOK {
		return api.GeographicNameCandidate{}, searchDefect("name or label")
	}
	if c.Source == locationexperience.SourceCartoCiudadPopulation {
		return populationCandidate(c, *name, municipality, province)
	}
	return ngbeCandidate(c, *name, municipality, province)
}

// populationCandidate refuses any NGBE code or point: a population stays
// unresolved until chosen.
func populationCandidate(c locationexperience.GeographicNameCandidate, name string, municipality, province *string,
) (api.GeographicNameCandidate, error) {
	var projected api.GeographicNameCandidate
	if c.NGBECode != "" || c.Coordinate != nil {
		return projected, searchDefect("population carries ngbe fields")
	}
	err := projected.FromPopulationGeographicNameCandidate(api.PopulationGeographicNameCandidate{
		Source: api.CartociudadPopulation, Id: c.ID, Kind: api.PopulationGeographicNameKind{Code: api.Population},
		Name: name, Municipality: municipality, Province: province,
	})
	return projected, encodedSearch(err)
}

// ngbeCandidate requires a permitted class code and a usable verified point.
// The class is rechecked with the shared classification; the source join is
// the search's own decision and is not repeated.
func ngbeCandidate(c locationexperience.GeographicNameCandidate, name string, municipality, province *string,
) (api.GeographicNameCandidate, error) {
	var projected api.GeographicNameCandidate
	if ngbeclassification.Classify(c.NGBECode) != ngbeclassification.Permitted {
		return projected, searchDefect("ngbe class")
	}
	if c.Coordinate == nil || !usableSearchPoint(*c.Coordinate) {
		return projected, searchDefect("ngbe point")
	}
	err := projected.FromNGBEGeographicNameCandidate(api.NGBEGeographicNameCandidate{
		Source: api.NGBEGeographicNameCandidateSourceNgbe, Id: c.ID,
		Kind: api.NGBEGeographicNameKind{Code: api.NGBEGeographicNameKindCodeNgbe, NgbeCode: c.NGBECode},
		Name: name, Municipality: municipality, Province: province,
		Coordinate: api.Coordinate{Latitude: c.Coordinate.Latitude, Longitude: c.Coordinate.Longitude},
	})
	return projected, encodedSearch(err)
}

// label returns nil for an absent label, so it is omitted rather than
// encoded empty, and reports false for invalid UTF-8, which encoding would
// otherwise silently replace.
func label(value string) (*string, bool) {
	if value == "" {
		return nil, true
	}
	return &value, utf8.ValidString(value)
}

// usableSearchPoint reports a finite WGS 84 point other than the 0,0
// placeholder; a zero in only one axis is a real point. NaN fails every
// comparison.
func usableSearchPoint(c hiking.Coordinate) bool {
	inRange := c.Latitude >= -90 && c.Latitude <= 90 && c.Longitude >= -180 && c.Longitude <= 180
	return inRange && (c.Latitude != 0 || c.Longitude != 0)
}

// encodedSearch reports a candidate variant that could not be encoded.
func encodedSearch(err error) error {
	if err != nil {
		return searchDefect("encode candidate")
	}
	return nil
}
