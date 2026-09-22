package forecast

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"
)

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
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started.Add(time.Minute), Outcome: SyncOutcomeFailed, FailureCategory: failureCategory(FailureProvider)},
		},
		{
			name:    "canceled",
			summary: SyncJobSummary{StartedAt: started, FinishedAt: started.Add(time.Minute), Outcome: SyncOutcomeCanceled, FailureCategory: failureCategory(FailureCanceled)},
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

func TestSyncCoordinatorFinishJobAggregatesCorrections(t *testing.T) {
	clock := time.Date(2026, 9, 22, 7, 30, 0, 0, time.UTC)
	runID := RunID(7)
	store := &capturingOperationalStore{}
	coordinator := &SyncCoordinator{Operations: store, Clock: func() time.Time { return clock }}

	coordinator.finishJob(context.Background(), 1, clock, SyncPassResult{
		RunID: runID,
		Attempts: []SyncTargetAttempt{
			{Result: IngestTargetResult{NumericValues: 2, Corrections: 1, Rejected: 1}},
			{Result: IngestTargetResult{SkyConditions: 1, Corrections: 2}},
		},
	}, nil)

	if store.summary.Corrections != 3 || store.summary.Values != 3 || store.summary.Rejected != 1 || store.summary.Outcome != SyncOutcomeComplete {
		t.Fatalf("unexpected aggregated summary: %+v", store.summary)
	}
}

type capturingOperationalStore struct{ summary SyncJobSummary }

func (s *capturingOperationalStore) StartJob(context.Context, time.Time) (SyncJobID, error) {
	return 1, nil
}
func (s *capturingOperationalStore) AttachJobRun(context.Context, SyncJobID, RunID) error { return nil }
func (s *capturingOperationalStore) FinishJob(_ context.Context, _ SyncJobID, summary SyncJobSummary) error {
	s.summary = summary
	return nil
}
func (s *capturingOperationalStore) ObserveRunAndRecordGap(context.Context, string, string, time.Time) (RunID, bool, error) {
	return 1, false, nil
}
func (s *capturingOperationalStore) RecordAttemptFailure(context.Context, PassID, TargetRevisionID, FailureCategory) error {
	return nil
}

func failureCategory(category FailureCategory) *FailureCategory {
	return &category
}
