package ingestion_test

import (
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/ingestion"
)

func validRawResponseArtifact() ingestion.RawResponseArtifact {
	return ingestion.RawResponseArtifact{
		Model:       "WRF",
		Grid:        "1km",
		ModelRun:    time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC),
		RetrievedAt: time.Date(2026, 9, 21, 7, 30, 0, 0, time.UTC),
		Response:    []byte(`{"type":"FeatureCollection"}`),
	}
}

func TestValidateRawResponseArtifactAcceptsValidInput(t *testing.T) {
	if err := ingestion.ValidateRawResponseArtifact(validRawResponseArtifact()); err != nil {
		t.Fatalf("expected valid artifact to be accepted, got %v", err)
	}
}

// TestValidateRawResponseArtifactAcceptsZeroModelRun proves the FC-16
// relaxation: a whole-point target_error response, which never confirms a
// run instant, may still be archived diagnostically.
func TestValidateRawResponseArtifactAcceptsZeroModelRun(t *testing.T) {
	artifact := validRawResponseArtifact()
	artifact.ModelRun = time.Time{}
	if err := ingestion.ValidateRawResponseArtifact(artifact); err != nil {
		t.Fatalf("expected a zero model run to be accepted, got %v", err)
	}
}

func TestValidateRawResponseArtifactRejectsInvalidInput(t *testing.T) {
	tests := map[string]func(*ingestion.RawResponseArtifact){
		"blank model":          func(a *ingestion.RawResponseArtifact) { a.Model = "" },
		"blank grid":           func(a *ingestion.RawResponseArtifact) { a.Grid = "" },
		"zero retrieved at":    func(a *ingestion.RawResponseArtifact) { a.RetrievedAt = time.Time{} },
		"nil response":         func(a *ingestion.RawResponseArtifact) { a.Response = nil },
		"zero-length response": func(a *ingestion.RawResponseArtifact) { a.Response = []byte{} },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			artifact := validRawResponseArtifact()
			mutate(&artifact)

			err := ingestion.ValidateRawResponseArtifact(artifact)
			if err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
			var validationErr ingestion.RawResponseValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected a RawResponseValidationError, got %T: %v", err, err)
			}
		})
	}
}
