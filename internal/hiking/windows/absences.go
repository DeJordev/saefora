package windows

import (
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

// A narrower explicit absence describes an expected gap more precisely.
func numericAbsenceCause(absences []hiking.Absence, variable hiking.Variable, instant time.Time) hiking.AbsenceCause {
	for _, scope := range [...]hiking.AbsenceScope{hiking.ScopeInstant, hiking.ScopeVariable, hiking.ScopePoint} {
		for _, absence := range absences {
			if absence.Scope != scope {
				continue
			}
			switch scope {
			case hiking.ScopeInstant:
				if absence.Variable == variable && absence.Instant.Equal(instant) {
					return absence.Cause
				}
			case hiking.ScopeVariable:
				if absence.Variable == variable {
					return absence.Cause
				}
			case hiking.ScopePoint:
				return absence.Cause
			}
		}
	}
	return hiking.CauseMissing
}

func solarAbsenceCause(absences []hiking.SolarAbsence, date hiking.CivilDate) hiking.AbsenceCause {
	for _, scope := range [...]hiking.SolarAbsenceScope{hiking.SolarScopeDay, hiking.SolarScopeAll} {
		for _, absence := range absences {
			if absence.Scope != scope {
				continue
			}
			if scope == hiking.SolarScopeAll || absence.Date == date {
				return absence.Cause
			}
		}
	}
	return hiking.CauseMissing
}
