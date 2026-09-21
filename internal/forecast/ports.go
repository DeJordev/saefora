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

// Clock supplies the retrieval time used for diagnostic raw-response
// metadata. Production callers may use time.Now; tests inject a fixed value.
type Clock func() time.Time

// IngestTargetResult reports the stable output counts for one target
// execution. Counts describe the execution, not database rows affected.
type IngestTargetResult struct {
	TargetRevision TargetRevisionID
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
}
