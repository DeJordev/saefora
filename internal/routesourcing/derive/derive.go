package derive

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

const (
	sampleStepMeters         = 25
	elevationThresholdMeters = 5
	pointGapMeters           = 4000
	maxDurationMinutes       = 720
	earthRadiusMeters        = 6371008.8
)

var (
	// ErrInsufficientEvaluationPoints means the track has fewer than three distinct positions.
	ErrInsufficientEvaluationPoints = errors.New("insufficient_evaluation_points")
	// ErrDurationOutOfRange means the source or derived duration falls outside 1–720 minutes.
	ErrDurationOutOfRange = errors.New("duration_out_of_range")
)

// Point identifies a selected original vertex and its position along the track.
type Point struct {
	Coordinate      routecatalog.Coordinate
	VertexIndex     int
	AlongMeters     float64
	ElevationMeters float64
}

// Result contains the derived route measurements and evaluation points in track order.
// Ascent and descent are rounded to whole meters. Duration uses the unrounded measurements.
type Result struct {
	LengthMeters       float64
	AscentMeters       int
	DescentMeters      int
	DurationMinutes    int
	DurationFromSource bool
	Points             []Point
}

type vertex struct {
	along, elevation float64
}

type climb struct {
	reference, up, down float64
}

// Route derives measurements for a normalized track. A declared duration of
// zero is absent and enables the DIN 33466 estimate.
func Route(track []routecatalog.Coordinate, declaredMinutes int, grid *Grid) (Result, error) {
	if len(track) < 3 {
		return Result{}, ErrInsufficientEvaluationPoints
	}
	vertices, changes, err := sampleTrack(track, grid)
	if err != nil {
		return Result{}, err
	}
	length := vertices[len(vertices)-1].along
	indices := selectPoints(vertices)
	if len(indices) < 3 {
		return Result{}, ErrInsufficientEvaluationPoints
	}
	ascent, descent := math.Round(changes.up), math.Round(changes.down)
	if ascent >= float64(math.MaxInt) || descent >= float64(math.MaxInt) {
		return Result{}, fmt.Errorf("%w: accumulated elevation change is out of range", ErrElevationUnavailable)
	}
	minutes, err := durationMinutes(declaredMinutes, length, changes)
	if err != nil {
		return Result{}, err
	}
	result := Result{
		LengthMeters:       length,
		AscentMeters:       int(ascent),
		DescentMeters:      int(descent),
		DurationMinutes:    minutes,
		DurationFromSource: declaredMinutes != 0,
		Points:             make([]Point, 0, len(indices)),
	}
	for _, index := range indices {
		v := vertices[index]
		result.Points = append(result.Points, Point{
			Coordinate: track[index], VertexIndex: index, AlongMeters: v.along, ElevationMeters: v.elevation,
		})
	}
	return result, nil
}

func sampleTrack(track []routecatalog.Coordinate, grid *Grid) ([]vertex, climb, error) {
	first, err := grid.Elevation(track[0])
	if err != nil {
		return nil, climb{}, fmt.Errorf("sample initial vertex: %w", err)
	}
	changes := climb{reference: first}
	vertices := make([]vertex, len(track))
	vertices[0].elevation = first
	for i := 1; i < len(track); i++ {
		a, b := track[i-1], track[i]
		if !validCoordinate(a) || !validCoordinate(b) {
			return nil, climb{}, fmt.Errorf("%w: invalid coordinate in segment %d", ErrElevationUnavailable, i)
		}
		length := distance(a, b)
		z, err := sampleSegment(a, b, length, grid, &changes)
		if err != nil {
			return nil, climb{}, fmt.Errorf("sample segment %d: %w", i, err)
		}
		vertices[i] = vertex{vertices[i-1].along + length, z}
	}
	return vertices, changes, nil
}

func sampleSegment(a, b routecatalog.Coordinate, length float64, grid *Grid, changes *climb) (float64, error) {
	steps := max(1, int(math.Ceil(length/sampleStepMeters)))
	var elevation float64
	for step := 1; step <= steps; step++ {
		point := b
		if step < steps {
			fraction := float64(step) / float64(steps)
			point = routecatalog.Coordinate{
				Latitude:  a.Latitude + fraction*(b.Latitude-a.Latitude),
				Longitude: a.Longitude + fraction*(b.Longitude-a.Longitude),
			}
		}
		z, err := grid.Elevation(point)
		if err != nil {
			return 0, err
		}
		elevation = z
		changes.record(z)
	}
	return elevation, nil
}

func (c *climb) record(z float64) {
	delta := z - c.reference
	switch {
	case delta >= elevationThresholdMeters:
		c.up += delta
	case delta <= -elevationThresholdMeters:
		c.down -= delta
	default:
		return
	}
	c.reference = z
}

func validCoordinate(p routecatalog.Coordinate) bool {
	return finite(p.Latitude) && finite(p.Longitude) && math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180
}

func distance(a, b routecatalog.Coordinate) float64 {
	lat1, lat2 := a.Latitude*math.Pi/180, b.Latitude*math.Pi/180
	dLat, dLon := lat2-lat1, (b.Longitude-a.Longitude)*math.Pi/180
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(lat1)*math.Cos(lat2)*math.Pow(math.Sin(dLon/2), 2)
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(min(1, h)))
}

func durationMinutes(declaredMinutes int, length float64, changes climb) (int, error) {
	minutes := float64(declaredMinutes)
	if minutes == 0 {
		horizontal := length / 4000
		vertical := changes.up/300 + changes.down/500
		minutes = math.Ceil(60 * (max(horizontal, vertical) + min(horizontal, vertical)/2))
	}
	if minutes < 1 || minutes > maxDurationMinutes {
		return 0, ErrDurationOutOfRange
	}
	return int(minutes), nil
}

func selectPoints(vertices []vertex) []int {
	last := len(vertices) - 1
	if vertices[last].along == 0 {
		return nil
	}
	summit := 0
	for i, v := range vertices {
		if v.elevation > vertices[summit].elevation {
			summit = i
		}
	}
	chosen := []int{0, last}
	if vertices[summit].along > 0 && vertices[summit].along < vertices[last].along {
		chosen = []int{0, summit, last}
	}
	for len(chosen) < 5 {
		index, gap := longestGapMidpoint(vertices, chosen)
		if index < 0 || len(chosen) >= 3 && gap <= pointGapMeters {
			break
		}
		chosen = append(chosen, index)
		slices.Sort(chosen)
	}
	return chosen
}

func longestGapMidpoint(vertices []vertex, chosen []int) (int, float64) {
	best, longest := -1, 0.0
	for i := 1; i < len(chosen); i++ {
		start, end := chosen[i-1], chosen[i]
		gap := vertices[end].along - vertices[start].along
		if gap <= longest {
			continue
		}
		if candidate := nearestMidpoint(vertices, start, end); candidate >= 0 {
			best, longest = candidate, gap
		}
	}
	return best, longest
}

func nearestMidpoint(vertices []vertex, start, end int) int {
	left, right := vertices[start].along, vertices[end].along
	mid := (left + right) / 2
	best, distance := -1, math.Inf(1)
	for i := start + 1; i < end; i++ {
		along := vertices[i].along
		delta := math.Abs(along - mid)
		if left < along && along < right && delta < distance {
			best, distance = i, delta
		}
	}
	return best
}
