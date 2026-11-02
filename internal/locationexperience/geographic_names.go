package locationexperience

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DeJordev/saefora/internal/hiking"
)

// Search text bounds, counted in Unicode code points after trimming.
const (
	MinSearchTextLength = 2
	MaxSearchTextLength = 100
)

// MaxGeographicNameResults is the most candidates one search returns.
const MaxGeographicNameResults = 10

// Name-search failures. None carries the search text, an identifier or a
// coordinate, and cancellation and caller deadlines are reported as the
// context's own errors.
var (
	// ErrInvalidSearch means the trimmed text is not valid UTF-8 of 2–100
	// code points without control characters. The message names only the rule.
	ErrInvalidSearch = errors.New("invalid geographic name search")
	// ErrSearchUnavailable means an upstream request failed or the search
	// budget expired and no candidate was admitted, so the empty list cannot
	// be presented as no matches. The private cause is wrapped and must never
	// be exposed or logged.
	ErrSearchUnavailable = errors.New("geographic name search is unavailable")
)

// SearchText is validated, trimmed search input. It is personal input: its
// formatted forms are redacted, so only Value releases it, for the provider
// request alone.
type SearchText struct {
	value string
}

// ParseSearchText trims raw and accepts it only as valid UTF-8 of 2–100 code
// points without control characters. It does not normalize Unicode, and its
// error never contains raw.
func ParseSearchText(raw string) (SearchText, error) {
	text := strings.TrimSpace(raw)
	if !utf8.ValidString(text) {
		return SearchText{}, fmt.Errorf("%w: encoding", ErrInvalidSearch)
	}
	if length := utf8.RuneCountInString(text); length < MinSearchTextLength || length > MaxSearchTextLength {
		return SearchText{}, fmt.Errorf("%w: length", ErrInvalidSearch)
	}
	if strings.ContainsFunc(text, unicode.IsControl) {
		return SearchText{}, fmt.Errorf("%w: control character", ErrInvalidSearch)
	}
	return SearchText{value: text}, nil
}

// Value returns the trimmed text exactly as entered.
func (t SearchText) Value() string { return t.value }

// String redacts the text so formatting never discloses it.
func (SearchText) String() string { return "[redacted]" }

// GoString redacts the text for the %#v verb.
func (SearchText) GoString() string { return "[redacted]" }

// SearchProvince is a Galician province searched separately, because the
// source's community filter is unreliable. It is a stable identifier, not a
// provider value, and it proves nothing about whether a point lies in Galicia.
type SearchProvince string

// Searched provinces.
const (
	ProvinceACoruna    SearchProvince = "a_coruna"
	ProvinceLugo       SearchProvince = "lugo"
	ProvinceOurense    SearchProvince = "ourense"
	ProvincePontevedra SearchProvince = "pontevedra"
)

// SearchProvinces returns every searched province in the fixed order in
// which their candidate batches are merged, independent of completion time.
func SearchProvinces() [4]SearchProvince {
	return [...]SearchProvince{ProvinceACoruna, ProvinceLugo, ProvinceOurense, ProvincePontevedra}
}

// CandidateKind is the documented source type of an unadmitted candidate.
type CandidateKind string

// Candidate kinds that the source request admits; every other type is
// excluded before it reaches the search.
const (
	KindPopulation CandidateKind = "population"
	KindNGBE       CandidateKind = "ngbe"
)

// SourceCandidate is one unadmitted name-search candidate in source order.
// Missing metadata is empty, never invented.
type SourceCandidate struct {
	Kind CandidateKind
	ID   string
	Name string
	// Municipality and Province are source labels, empty when not supplied.
	Municipality string
	Province     string
	// Point is the source point of a KindNGBE candidate, to be matched with
	// its NGBE item. It is nil for populations, whose placeholder is dropped.
	Point *hiking.Coordinate
}

// CandidateBatch is the candidate list of one province request.
type CandidateBatch struct {
	Candidates []SourceCandidate
	// MayBeIncomplete means the source reached a documented per-type maximum
	// or unusable entries were left out, so the batch may not be exhaustive.
	MayBeIncomplete bool
}

// CandidateSource reads the candidates of one province for a search text.
// Any error fails that request; its cause is private.
type CandidateSource interface {
	Candidates(ctx context.Context, text SearchText, province SearchProvince) (CandidateBatch, error)
}

// NGBEItem is the official classification of one NGBE identifier.
type NGBEItem struct {
	ID   string
	Code string
	// Point is the finite WGS 84 point of the item.
	Point hiking.Coordinate
}

// NGBEItemSource reads one official NGBE item. A missing item is an error,
// so it counts as a failed lookup rather than as an exclusion.
type NGBEItemSource interface {
	Item(ctx context.Context, id string) (NGBEItem, error)
}

// GeographicNameSource identifies where an admitted candidate comes from.
type GeographicNameSource string

// Admitted candidate sources.
const (
	SourceCartoCiudadPopulation GeographicNameSource = "cartociudad_population"
	SourceNGBE                  GeographicNameSource = "ngbe"
)

// GeographicNameCandidate is a transient, admitted search result. It is not
// a confirmed location: choosing it still requires resolution and the
// selected point's own eligibility check.
type GeographicNameCandidate struct {
	Source GeographicNameSource
	ID     string
	Name   string
	// NGBECode is the verified official class code, set only for SourceNGBE.
	NGBECode string
	// Municipality and Province are source labels, empty when not supplied.
	Municipality string
	Province     string
	// Coordinate is the verified NGBE point, nil for populations, which stay
	// unresolved until chosen.
	Coordinate *hiking.Coordinate
}

// SearchDiagnostics are aggregate counts of one search. They carry no text,
// identifier, name or coordinate and are safe for the deciding boundary to
// record.
type SearchDiagnostics struct {
	Lookups        int
	LookupFailures int
	JoinMismatches int
}

// GeographicNameSearchResult is the outcome of one search. With
// ErrSearchUnavailable only Diagnostics is set.
type GeographicNameSearchResult struct {
	// Candidates holds at most MaxGeographicNameResults admitted results in
	// stable source order; rank never implies a choice.
	Candidates []GeographicNameCandidate
	// MayBeIncomplete means known truncation, a source maximum, a failed
	// lookup or a join mismatch; empty and false means no matches were found.
	MayBeIncomplete bool
	Diagnostics     SearchDiagnostics
}
