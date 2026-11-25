package syncedroute

import (
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

const (
	minPoints, maxPoints     = 3, 5
	minDuration, maxDuration = 1, 720
)

// Provider is an admitted open source.
type Provider string

const (
	// ProviderOSM is OpenStreetMap, keyed relation/{id}.
	ProviderOSM Provider = "osm"
	// ProviderXunta is the Xunta's open data, keyed {dataset}/{stage}.
	ProviderXunta Provider = "xunta"
)

var identityKeys = map[Provider]*regexp.Regexp{
	ProviderOSM:   regexp.MustCompile(`^relation/[1-9][0-9]*$`),
	ProviderXunta: regexp.MustCompile(`^[0-9]{4}/e[0-9]{2}[a-z]{0,2}$`),
}

func (p Provider) admitted() bool { return identityKeys[p] != nil }

// actor names the provider in the decisions its synchronization takes.
func (p Provider) actor() string { return "sync:" + string(p) }

// Identity is the stable identity of a record inside its provider.
type Identity struct {
	Provider Provider
	Key      string
}

// String returns the identity as provider:key.
func (id Identity) String() string { return string(id.Provider) + ":" + id.Key }

// Valid reports whether the provider recognizes the form of this identity.
func (id Identity) Valid() bool {
	key := identityKeys[id.Provider]
	return key != nil && key.MatchString(id.Key)
}

// Name is the source's name of the route. Language is gl, es or und.
type Name struct {
	Text     string
	Language string
}

// Point is one evaluation point: a track vertex and its modelled altitude.
type Point struct {
	TrackIndex     int
	AltitudeMeters float64
}

const (
	// DurationDeclared is a duration the source states.
	DurationDeclared = "declared"
	// DurationEstimated is a duration derived from distance and ascent.
	DurationEstimated = "estimated"

	// UpdatedOnSourceRecord dates the source record itself.
	UpdatedOnSourceRecord = "source_record"
	// UpdatedOnSourceFile dates the distributed file.
	UpdatedOnSourceFile = "source_file"
	// UpdatedOnExtraction means only the extraction instant is known.
	UpdatedOnExtraction = "extraction"

	// CharacterTouristRoute is a track its source calls unofficial.
	CharacterTouristRoute = "tourist_route"
)

// Source is a record's reusable provenance. UpdatedOn is nil exactly when
// UpdatedOnKind is UpdatedOnExtraction. ContentSHA256 digests the normalized
// content that affects the revision.
type Source struct {
	URL, License, LicenseURL, Attribution, AttributionURL, Author string
	ExtractedAt                                                   time.Time
	UpdatedOn                                                     *time.Time
	UpdatedOnKind                                                 string
	PortalUpdatedOn                                               *time.Time
	Version, ContentSHA256                                        string
}

// Elevation identifies the elevation model of the ascent and point altitudes.
type Elevation struct {
	Model, License, LicenseURL, Attribution, InputSHA256 string
}

// Record is one normalized source record with its derived values.
// DescriptionGL is the source's own Galician description, if it has one.
// Character is empty or CharacterTouristRoute.
type Record struct {
	Identity        Identity
	Name            Name
	DescriptionGL   *string
	Track           []routecatalog.Coordinate
	DistanceMeters  float64
	AscentMeters    float64
	DurationMinutes int
	DurationKind    string
	Points          []Point
	Character       string
	Source          Source
	Elevation       Elevation
}

// omission returns why the record's own data is unsuitable, or nil.
func (r Record) omission() *OmissionError {
	switch {
	case r.DurationMinutes < minDuration || r.DurationMinutes > maxDuration:
		return &OmissionError{Reason: ReasonDuration}
	case !validTrack(r.Track):
		return &OmissionError{Reason: ReasonInvalidRecord, Field: "track"}
	case !orderedFromStartToEnd(r.Points, len(r.Track)) || !hasEnoughTrackPositions(r.Track):
		return &OmissionError{Reason: ReasonPoints}
	}
	for _, check := range r.checks() {
		if !check.ok {
			return &OmissionError{Reason: ReasonInvalidRecord, Field: check.field}
		}
	}
	return nil
}

type fieldCheck struct {
	field string
	ok    bool
}

func (r Record) checks() []fieldCheck {
	return append([]fieldCheck{
		{"identity", r.Identity.Valid()},
		{"name", present(r.Name.Text) && slices.Contains([]string{"gl", "es", "und"}, r.Name.Language)},
		{"description", r.DescriptionGL == nil || present(*r.DescriptionGL)},
		{"distance", r.DistanceMeters > 0 && !math.IsInf(r.DistanceMeters, 1)},
		{"ascent", measured(r.AscentMeters)},
		{"altitude", !slices.ContainsFunc(r.Points, func(p Point) bool { return !measured(p.AltitudeMeters) })},
		{"duration kind", r.DurationKind == DurationDeclared || r.DurationKind == DurationEstimated},
		{"character", r.Character == "" || r.Character == CharacterTouristRoute},
	}, append(r.Source.checks(), r.Elevation.checks()...)...)
}

func (s Source) checks() []fieldCheck {
	dated := s.UpdatedOnKind == UpdatedOnSourceRecord || s.UpdatedOnKind == UpdatedOnSourceFile
	return []fieldCheck{
		{"source URL", validHTTPSURL(s.URL)},
		{"license", present(s.License) && validHTTPSURL(s.LicenseURL)},
		{"attribution", present(s.Attribution) && validHTTPSURL(s.AttributionURL)},
		{"author", present(s.Author)},
		{"extraction instant", !s.ExtractedAt.IsZero()},
		{"update date", (dated && s.UpdatedOn != nil) || (s.UpdatedOnKind == UpdatedOnExtraction && s.UpdatedOn == nil)},
		{"source version", present(s.Version)},
		{"content digest", sha256Hex.MatchString(s.ContentSHA256)},
	}
}

func (e Elevation) checks() []fieldCheck {
	return []fieldCheck{
		{"elevation model", present(e.Model)},
		{"elevation license", present(e.License) && validHTTPSURL(e.LicenseURL)},
		{"elevation attribution", present(e.Attribution)},
		{"elevation digest", sha256Hex.MatchString(e.InputSHA256)},
	}
}

var (
	secureURL = regexp.MustCompile(`^https://\S+$`)
	sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func validHTTPSURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && secureURL.MatchString(value) && parsed.Hostname() != ""
}

func present(text string) bool { return strings.TrimSpace(text) != "" }

// measured reports a finite, nonnegative value.
func measured(v float64) bool { return v >= 0 && !math.IsInf(v, 1) }

// validTrack bounds a track like an imported GPX track.
func validTrack(track []routecatalog.Coordinate) bool {
	if len(track) < 2 || len(track) > gpx.MaxPoints {
		return false
	}
	return !slices.ContainsFunc(track, func(c routecatalog.Coordinate) bool {
		inRange := math.Abs(c.Latitude) <= 90 && math.Abs(c.Longitude) <= 180 // False for NaN.
		return !inRange
	})
}

func hasEnoughTrackPositions(track []routecatalog.Coordinate) bool {
	positions := make(map[routecatalog.Coordinate]struct{}, minPoints)
	for _, position := range track {
		positions[position] = struct{}{}
		if len(positions) == minPoints {
			return true
		}
	}
	return false
}

// orderedFromStartToEnd reports whether points select strictly increasing
// track vertices including the first and the last.
func orderedFromStartToEnd(points []Point, trackLength int) bool {
	if len(points) < minPoints || len(points) > maxPoints {
		return false
	}
	for i := 1; i < len(points); i++ {
		if points[i].TrackIndex <= points[i-1].TrackIndex {
			return false
		}
	}
	return points[0].TrackIndex == 0 && points[len(points)-1].TrackIndex == trackLength-1
}
