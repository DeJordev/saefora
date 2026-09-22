package operations

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

type RunID = forecast.RunID

func TestValidateSyncJobSummaryAcceptsTerminalOutcomes(t *testing.T) {
	started := time.Date(2026, 9, 22, 7, 30, 0, 0, time.UTC)
	runID := RunID(42)

	tests := []struct {
		name    string
		summary SyncJobSummary
	}{
		{
			name:    "complete",
			summary: SyncJobSummary{RunID: &runID, StartedAt: started, FinishedAt: started.Add(time.Minute), Outcome: SyncOutcomeComplete, Targets: 2, Succeeded: 2},
		},
		{
			name:    "partial",
			summary: SyncJobSummary{RunID: &runID, StartedAt: started, FinishedAt: started.Add(time.Minute), Outcome: SyncOutcomePartial, Targets: 2, Succeeded: 1, Failed: 1, Absences: 3, Corrections: 1},
		},
		{
			name:    "failed",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started.Add(time.Minute), Outcome: SyncOutcomeFailed, FailureCategory: failureCategory(FailureProvider), Retries: 6},
		},
		{
			name:    "canceled",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started.Add(time.Minute), Outcome: SyncOutcomeCanceled, FailureCategory: failureCategory(FailureCanceled), Retries: 1},
		},
		{
			name:    "no targets",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started.Add(time.Minute), Outcome: SyncOutcomeNoTargets},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateSyncJobSummary(test.summary); err != nil {
				t.Fatalf("validate summary: %v", err)
			}
		})
	}
}

func TestValidateSyncJobSummaryRejectsInvalidTerminalState(t *testing.T) {
	started := time.Date(2026, 9, 22, 7, 30, 0, 0, time.UTC)
	runID := RunID(42)

	tests := []struct {
		name    string
		summary SyncJobSummary
		want    string
	}{
		{
			name:    "negative count",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeNoTargets, Values: -1},
			want:    "must not be negative",
		},
		{
			name:    "negative retries",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeFailed, FailureCategory: failureCategory(FailureProvider), Retries: -1},
			want:    "must not be negative",
		},
		{
			name:    "no targets has retries",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeNoTargets, Retries: 1},
			want:    "must have zero counts",
		},
		{
			name:    "finished before started",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started.Add(-time.Second), Outcome: SyncOutcomeNoTargets},
			want:    "must not precede",
		},
		{
			name:    "complete has failure",
			summary: SyncJobSummary{RunID: &runID, StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeComplete, FailureCategory: failureCategory(FailureProvider)},
			want:    "must not have a failure category",
		},
		{
			name:    "failed lacks category",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeFailed},
			want:    "requires a failure category",
		},
		{
			name:    "canceled wrong category",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeCanceled, FailureCategory: failureCategory(FailureProvider)},
			want:    "requires canceled failure category",
		},
		{
			name:    "no targets has run",
			summary: SyncJobSummary{RunID: &runID, StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeNoTargets},
			want:    "must not have a run",
		},
		{
			name:    "attempts exceed targets",
			summary: SyncJobSummary{RunID: &runID, StartedAt: started, FinishedAt: started, Outcome: SyncOutcomePartial, Targets: 1, Succeeded: 1, Failed: 1},
			want:    "must not exceed targets",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateSyncJobSummary(test.summary)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected error containing %q, got %v", test.want, err)
			}
		})
	}
}

func TestSyncJobSummaryHasOnlySafeFields(t *testing.T) {
	for _, field := range reflect.VisibleFields(reflect.TypeFor[SyncJobSummary]()) {
		lower := strings.ToLower(field.Name)
		for _, forbidden := range []string{"coordinate", "point", "cache", "url", "header", "key", "secret", "error", "detail", "metadata", "raw", "reference"} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("summary must not persist unsafe field %q", field.Name)
			}
		}
	}
}

func failureCategory(category FailureCategory) *FailureCategory {
	return &category
}
