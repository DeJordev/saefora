package ingestion

import (
	"context"
	"time"
)

// RawResponseArtifact is one original MeteoSIX numeric response, retained as
// diagnostic-only evidence (SPEC.md "Original provider responses"). It
// carries no target revision, URL, header or key: a real request can cover
// several targets at once, and this type has no field capable of holding
// authentication material. Response is the exact, uncompressed response
// body; RawResponseStore implementations decide how to compress it at rest.
type RawResponseArtifact struct {
	Model       string
	Grid        string
	ModelRun    time.Time
	RetrievedAt time.Time
	Response    []byte
}

// RawResponseID identifies one stored RawResponseArtifact.
type RawResponseID int64

// RawResponseValidationError reports artifact input rejected before any
// database I/O.
type RawResponseValidationError struct{ Reason string }

// Error implements error.
func (e RawResponseValidationError) Error() string {
	return "invalid forecast raw response: " + e.Reason
}

// RawResponseStore persists original MeteoSIX numeric responses as
// diagnostic-only evidence. No retained response is ever read back by
// normalization: it exists to investigate a recent job, not to serve reads.
type RawResponseStore interface {
	// Store validates artifact, persists it and returns its assigned id.
	Store(ctx context.Context, artifact RawResponseArtifact) (RawResponseID, error)
	// Get returns the exact artifact stored at id.
	Get(ctx context.Context, id RawResponseID) (RawResponseArtifact, error)
	// DeleteOlderThan removes every artifact with RetrievedAt strictly before
	// cutoff and returns the number removed. The 90-day retention duration
	// itself is the caller's decision (FC-30's injected-time retention use
	// case); DeleteOlderThan only enforces an exact cutoff comparison.
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
}

// ValidateRawResponseArtifact rejects blank Model/Grid, a zero RetrievedAt,
// and an empty Response before any query. ModelRun may be the zero
// time.Time: a whole-point target_error (FC-16) leaves no value or sky
// condition to confirm a run instant from, mirroring the same "zero means
// not attributable" convention forecast.NumericAbsence already documents
// for its own ValidInstant. The raw exception body is still worth archiving
// diagnostically even when no run was ever confirmed for it.
func ValidateRawResponseArtifact(artifact RawResponseArtifact) error {
	if artifact.Model == "" {
		return RawResponseValidationError{Reason: "model must not be blank"}
	}
	if artifact.Grid == "" {
		return RawResponseValidationError{Reason: "grid must not be blank"}
	}
	if artifact.RetrievedAt.IsZero() {
		return RawResponseValidationError{Reason: "retrieved at must not be zero"}
	}
	if len(artifact.Response) == 0 {
		return RawResponseValidationError{Reason: "response must not be empty"}
	}
	return nil
}
