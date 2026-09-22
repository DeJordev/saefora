package forecast

import (
	"context"
	"time"
)

// NumericForecast is one provider response after normalization. RawResponse
// remains the exact provider body for diagnostic retention; Values and
// SkyConditions are the source-independent archive candidates.
type NumericForecast struct {
	Model         string
	Grid          string
	ModelRun      time.Time
	RawResponse   []byte
	Values        []NumericValue
	SkyConditions []SkyCondition
	Absences      []NumericAbsence
}

// NumericProvider fetches and normalizes one target's numeric forecast. The
// provider adapter owns HTTP and provider DTOs; this boundary exposes only
// source-independent values plus the original response bytes.
type NumericProvider interface {
	FetchNumeric(ctx context.Context, point Point) (NumericForecast, error)
}

// SolarProvider fetches and normalizes one point's solar information for an
// inclusive civil-date range. The provider adapter owns HTTP and provider
// DTOs; this boundary exposes only source-independent days/absences.
type SolarProvider interface {
	FetchSolar(ctx context.Context, point Point, startDate, endDate CivilDate) ([]SolarDay, []SolarAbsence, error)
}

// Clock supplies the retrieval time used for diagnostic raw-response
// metadata. Production callers may use time.Now; tests inject a fixed value.
type Clock func() time.Time

// IngestTargetResult reports the stable output counts for one target
// execution. Counts describe the execution, not database rows affected.
type IngestTargetResult struct {
	TargetRevision TargetRevisionID
	// Model, Grid and ModelRun are the run identity this execution's
	// response confirmed (FC-19's coordinator uses them to open a sync
	// pass). ModelRun is the zero time.Time under the same condition
	// NumericForecast.ModelRun already documents: no value or sky
	// condition confirmed one (e.g. a whole-point target_error). Model and
	// Grid are never blank even then, since the request itself always
	// selects a fixed model/grid pair regardless of what the response
	// confirmed.
	Model          string
	Grid           string
	ModelRun       time.Time
	BatchesFetched int
	RawArtifacts   int
	NumericValues  int
	SkyConditions  int
	// Corrections counts NumericValue/SkyCondition stores that replaced a
	// differing already-archived value at the same series identity
	// (ADR 0036). It excludes first-time inserts and no-op identical
	// replays.
	Corrections int
	// Absences counts explicit, known-cause gaps stored for this execution.
	Absences int
	// Rejected counts the subset of Absences caused by CauseNormalizationRejected.
	Rejected int
	// Solar reports what happened when solar reconciliation was attempted
	// after this (already-successful) atmospheric pass.
	Solar SolarIngestOutcome
}

// SolarIngestOutcome reports what happened when IngestTarget attempted solar
// reconciliation after a successful atmospheric response. A non-nil Err
// never erases or invalidates the atmospheric IngestTargetResult it is
// nested in (ADR 0033; SPEC.md "Solar information") — the caller decides
// what to do with a partial pass.
type SolarIngestOutcome struct {
	Days     int
	Absences int
	// Err is nil only when every requested civil date's solar retrieval and
	// storage succeeded. It is also nil, with Days == Absences == 0, when
	// the atmospheric response confirmed no civil date to request.
	Err error
}
