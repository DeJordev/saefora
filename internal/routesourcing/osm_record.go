package routesourcing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
)

// osmProvenance is the ODbL provenance shared by every OSM record.
var osmProvenance = syncedroute.Source{
	License:        "ODbL 1.0",
	LicenseURL:     "https://opendatacommons.org/licenses/odbl/1-0/",
	Attribution:    "© Contribuidores de OpenStreetMap",
	AttributionURL: "https://www.openstreetmap.org/copyright",
	Author:         "Contribuidores de OpenStreetMap",
}

// mdt25Elevation identifies the IGN elevation model under CC BY 4.0.
var mdt25Elevation = syncedroute.Elevation{
	Model:       "IGN MDT25",
	License:     "CC BY 4.0",
	LicenseURL:  "https://creativecommons.org/licenses/by/4.0/",
	Attribution: "scne.es",
}

// osmRecord assembles the catalog record of a normalized relation and its
// derivation. updatedOn is the relation's version timestamp.
func osmRecord(relation osmapi.Relation, derived derive.Result, elevationSHA256 string, extracted time.Time) syncedroute.Record {
	record := syncedroute.Record{
		Identity:        relation.Identity,
		Name:            relation.Name,
		Track:           relation.Track,
		DistanceMeters:  derived.LengthMeters,
		AscentMeters:    float64(derived.AscentMeters),
		DurationMinutes: derived.DurationMinutes,
		DurationKind:    syncedroute.DurationEstimated,
		Points:          make([]syncedroute.Point, len(derived.Points)),
		Source:          osmProvenance,
		Elevation:       mdt25Elevation,
	}
	if derived.DurationFromSource {
		record.DurationKind = syncedroute.DurationDeclared
	}
	for i, point := range derived.Points {
		record.Points[i] = syncedroute.Point{TrackIndex: point.VertexIndex, AltitudeMeters: point.ElevationMeters}
	}
	record.Source.URL = "https://www.openstreetmap.org/" + relation.Identity.Key
	record.Source.ExtractedAt = extracted
	// Normalize requires the version timestamp, so the record is always dated.
	updated := relation.Timestamp.UTC()
	record.Source.UpdatedOn, record.Source.UpdatedOnKind = &updated, syncedroute.UpdatedOnSourceRecord
	record.Source.Version = strconv.Itoa(relation.Version)
	record.Elevation.InputSHA256 = elevationSHA256
	record.Source.ContentSHA256 = contentDigest(relation, record)
	return record
}

// contentDigest covers what a revision publishes: the normalized relation,
// the derived measurements and points, and the source provenance, including
// the relation version and its date. It excludes the extraction instant and
// the coverage bytes, which are transport metadata: a new response alone is
// not a new revision.
func contentDigest(relation osmapi.Relation, record syncedroute.Record) string {
	content := struct {
		Relation                     string
		Distance, Ascent             float64
		Duration                     int
		DurationKind                 string
		Points                       []syncedroute.Point
		URL, License, LicenseURL     string
		Attribution, AttributionURL  string
		Author, Version              string
		UpdatedOn                    time.Time
		Model, ElevationLicense      string
		ElevationURL, ElevationOwner string
	}{
		relation.ContentSHA256, record.DistanceMeters, record.AscentMeters, record.DurationMinutes, record.DurationKind,
		record.Points, record.Source.URL, record.Source.License, record.Source.LicenseURL,
		record.Source.Attribution, record.Source.AttributionURL, record.Source.Author,
		record.Source.Version, *record.Source.UpdatedOn,
		record.Elevation.Model, record.Elevation.License, record.Elevation.LicenseURL, record.Elevation.Attribution,
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		panic(fmt.Sprintf("encode osm record content: %v", err)) // Strings, finite floats and parsed RFC 3339 times always encode.
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
