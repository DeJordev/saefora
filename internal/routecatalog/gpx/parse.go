// Package gpx parses one bounded, continuous GPX track for route-catalog.
// It does not persist data or decide geographical eligibility.
package gpx

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strconv"
)

// MaxInputBytes is the largest GPX document accepted by Parse.
const MaxInputBytes = 10 << 20

// MaxPoints is the largest number of track points accepted by Parse.
const MaxPoints = 100_000

// Point is one WGS 84 track coordinate, with optional elevation in metres.
type Point struct {
	Latitude  float64
	Longitude float64
	Elevation *float64
}

// Track preserves GPX point order and carries horizontal length and optional ascent.
type Track struct {
	Points                 []Point
	DistanceMeters         float64
	CalculatedAscentMeters *float64
}

type xmlPoint struct {
	Latitude  string  `xml:"lat,attr"`
	Longitude string  `xml:"lon,attr"`
	Elevation *string `xml:"ele"`
}

type parser struct {
	path      []string
	namespace string
	seenRoot  bool
	points    []Point
	tracks    int
	segments  int
}

// Parse reads one continuous GPX track without changing the input. Distance
// uses the great-circle arc on the WGS 84 authalic sphere (radius
// 6,371,007.18 m); ascent sums positive differences only when every point
// supplies a valid elevation. It returns a zero Track on any error.
func Parse(input []byte) (Track, error) {
	if len(input) > MaxInputBytes {
		return reject(InputTooLarge)
	}
	parsed, err := readXML(input)
	if err != nil {
		return Track{}, err
	}
	return measure(parsed.points)
}

func readXML(input []byte) (parser, error) {
	decoder := xml.NewDecoder(bytes.NewReader(input))
	var parsed parser
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return parser{}, &ValidationError{Reason: MalformedXML}
		}
		if reason := parsed.consume(decoder, token); reason != "" {
			return parser{}, &ValidationError{Reason: reason}
		}
	}
	if reason := parsed.complete(); reason != "" {
		return parser{}, &ValidationError{Reason: reason}
	}
	return parsed, nil
}

func (p *parser) consume(decoder *xml.Decoder, token xml.Token) Reason {
	switch element := token.(type) {
	case xml.StartElement:
		consumed, reason := p.start(decoder, element)
		if !consumed && reason == "" {
			p.path = append(p.path, p.pathName(element.Name))
		}
		return reason
	case xml.EndElement:
		p.path = p.path[:len(p.path)-1]
	}
	return ""
}

// pathName records a foreign-namespace element as an empty name, so that no
// descendant can match the GPX track hierarchy through it.
func (p *parser) pathName(name xml.Name) string {
	if name.Space != p.namespace {
		return ""
	}
	return name.Local
}

func (p *parser) complete() Reason {
	if !p.seenRoot || len(p.path) != 0 {
		return MalformedXML
	}
	if p.tracks == 0 {
		return MissingTrack
	}
	if p.segments == 0 || len(p.points) == 0 {
		return EmptyTrack
	}
	return ""
}

func (p *parser) start(decoder *xml.Decoder, element xml.StartElement) (bool, Reason) {
	if len(p.path) == 0 {
		if p.seenRoot || element.Name.Local != "gpx" || !validNamespace(element.Name.Space) {
			return false, MalformedXML
		}
		p.namespace = element.Name.Space
		p.seenRoot = true
		return false, ""
	}
	if element.Name.Space != p.namespace {
		return false, ""
	}
	switch len(p.path) {
	case 1:
		return false, p.track(element.Name.Local)
	case 2:
		return false, p.segment(element.Name.Local)
	case 3:
		return p.readPoint(decoder, element)
	}
	return false, ""
}

func (p *parser) track(local string) Reason {
	if local != "trk" {
		return ""
	}
	p.tracks++
	if p.tracks > 1 {
		return MultipleTracks
	}
	return ""
}

func (p *parser) segment(local string) Reason {
	if p.path[1] != "trk" || local != "trkseg" {
		return ""
	}
	p.segments++
	if p.segments > 1 {
		return DisconnectedSegments
	}
	return ""
}

func (p *parser) readPoint(decoder *xml.Decoder, element xml.StartElement) (bool, Reason) {
	if p.path[1] != "trk" || p.path[2] != "trkseg" || element.Name.Local != "trkpt" {
		return false, ""
	}
	if len(p.points) == MaxPoints {
		return false, TooManyPoints
	}
	var raw xmlPoint
	if err := decoder.DecodeElement(&raw, &element); err != nil {
		return false, MalformedXML
	}
	point, reason := parsePoint(raw)
	if reason != "" {
		return false, reason
	}
	p.points = append(p.points, point)
	return true, ""
}

func validNamespace(space string) bool {
	return space == "" || space == "http://www.topografix.com/GPX/1/1" || space == "http://www.topografix.com/GPX/1/0"
}

func parsePoint(raw xmlPoint) (Point, Reason) {
	latitude, okLat := coordinate(raw.Latitude, -90, 90)
	longitude, okLon := coordinate(raw.Longitude, -180, 180)
	if !okLat || !okLon {
		return Point{}, InvalidCoordinate
	}
	point := Point{Latitude: latitude, Longitude: longitude}
	if raw.Elevation != nil {
		elevation, err := strconv.ParseFloat(*raw.Elevation, 64)
		if err != nil || !finite(elevation) {
			return Point{}, InvalidElevation
		}
		point.Elevation = &elevation
	}
	return point, ""
}

func coordinate(raw string, minimum, maximum float64) (float64, bool) {
	value, err := strconv.ParseFloat(raw, 64)
	return value, err == nil && finite(value) && value >= minimum && value <= maximum
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func measure(points []Point) (Track, error) {
	track := Track{Points: points}
	ascent := 0.0
	completeElevation := true
	for i, point := range points {
		if point.Elevation == nil {
			completeElevation = false
		}
		if i == 0 {
			continue
		}
		previous := points[i-1]
		track.DistanceMeters += distance(previous, point)
		if previous.Elevation != nil && point.Elevation != nil {
			ascent += math.Max(0, *point.Elevation-*previous.Elevation)
		}
	}
	if !finite(track.DistanceMeters) || track.DistanceMeters <= 0 {
		return reject(DegenerateTrack)
	}
	if completeElevation {
		track.CalculatedAscentMeters = &ascent
	}
	return track, nil
}

func distance(a, b Point) float64 {
	const radius = 6371007.180918475 // WGS 84 authalic radius in metres.
	latA, latB := a.Latitude*math.Pi/180, b.Latitude*math.Pi/180
	deltaLat := (b.Latitude - a.Latitude) * math.Pi / 180
	deltaLon := (b.Longitude - a.Longitude) * math.Pi / 180
	halfChord := math.Pow(math.Sin(deltaLat/2), 2) + math.Cos(latA)*math.Cos(latB)*math.Pow(math.Sin(deltaLon/2), 2)
	return 2 * radius * math.Asin(math.Sqrt(math.Min(1, halfChord)))
}

func reject(reason Reason) (Track, error) { return Track{}, &ValidationError{Reason: reason} }
