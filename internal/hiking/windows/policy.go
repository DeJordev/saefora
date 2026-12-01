package windows

import (
	"math"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

// The hiking-v1 policy keeps its version, boundaries and margins together.
const (
	// PolicyVersion identifies the rules used to classify hiking conditions.
	PolicyVersion              = "hiking-v1"
	precipitationMixed         = 0.2  // mm
	precipitationUnfavorable   = 2.0  // mm
	windMixed                  = 20.0 // km/h
	windUnfavorable            = 35.0 // km/h
	temperatureUnfavorableLow  = 0.0  // °C
	temperatureFavorableLow    = 5.0  // °C
	temperatureMixedHigh       = 25.0 // °C
	temperatureUnfavorableHigh = 30.0 // °C
	windConversion             = 3.6  // m/s to km/h
	windPrecision              = 10.0 // tenths of km/h
	daylightMargin             = 30 * time.Minute
	snowMargin                 = 200.0          // metres; HE-05
	staleRunThreshold          = 36 * time.Hour // HE-05
)

// IsStaleRunAge reports whether a run exceeds the hiking policy age limit.
func IsStaleRunAge(age time.Duration) bool {
	return age > staleRunThreshold
}

func classifyPrecipitation(mm float64) hiking.Category {
	if mm >= precipitationUnfavorable {
		return hiking.CategoryUnfavorable
	}
	if mm >= precipitationMixed {
		return hiking.CategoryMixed
	}
	return hiking.CategoryFavorable
}

func classifyWind(metresPerSecond float64) hiking.Category {
	kilometresPerHour := windKilometresPerHour(metresPerSecond)
	if kilometresPerHour >= windUnfavorable {
		return hiking.CategoryUnfavorable
	}
	if kilometresPerHour >= windMixed {
		return hiking.CategoryMixed
	}
	return hiking.CategoryFavorable
}

func windKilometresPerHour(metresPerSecond float64) float64 {
	return math.Round(metresPerSecond*windConversion*windPrecision) / windPrecision
}

func classifyTemperature(celsius float64) hiking.Category {
	if celsius < temperatureUnfavorableLow || celsius >= temperatureUnfavorableHigh {
		return hiking.CategoryUnfavorable
	}
	if celsius < temperatureFavorableLow || celsius >= temperatureMixedHigh {
		return hiking.CategoryMixed
	}
	return hiking.CategoryFavorable
}

func classifyDaylight(start, end time.Time, solar hiking.SolarDay) hiking.Category {
	startYear, startMonth, startDay := start.UTC().Date()
	endYear, endMonth, endDay := end.UTC().Date()
	if startYear != endYear || startMonth != endMonth || startDay != endDay {
		return hiking.CategoryUnfavorable
	}
	if !start.Before(solar.Sunrise) && !end.After(solar.Sunset) {
		return hiking.CategoryFavorable
	}
	if !start.Before(solar.Sunrise.Add(-daylightMargin)) && !end.After(solar.Sunset.Add(daylightMargin)) {
		return hiking.CategoryMixed
	}
	return hiking.CategoryUnfavorable
}
