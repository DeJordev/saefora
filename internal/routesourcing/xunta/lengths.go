package xunta

import "github.com/DeJordev/saefora/internal/routecatalog"

// An assembled stage is accredited as whole when its length lies within this
// inclusive band around the official length. Truncated prefixes fall well
// below it, and every verified stage lies well inside it.
const (
	minOfficialLengthRatio = 0.85
	maxOfficialLengthRatio = 1.15
	// lengthRoundingMeters keeps the exact band limits inclusive despite
	// rounding in the spherical calculation.
	lengthRoundingMeters = 1e-9
)

// officialLengthsMeters lists the official length of each stage published by
// Turismo de Galicia on caminodesantiago.gal; the testdata README cites the
// source and consultation date. A stage absent from this table is never
// published.
var officialLengthsMeters = map[string]float64{
	"0004/e01":   22200,
	"0004/e02":   25100,
	"0004/e04":   25100,
	"0004/e05":   14600,
	"0004/e08":   20200,
	"0049/e01":   15400,
	"0049/e01v":  32600,
	"0049/e03":   34700,
	"0049/e04":   24200,
	"0049/e05":   16100,
	"0076/e02":   19800,
	"0076/e05":   28400,
	"0076/e08":   20200,
	"0255/e01":   20900,
	"0255/e02":   34300,
	"0255/e03a":  5000,
	"0255/e03b":  20700,
	"0255/e06a":  3300,
	"0256/e01":   18100,
	"0256/e02":   16400,
	"0256/e03":   18200,
	"0256/e05":   18800,
	"0256/e06":   25200,
	"0258/e01a":  26900,
	"0258/e02a":  35500,
	"0258/e02b":  41700,
	"0258/e03ac": 19000,
	"0258/e03b":  34800,
	"0258/e04ac": 34600,
	"0258/e06":   22900,
	"0258/e07":   15000,
	"0258/e08":   18600,
	"0258/e09":   33600,
	"0258/e10":   16700,
	"0259/e01":   28200,
	"0259/e01v":  31200,
	"0259/e02":   21900,
	"0259/e03":   20600,
	"0259/e04":   19000,
	"0259/e05":   40200,
	"0259/e06":   22200,
	"0259/e07":   18400,
	"0390/e01":   26500,
	"0390/e02":   14200,
	"0390/e03":   26900,
	"0390/e04":   36500,
	"0390/e05":   30700,
	"0390/e06":   26200,
	"0390/e07":   27900,
	"0390/e08":   33600,
	"0390/e09":   16700,
	"0391/e02":   18600,
	"0391/e03":   26800,
	"0391/e04":   16300,
}

// verifyLengths withdraws the track of every assembled stage that lacks a
// pinned official length or falls outside its band. A geometry error is kept.
func verifyLengths(stages []Stage) []Stage {
	for i, stage := range stages {
		if stage.Err != nil {
			continue
		}
		official, ok := officialLengthsMeters[stage.Identity.Key]
		switch {
		case !ok:
			stages[i].Err = ErrUnverifiedLength
		case !withinOfficialLength(trackLengthMeters(stage.Track), official):
			stages[i].Err = ErrLengthOutOfRange
		default:
			continue
		}
		stages[i].Track, stages[i].JoinsMeters = nil, nil
	}
	return stages
}

func withinOfficialLength(length, official float64) bool {
	return length >= official*minOfficialLengthRatio-lengthRoundingMeters &&
		length <= official*maxOfficialLengthRatio+lengthRoundingMeters
}

func trackLengthMeters(track []routecatalog.Coordinate) float64 {
	var total float64
	for i := 1; i < len(track); i++ {
		total += distance(track[i-1], track[i])
	}
	return total
}
