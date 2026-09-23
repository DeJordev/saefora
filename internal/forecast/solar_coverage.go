package forecast

import "time"

// SolarCoverageRange derives the inclusive UTC civil-date range for solar
// information from every confirmed instant in a numeric response. It returns
// false when the response confirms no valid instant.
func SolarCoverageRange(response NumericForecast) (start, end CivilDate, ok bool) {
	include := func(instant time.Time) {
		if instant.IsZero() {
			return
		}
		date := civilDateOf(instant)
		if !ok {
			start, end, ok = date, date, true
			return
		}
		if civilDateBefore(date, start) {
			start = date
		}
		if civilDateBefore(end, date) {
			end = date
		}
	}

	for _, value := range response.Values {
		include(value.ValidInstant)
	}
	for _, condition := range response.SkyConditions {
		include(condition.ValidInstant)
	}
	for _, absence := range response.Absences {
		include(absence.ValidInstant)
	}
	return start, end, ok
}

func civilDateOf(t time.Time) CivilDate {
	utc := t.UTC()
	return CivilDate{Year: utc.Year(), Month: utc.Month(), Day: utc.Day()}
}

func civilDateBefore(a, b CivilDate) bool {
	if a.Year != b.Year {
		return a.Year < b.Year
	}
	if a.Month != b.Month {
		return a.Month < b.Month
	}
	return a.Day < b.Day
}
