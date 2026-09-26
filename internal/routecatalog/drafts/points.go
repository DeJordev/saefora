package drafts

import (
	"fmt"
	"math"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

func resolvePoints(selections *[]PointSelection, rawGPX []byte) (bool, []StoredPoint, error) {
	if selections == nil {
		return false, nil, nil
	}

	pts := *selections
	if len(pts) > 5 {
		return false, nil, ErrInvalidPointCount
	}

	track, err := gpx.Parse(rawGPX)
	if err != nil {
		return false, nil, fmt.Errorf("parse raw gpx for point validation: %w", err)
	}

	storedPoints := make([]StoredPoint, len(pts))
	for i, p := range pts {
		prevIndex := -1
		if i > 0 {
			prevIndex = pts[i-1].GPXIndex
		}
		sp, err := convertPointSelection(p, track.Points, i, prevIndex)
		if err != nil {
			return false, nil, err
		}
		storedPoints[i] = sp
	}

	return true, storedPoints, nil
}

func convertPointSelection(p PointSelection, trackPoints []gpx.Point, ordinal int, prevIndex int) (StoredPoint, error) {
	if p.GPXIndex < 0 || p.GPXIndex >= len(trackPoints) {
		return StoredPoint{}, ErrPointIndexOutOfRange
	}
	if ordinal > 0 && p.GPXIndex <= prevIndex {
		return StoredPoint{}, ErrInvalidPointOrder
	}

	sp := StoredPoint{
		Ordinal:            ordinal,
		GPXIndex:           p.GPXIndex,
		GPXElevationMeters: trackPoints[p.GPXIndex].Elevation,
	}

	if p.EditorialAltitude != nil {
		alt := p.EditorialAltitude.AltitudeMeters
		if alt < 0 || math.IsNaN(alt) || math.IsInf(alt, 0) {
			return StoredPoint{}, ErrInvalidAltitude
		}
		trimmedSource := strings.TrimSpace(p.EditorialAltitude.Source)
		if trimmedSource == "" {
			return StoredPoint{}, ErrInvalidAltitude
		}
		sp.EditorialAltitudeMeters = &alt
		sp.EditorialAltitudeSource = &trimmedSource
	}

	return sp, nil
}
