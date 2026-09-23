package forecast

import (
	"testing"
	"time"
)

func TestSolarCoverageRangeIncludesEveryConfirmedInstant(t *testing.T) {
	point := Point{Longitude: -8.5, Latitude: 43.2}
	response := NumericForecast{
		Values:        []NumericValue{{ValidInstant: time.Date(2026, 9, 21, 23, 0, 0, 0, time.UTC)}},
		SkyConditions: []SkyCondition{{ValidInstant: time.Date(2026, 9, 22, 2, 0, 0, 0, time.UTC)}},
		Absences:      []NumericAbsence{{Cause: CauseSourceAbsent, RequestedPoint: point, ValidInstant: time.Date(2026, 9, 20, 22, 0, 0, 0, time.UTC)}},
	}

	start, end, ok := SolarCoverageRange(response)
	if !ok {
		t.Fatal("expected confirmed instants to define solar coverage")
	}
	if start != (CivilDate{Year: 2026, Month: time.September, Day: 20}) || end != (CivilDate{Year: 2026, Month: time.September, Day: 22}) {
		t.Fatalf("unexpected coverage range: [%+v, %+v]", start, end)
	}
}

func TestSolarCoverageRangeReturnsFalseWithoutConfirmedInstants(t *testing.T) {
	_, _, ok := SolarCoverageRange(NumericForecast{Absences: []NumericAbsence{{Cause: CauseTargetError}}})
	if ok {
		t.Fatal("expected a wholly unconfirmed response to have no solar coverage")
	}
}
