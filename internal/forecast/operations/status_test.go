package operations

import (
	"fmt"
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
		{
			name:    "zero started at",
			summary: SyncJobSummary{FinishedAt: started, Outcome: SyncOutcomeNoTargets},
			want:    "started at must not be zero",
		},
		{
			name:    "zero finished at",
			summary: SyncJobSummary{StartedAt: started, Outcome: SyncOutcomeNoTargets},
			want:    "finished at must not be zero",
		},
		{
			name:    "unrecognized failure category",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeFailed, FailureCategory: failureCategory("secret")},
			want:    "failure category is not recognized",
		},
		{
			name:    "complete lacks run",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeComplete},
			want:    "complete outcome requires a run",
		},
		{
			name:    "complete has failed targets",
			summary: SyncJobSummary{RunID: &runID, StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeComplete, Targets: 1, Failed: 1},
			want:    "complete outcome must not have failed targets",
		},
		{
			name:    "partial lacks run",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomePartial},
			want:    "partial outcome requires a run",
		},
		{
			name:    "partial has failure",
			summary: SyncJobSummary{RunID: &runID, StartedAt: started, FinishedAt: started, Outcome: SyncOutcomePartial, FailureCategory: failureCategory(FailureProvider)},
			want:    "partial outcome must not have a failure category",
		},
		{
			name:    "canceled lacks category",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeCanceled},
			want:    "requires canceled failure category",
		},
		{
			name:    "no targets has failure",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeNoTargets, FailureCategory: failureCategory(FailureProvider)},
			want:    "no targets outcome must not have a failure category",
		},
		{
			name:    "unrecognized outcome",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: "secret"},
			want:    "outcome is not recognized",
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

// TestValidateSyncJobSummaryChecksEveryCount rejects each count on its own:
// negative for any outcome, and non-zero for a no-targets outcome.
func TestValidateSyncJobSummaryChecksEveryCount(t *testing.T) {
	started := time.Date(2026, 9, 22, 7, 30, 0, 0, time.UTC)
	counts := map[string]func(*SyncJobSummary) *int{
		"targets":     func(s *SyncJobSummary) *int { return &s.Targets },
		"succeeded":   func(s *SyncJobSummary) *int { return &s.Succeeded },
		"failed":      func(s *SyncJobSummary) *int { return &s.Failed },
		"values":      func(s *SyncJobSummary) *int { return &s.Values },
		"absences":    func(s *SyncJobSummary) *int { return &s.Absences },
		"rejected":    func(s *SyncJobSummary) *int { return &s.Rejected },
		"corrections": func(s *SyncJobSummary) *int { return &s.Corrections },
		"gaps":        func(s *SyncJobSummary) *int { return &s.Gaps },
		"retries":     func(s *SyncJobSummary) *int { return &s.Retries },
	}
	cases := []struct {
		value int
		want  string
	}{
		{-1, "counts must not be negative"},
		{1, "no targets outcome must have zero counts"},
	}
	for name, field := range counts {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s=%d", name, tc.value), func(t *testing.T) {
				summary := SyncJobSummary{StartedAt: started, FinishedAt: started, Outcome: SyncOutcomeNoTargets}
				if tc.value > 0 {
					// Keeps a non-zero succeeded or failed count within targets.
					summary.Targets = tc.value
				}
				*field(&summary) = tc.value
				err := ValidateSyncJobSummary(summary)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected error containing %q, got %v", tc.want, err)
				}
			})
		}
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
