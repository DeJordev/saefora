package xunta

import "github.com/DeJordev/saefora/internal/routecatalog"

// landmarkRadiusMeters covers the difference between each landmark's point
// and the trail endpoint in the pinned distribution.
const landmarkRadiusMeters = 150

// endpoints are independently located landmarks that delimit a stage, in
// the direction of travel. A joined chain of segments can still be a prefix
// of the stage; reaching both landmarks accredits that it is whole.
type endpoints struct {
	start, end routecatalog.Coordinate
}

var santiagoCathedral = coordinate(42.88065530, -8.54593100)

// landmarks lists the stages whose endpoints have been located from a source
// independent of the KMZ; the testdata README cites each source. A stage
// absent from this table is never published.
var landmarks = map[string]endpoints{
	// Triacastela pilgrim hostel (CartoCiudad) to Sarria town hall (Xunta).
	"0004/e02": {start: coordinate(42.755505, -7.235492), end: coordinate(42.777011, -7.416142)},
	// Capela das Neves in Portomarín (CartoCiudad) to Palas de Rei town hall (Xunta).
	"0004/e04": {start: coordinate(42.805204, -7.617010), end: coordinate(42.873185, -7.869161)},
	// Oroso town hall (Xunta) to Santiago cathedral (Turismo de Santiago).
	"0049/e05": {start: coordinate(42.968802, -8.441743), end: santiagoCathedral},
	// San Romao da Retorta parish (CartoCiudad) to Melide town hall (Xunta).
	"0076/e05": {start: coordinate(42.955468, -7.737293), end: coordinate(42.915260, -8.016565)},
}

func coordinate(latitude, longitude float64) routecatalog.Coordinate {
	return routecatalog.Coordinate{Latitude: latitude, Longitude: longitude}
}

// verifyEndpoints withdraws the track of every assembled stage that lacks
// pinned landmarks or does not reach both of them.
func verifyEndpoints(stages []Stage) []Stage {
	for i, stage := range stages {
		if stage.Err != nil {
			continue
		}
		pinned, ok := landmarks[stage.Identity.Key]
		if !ok || !reaches(stage.Track, pinned) {
			stages[i].Track, stages[i].JoinsMeters, stages[i].Err = nil, nil, ErrUnverifiedEndpoints
		}
	}
	return stages
}

func reaches(track []routecatalog.Coordinate, pinned endpoints) bool {
	return distance(track[0], pinned.start) <= landmarkRadiusMeters &&
		distance(track[len(track)-1], pinned.end) <= landmarkRadiusMeters
}
