package routesourcing

import "errors"

var (
	// ErrDeferredNewRoute is the omission of a new route that passed source
	// derivation after the run's admission limit was spent. It is not an
	// operational error; a later run admits it.
	ErrDeferredNewRoute = errors.New("new route deferred by the run's admission limit")
	// ErrAbsenceDisabled is the omission of absence evidence in a run with an
	// admission limit: only complete runs without a limit withdraw by absence.
	ErrAbsenceDisabled = errors.New("absence withdrawals are disabled by the run's admission limit")
)

// AdmissionLimit bounds the first admissions of new routes across all scopes
// of one run, consumed in processing order. A new route is an identity
// without a synced route in the catalog; it consumes the limit only when the
// catalog admits it. A nil limit is unbounded. One run owns its limit.
type AdmissionLimit struct {
	remaining int
}

// NewAdmissionLimit admits at most n new routes; the caller validates that n
// is positive.
func NewAdmissionLimit(n int) *AdmissionLimit {
	return &AdmissionLimit{remaining: max(n, 0)}
}

func (l *AdmissionLimit) spent() bool {
	return l != nil && l.remaining == 0
}

func (l *AdmissionLimit) consume() {
	if l != nil && l.remaining > 0 {
		l.remaining--
	}
}
