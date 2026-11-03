package locationexperience

import (
	"context"
	"errors"
	"fmt"

	"github.com/DeJordev/saefora/internal/hiking"
)

// Selected identifier bounds, counted in ASCII bytes.
const (
	maxSelectedIDLength = 64
	maxNGBEItemIDLength = 20
)

// Resolution failures. None carries the selected source, identifier, name or
// coordinate, and cancellation and caller deadlines are reported as the
// context's own errors.
var (
	// ErrInvalidResolution means the selection names no candidate source or
	// its identifier breaks that source's grammar, so no source is called. The
	// message names only the rule.
	ErrInvalidResolution = errors.New("invalid geographic name resolution")
	// ErrResultUnavailable means the source answered but has no usable result
	// for the selection: the item is absent, mismatched, unnamed, without a
	// usable point or of a class that is not admitted.
	ErrResultUnavailable = errors.New("geographic name result is unavailable")
	// ErrResolutionUnavailable means the source could not be read or the
	// resolution budget expired, so absence cannot be told apart. The private
	// cause is wrapped and must never be exposed or logged.
	ErrResolutionUnavailable = errors.New("geographic name resolution is unavailable")
)

// Source-item outcomes that a source port reports so semantic absence stays
// distinct from operational failure. A port may return its own error that
// matches one of these under errors.Is; any other port error is operational.
var (
	// ErrSourceItemNotFound means the source has no item for the identifier.
	ErrSourceItemNotFound = errors.New("geographic name source item not found")
	// ErrInvalidSourceItem means a well-formed reply holds no usable item: a
	// different identity or type, a missing name or an unusable point.
	ErrInvalidSourceItem = errors.New("invalid geographic name source item")
)

// GeographicNameSelection is the visitor's explicit choice of one candidate:
// only its source and identifier, never free text, rank, name or coordinate.
// The identifier is personal input; formatted forms of a selection are
// redacted.
type GeographicNameSelection struct {
	Source GeographicNameSource
	// ID is the source identifier exactly as chosen; it is never trimmed or
	// rewritten.
	ID string
}

// Validate reports ErrInvalidResolution unless the selection names a
// candidate source and an identifier of 1–64 ASCII letters, digits or
// "_.:-", restricted to 1–20 ASCII digits for an NGBE item. The zero value is
// invalid.
func (s GeographicNameSelection) Validate() error {
	switch s.Source {
	case SourceCartoCiudadPopulation:
		if !isIdentifier(s.ID, maxSelectedIDLength, isSelectedIDByte) {
			return fmt.Errorf("%w: identifier", ErrInvalidResolution)
		}
	case SourceNGBE:
		if !isIdentifier(s.ID, maxNGBEItemIDLength, isASCIIDigit) {
			return fmt.Errorf("%w: ngbe item identifier", ErrInvalidResolution)
		}
	default:
		return fmt.Errorf("%w: source", ErrInvalidResolution)
	}
	return nil
}

const redactedSelection = "[redacted geographic name selection]"

// String redacts the selection so formatting never discloses its identifier.
func (GeographicNameSelection) String() string { return redactedSelection }

// GoString redacts the selection for the %#v verb.
func (GeographicNameSelection) GoString() string { return redactedSelection }

// isIdentifier reports whether id has 1–maxLength bytes, each allowed. Any
// non-ASCII byte fails, so multibyte input is rejected without decoding.
func isIdentifier(id string, maxLength int, allowed func(byte) bool) bool {
	if len(id) == 0 || len(id) > maxLength {
		return false
	}
	for i := range len(id) {
		if !allowed(id[i]) {
			return false
		}
	}
	return true
}

func isSelectedIDByte(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || isASCIIDigit(b) ||
		b == '_' || b == '.' || b == ':' || b == '-'
}

func isASCIIDigit(b byte) bool { return '0' <= b && b <= '9' }

// Population is one CartoCiudad population read by its identifier.
// Missing metadata is empty, never invented.
type Population struct {
	ID   string
	Name string
	// Municipality and Province are source labels, empty when not supplied.
	Municipality string
	Province     string
	// Point is the source's representative point, not one derived from the
	// population's area.
	Point hiking.Coordinate
}

// PopulationSource reads one population by identifier and type. An absent
// population is ErrSourceItemNotFound and a reply without a matching usable
// population is ErrInvalidSourceItem; any other error is operational.
type PopulationSource interface {
	Population(ctx context.Context, id string) (Population, error)
}

// GeographicNameResolution is a selected candidate resolved to its current
// source metadata and one representative point. It is not a confirmed
// location: the point must still pass its own eligibility check, which
// resolution never performs.
type GeographicNameResolution struct {
	Source GeographicNameSource
	ID     string
	Name   string
	// NGBECode is the verified official class code, set only for SourceNGBE.
	NGBECode string
	// Municipality and Province are source labels, empty when not supplied.
	Municipality string
	Province     string
	// Coordinate is the finite WGS 84 representative point, never 0,0.
	Coordinate hiking.Coordinate
}
