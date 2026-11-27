package xunta

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

const (
	maxJoinMeters     = 5.0
	earthRadiusMeters = 6371008.8
)

var segmentName = regexp.MustCompile(`^(?:[cC][pP][oO]-)?([eE][0-9]{2}[A-Za-z]{0,2})[tT]([0-9]{2})(?:[\s-]|$)`)

func ordinalSegments(code string, placemarks []kmlPlacemark) ([][]routecatalog.Coordinate, error) {
	var parts [100][]routecatalog.Coordinate
	count := 0
	for _, mark := range placemarks {
		if len(mark.Names) == 0 {
			continue
		}
		if len(mark.Names) > 1 {
			return nil, ErrInvalidTrack
		}
		match := segmentName.FindStringSubmatch(strings.TrimSpace(mark.Names[0]))
		if match == nil || !strings.EqualFold(match[1], code) {
			continue
		}
		ordinal, _ := strconv.Atoi(match[2]) // The pattern requires two digits.
		if ordinal == 0 || parts[ordinal] != nil {
			return nil, fmt.Errorf("%w: invalid or repeated ordinal %02d", ErrInvalidTrack, ordinal)
		}
		track, err := segmentTrack(mark.kmlGeometry)
		if err != nil {
			return nil, fmt.Errorf("ordinal %02d: %w", ordinal, err)
		}
		parts[ordinal] = track
		count++
	}
	return orderedTrackParts(parts[1 : 1+count])
}

func orderedTrackParts(parts [][]routecatalog.Coordinate) ([][]routecatalog.Coordinate, error) {
	if len(parts) == 0 {
		return nil, ErrInvalidTrack
	}
	for index, part := range parts {
		if part == nil {
			return nil, fmt.Errorf("%w: missing ordinal %02d", ErrInvalidTrack, index+1)
		}
	}
	return parts, nil
}

func segmentTrack(geometry kmlGeometry) ([]routecatalog.Coordinate, error) {
	coordinates := geometry.coordinateElements(nil)
	if len(coordinates) != 1 || len(coordinates[0]) != 1 {
		return nil, ErrInvalidTrack
	}
	vertices := strings.Fields(coordinates[0][0])
	track := make([]routecatalog.Coordinate, len(vertices))
	for i, vertex := range vertices {
		point, ok := parseVertex(vertex)
		if !ok {
			return nil, ErrInvalidTrack
		}
		track[i] = point
	}
	if len(track) < 2 || !slices.ContainsFunc(track[1:], func(p routecatalog.Coordinate) bool { return p != track[0] }) {
		return nil, ErrInvalidTrack
	}
	return track, nil
}

func (geometry kmlGeometry) coordinateElements(lines [][]string) [][]string {
	for _, line := range geometry.Lines {
		lines = append(lines, line.Coordinates)
	}
	for _, group := range geometry.Groups {
		lines = group.coordinateElements(lines)
	}
	return lines
}

func parseVertex(tuple string) (routecatalog.Coordinate, bool) {
	longitude, remainder, found := strings.Cut(tuple, ",")
	if !found {
		return routecatalog.Coordinate{}, false
	}
	latitude, elevation, hasElevation := strings.Cut(remainder, ",")
	if hasElevation {
		z, err := strconv.ParseFloat(elevation, 64)
		if err != nil || math.IsNaN(z) || math.IsInf(z, 0) {
			return routecatalog.Coordinate{}, false
		}
	}
	lon, lonErr := strconv.ParseFloat(longitude, 64)
	lat, latErr := strconv.ParseFloat(latitude, 64)
	return routecatalog.Coordinate{Latitude: lat, Longitude: lon},
		lonErr == nil && latErr == nil && math.Abs(lon) <= 180 && math.Abs(lat) <= 90
}

func joinTrack(parts [][]routecatalog.Coordinate) ([]routecatalog.Coordinate, []float64, error) {
	track := parts[0]
	joins := make([]float64, 0, len(parts)-1)
	// The inclusive boundary allows for rounding in the spherical calculation.
	const roundingMeters = 1e-9
	for i, next := range parts[1:] {
		attach := closestJoin(track, next, i == 0)
		if attach.meters > maxJoinMeters+roundingMeters {
			return nil, nil, fmt.Errorf("%w: gap of %.2f m before ordinal %02d", ErrDiscontinuousTrack, attach.meters, i+2)
		}
		if attach.reverseTrack {
			slices.Reverse(track)
		}
		if attach.reverseNext {
			slices.Reverse(next)
		}
		track = append(track, next[1:]...)
		joins = append(joins, attach.meters)
	}
	return track, joins, nil
}

type attachment struct {
	meters                    float64
	reverseTrack, reverseNext bool
}

func closestJoin(track, next []routecatalog.Coordinate, firstJoin bool) attachment {
	end := track[len(track)-1]
	nextEnd := next[len(next)-1]
	options := []attachment{
		{meters: distance(end, next[0])},
		{meters: distance(end, nextEnd), reverseNext: true},
	}
	// Orient the first pair from its nearest endpoints. Later segments can
	// flip individually but cannot reverse the chain already assembled.
	if firstJoin {
		options = append(options,
			attachment{meters: distance(track[0], next[0]), reverseTrack: true},
			attachment{meters: distance(track[0], nextEnd), reverseTrack: true, reverseNext: true},
		)
	}
	return slices.MinFunc(options, func(a, b attachment) int { return cmp.Compare(a.meters, b.meters) })
}

func seedEndpointsMatch(track []routecatalog.Coordinate) bool {
	// The independently located landmarks delimit the tourist stage. The
	// 150 m allowance covers the difference between each landmark's point
	// and the trail endpoint in the pinned distribution.
	const landmarkRadiusMeters = 150
	start := routecatalog.Coordinate{Latitude: 42.968802, Longitude: -8.441743}   // Oroso town hall
	end := routecatalog.Coordinate{Latitude: 42.88065530, Longitude: -8.54593100} // Santiago cathedral
	return distance(track[0], start) <= landmarkRadiusMeters && distance(track[len(track)-1], end) <= landmarkRadiusMeters
}

func distance(a, b routecatalog.Coordinate) float64 {
	const radians = math.Pi / 180
	latSin := math.Sin((b.Latitude - a.Latitude) * radians / 2)
	lonSin := math.Sin((b.Longitude - a.Longitude) * radians / 2)
	h := latSin*latSin + math.Cos(a.Latitude*radians)*math.Cos(b.Latitude*radians)*lonSin*lonSin
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(min(1, h)))
}
