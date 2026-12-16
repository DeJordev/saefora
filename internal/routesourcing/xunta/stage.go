package xunta

import (
	"encoding/xml"
	"errors"
	"regexp"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

var (
	// ErrInvalidTrack identifies a stage without one usable chain of ordinal segments.
	ErrInvalidTrack = errors.New("invalid Xunta stage track")
	// ErrDiscontinuousTrack identifies a gap greater than five metres between segments.
	ErrDiscontinuousTrack = errors.New("discontinuous Xunta stage track")
	// ErrUnverifiedLength identifies an assembled stage without a pinned
	// official length.
	ErrUnverifiedLength = errors.New("unverified Xunta stage length")
	// ErrLengthOutOfRange identifies an assembled stage whose length falls
	// outside 85 %–115 % of its pinned official length.
	ErrLengthOutOfRange = errors.New("Xunta stage length out of official range")
)

// Stage is one named folder in the dataset inventory. Err describes why an
// identified stage lacks a usable Track. JoinsMeters follows track order and
// gives the measured gap at each join before dropping the next start vertex.
type Stage struct {
	Identity    syncedroute.Identity
	Name        syncedroute.Name
	Track       []routecatalog.Coordinate
	JoinsMeters []float64
	Err         error
}

type kmlDocument struct {
	XMLName   xml.Name `xml:"http://www.opengis.net/kml/2.2 kml"`
	Documents []struct {
		Folders []kmlFolder `xml:"http://www.opengis.net/kml/2.2 Folder"`
	} `xml:"http://www.opengis.net/kml/2.2 Document"`
}

type kmlFolder struct {
	Names      []string       `xml:"http://www.opengis.net/kml/2.2 name"`
	Folders    []kmlFolder    `xml:"http://www.opengis.net/kml/2.2 Folder"`
	Placemarks []kmlPlacemark `xml:"http://www.opengis.net/kml/2.2 Placemark"`
}

type kmlPlacemark struct {
	Names []string `xml:"http://www.opengis.net/kml/2.2 name"`
	kmlGeometry
}

type kmlGeometry struct {
	Lines []struct {
		Coordinates []string `xml:"http://www.opengis.net/kml/2.2 coordinates"`
	} `xml:"http://www.opengis.net/kml/2.2 LineString"`
	Groups []kmlGeometry `xml:"http://www.opengis.net/kml/2.2 MultiGeometry"`
}

var stageCode = regexp.MustCompile(`^([eE][0-9]{2}[A-Za-z]{0,2})(?:\s*-|$)`)

func collectStages(stages []Stage, folders []kmlFolder, dataset string) ([]Stage, error) {
	for _, folder := range folders {
		if len(folder.Names) > 1 {
			return nil, errors.New("ambiguous folder name in Xunta KML")
		}
		if len(folder.Names) == 1 {
			name := strings.TrimSpace(folder.Names[0])
			if match := stageCode.FindStringSubmatch(name); match != nil {
				stages = append(stages, readStage(dataset, strings.ToLower(match[1]), strings.TrimSpace(name[len(match[0]):]), folder.Placemarks))
			}
		}
		var err error
		stages, err = collectStages(stages, folder.Folders, dataset)
		if err != nil {
			return nil, err
		}
	}
	return stages, nil
}

func readStage(dataset, code, name string, placemarks []kmlPlacemark) Stage {
	stage := Stage{
		Identity: syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: dataset + "/" + code},
		Name:     syncedroute.Name{Text: name, Language: "und"},
	}
	if name == "" {
		stage.Err = errors.New("Xunta stage has no name")
		return stage
	}
	parts, err := ordinalSegments(code, placemarks)
	if err != nil {
		stage.Err = err
		return stage
	}
	stage.Track, stage.JoinsMeters, stage.Err = joinTrack(parts)
	return stage
}
