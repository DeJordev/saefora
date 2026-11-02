// Package search finds transient geographic-name candidates for one search
// text. Its orchestration reads the source ports and logs nothing. Admission
// is pure: it decides which source candidates may become results, from their
// documented source type and, for NGBE names, from the official item's class
// code and a verified identifier and point join. It never classifies through
// a name, label, address or province, never merges candidates across sources
// and performs no I/O.
package search

import (
	"math"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbeclassification"
)

// admission is the outcome of admitting one candidate. Only admitted yields
// a result; the others say why it was left out, without any private cause.
type admission int

const (
	admitted admission = iota
	// excludedClass is a documented excluded NGBE class: a complete answer.
	excludedClass
	// unknownClass is a code outside the documented families or shape.
	unknownClass
	// invalidRecord is a candidate or item missing identity, name or a
	// finite WGS 84 point, rejected before its class or join is judged.
	invalidRecord
	// joinMismatch is an item whose identifier differs from the candidate's
	// or whose point lies more than joinToleranceMetres away.
	joinMismatch
)

// marksIncomplete reports whether the outcome leaves the result list
// possibly incomplete. A documented excluded class does not: it is a known
// answer, not a lost one.
func (a admission) marksIncomplete() bool {
	return a != admitted && a != excludedClass
}

const (
	// joinToleranceMetres is the inclusive haversine distance within which
	// the candidate and item points are the same place.
	joinToleranceMetres = 5.0
	// earthRadiusMetres is the mean Earth radius.
	earthRadiusMetres = 6_371_008.8
)

// admitPopulation admits a CartoCiudad population by its documented type. It
// keeps the source identity and labels and drops any point, because the
// source only supplies a placeholder: the population stays unresolved.
func admitPopulation(candidate locationexperience.SourceCandidate) (locationexperience.GeographicNameCandidate, admission) {
	if candidate.Source != locationexperience.SourceCartoCiudadPopulation || candidate.ID == "" || candidate.Name == "" {
		return locationexperience.GeographicNameCandidate{}, invalidRecord
	}
	return locationexperience.GeographicNameCandidate{
		Source:       candidate.Source,
		ID:           candidate.ID,
		Name:         candidate.Name,
		Municipality: candidate.Municipality,
		Province:     candidate.Province,
	}, admitted
}

// admitNGBE admits an NGBE candidate only when its official item has the
// same identifier, a point within joinToleranceMetres of the candidate's and
// a code in a permitted family. The result shows the official name, code and
// point; the candidate contributes only its identifier and labels.
func admitNGBE(candidate locationexperience.SourceCandidate, item locationexperience.NGBEItem) (locationexperience.GeographicNameCandidate, admission) {
	if !isUsableNGBE(candidate, item) {
		return locationexperience.GeographicNameCandidate{}, invalidRecord
	}
	if candidate.ID != item.ID || !withinJoinTolerance(distanceMetres(*candidate.Point, item.Point)) {
		return locationexperience.GeographicNameCandidate{}, joinMismatch
	}
	if class := classOf(item.Code); class != admitted {
		return locationexperience.GeographicNameCandidate{}, class
	}
	return locationexperience.GeographicNameCandidate{
		Source:       candidate.Source,
		ID:           item.ID,
		Name:         item.Name,
		NGBECode:     item.Code,
		Municipality: candidate.Municipality,
		Province:     candidate.Province,
		Coordinate:   &item.Point,
	}, admitted
}

func isUsableNGBE(candidate locationexperience.SourceCandidate, item locationexperience.NGBEItem) bool {
	return candidate.Source == locationexperience.SourceNGBE && candidate.ID != "" && item.Name != "" &&
		candidate.Point != nil && isWGS84(*candidate.Point) && isWGS84(item.Point)
}

func isWGS84(point hiking.Coordinate) bool {
	return math.Abs(point.Latitude) <= 90 && math.Abs(point.Longitude) <= 180
}

// classOf maps the shared NGBE classification of an exact code to admitted,
// excludedClass or unknownClass.
func classOf(code string) admission {
	switch ngbeclassification.Classify(code) {
	case ngbeclassification.Permitted:
		return admitted
	case ngbeclassification.Excluded:
		return excludedClass
	default:
		return unknownClass
	}
}

// withinJoinTolerance includes the tolerance itself. It is separate from
// distanceMetres because no pair of float coordinates is exactly 5 m apart.
func withinJoinTolerance(metres float64) bool {
	return metres <= joinToleranceMetres
}

// distanceMetres is the haversine distance between two WGS 84 points.
func distanceMetres(a, b hiking.Coordinate) float64 {
	const radians = math.Pi / 180
	dLatitude := (b.Latitude - a.Latitude) * radians
	dLongitude := (b.Longitude - a.Longitude) * radians
	h := math.Pow(math.Sin(dLatitude/2), 2) +
		math.Cos(a.Latitude*radians)*math.Cos(b.Latitude*radians)*math.Pow(math.Sin(dLongitude/2), 2)
	return 2 * earthRadiusMetres * math.Asin(math.Sqrt(math.Min(1, h)))
}
