package prune

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	cutoff       time.Time
	raw          int64
	point        int64
	startErr     error
	err          error
	finishErr    error
	afterDelete  func()
	deleted      bool
	finished     bool
	finishCtxErr error
	job          Summary
}

func (s *fakeStore) Start(context.Context, time.Time) (JobID, error) { return 1, s.startErr }
func (s *fakeStore) DeleteExpired(_ context.Context, cutoff time.Time) (int64, int64, error) {
	s.cutoff = cutoff
	s.deleted = true
	if s.afterDelete != nil {
		s.afterDelete()
	}
	return s.raw, s.point, s.err
}
func (s *fakeStore) Finish(ctx context.Context, _ JobID, summary Summary) error {
	s.finished = true
	s.finishCtxErr = ctx.Err()
	s.job = summary
	return s.finishErr
}

func TestPruneUsesStrictNinetyDayCutoffAndRecordsCounts(t *testing.T) {
	now := time.Date(2026, 9, 23, 12, 30, 0, 123456789, time.FixedZone("CEST", 2*60*60))
	store := &fakeStore{raw: 3, point: 2}
	result, err := (&Pruner{Store: store, Clock: func() time.Time { return now }}).Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantCutoff := now.UTC().Truncate(time.Microsecond).Add(-retention)
	if !store.cutoff.Equal(wantCutoff) {
		t.Fatalf("cutoff = %s, want %s", store.cutoff, wantCutoff)
	}
	if result.RawResponses != 3 || result.PointGenerations != 2 || result.Outcome != OutcomeComplete || result.FailureCategory != "" || store.job.Outcome != OutcomeComplete {
		t.Fatalf("unexpected result/job: result=%+v job=%+v", result, store.job)
	}
}

func TestPruneRecordsFailureWithoutCounts(t *testing.T) {
	store := &fakeStore{raw: 3, point: 2, err: errors.New("database detail")}
	got, err := (&Pruner{Store: store, Clock: func() time.Time { return time.Now() }}).Run(context.Background())
	if err == nil || got.Outcome != OutcomeFailed || got.FailureCategory != FailurePersistence || got.RawResponses != 0 || got.PointGenerations != 0 || store.job != got {
		t.Fatalf("unexpected failure summary: err=%v returned=%+v persisted=%+v", err, got, store.job)
	}
}

func TestPruneRecordsCancellationWithoutCounts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := &fakeStore{err: context.Canceled}
	got, err := (&Pruner{Store: store, Clock: func() time.Time { return time.Now() }}).Run(ctx)
	if !errors.Is(err, context.Canceled) || got.Outcome != OutcomeCanceled || got.FailureCategory != FailureCanceled || store.job != got {
		t.Fatalf("unexpected cancellation summary: err=%v returned=%+v persisted=%+v", err, got, store.job)
	}
}

func TestPruneSummaryValidationRejectsUnsafeTerminalStates(t *testing.T) {
	started := time.Date(2026, 9, 23, 0, 0, 0, 0, time.UTC)
	for name, summary := range map[string]Summary{
		"failure counts":    {StartedAt: started, FinishedAt: started.Add(time.Second), Outcome: OutcomeFailed, FailureCategory: FailurePersistence, RawResponses: 1},
		"canceled category": {StartedAt: started, FinishedAt: started.Add(time.Second), Outcome: OutcomeCanceled, FailureCategory: FailureUnknown},
		"negative count":    {StartedAt: started, FinishedAt: started.Add(time.Second), Outcome: OutcomeComplete, PointGenerations: -1},
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateSummary(summary); err == nil {
				t.Fatal("expected invalid summary to be rejected")
			}
		})
	}
}

// TestPruneSummaryValidationChecksEveryField rejects each unsafe field with
// its own reason and accepts every safe terminal state.
func TestPruneSummaryValidationChecksEveryField(t *testing.T) {
	started := time.Date(2026, 9, 23, 0, 0, 0, 0, time.UTC)
	finished := started.Add(time.Second)
	cases := []struct {
		name    string
		summary Summary
		want    string
	}{
		{"zero start", Summary{FinishedAt: finished, Outcome: OutcomeComplete}, "finish must not precede start"},
		{"zero finish", Summary{StartedAt: started, Outcome: OutcomeComplete}, "finish must not precede start"},
		{"finish before start", Summary{StartedAt: finished, FinishedAt: started, Outcome: OutcomeComplete}, "finish must not precede start"},
		{"negative raw responses", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeComplete, RawResponses: -1}, "counts must not be negative"},
		{"negative point generations", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeComplete, PointGenerations: -1}, "counts must not be negative"},
		{"complete with category", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeComplete, FailureCategory: FailureUnknown}, "complete outcome must not have a failure category"},
		{"failed without category", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeFailed}, "failed outcome requires a safe failure category"},
		{"failed as canceled", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeFailed, FailureCategory: FailureCanceled}, "failed outcome requires a safe failure category"},
		{"canceled without category", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeCanceled}, "canceled outcome requires canceled category"},
		{"unknown outcome", Summary{StartedAt: started, FinishedAt: finished, Outcome: "secret"}, "unknown outcome"},
		{"failed with raw responses", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeFailed, FailureCategory: FailureUnknown, RawResponses: 1}, "unsuccessful outcome must have zero counts"},
		{"canceled with point generations", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeCanceled, FailureCategory: FailureCanceled, PointGenerations: 1}, "unsuccessful outcome must have zero counts"},
		{"complete", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeComplete, RawResponses: 3, PointGenerations: 2}, ""},
		{"failed persistence", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeFailed, FailureCategory: FailurePersistence}, ""},
		{"failed unknown", Summary{StartedAt: started, FinishedAt: finished, Outcome: OutcomeFailed, FailureCategory: FailureUnknown}, ""},
		{"canceled", Summary{StartedAt: started, FinishedAt: started, Outcome: OutcomeCanceled, FailureCategory: FailureCanceled}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSummary(tc.summary)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("expected a safe summary, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestPruneRecordsCompleteJobWhenCanceledAfterCommit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &fakeStore{raw: 3, point: 2, afterDelete: cancel}
	result, err := (&Pruner{Store: store, Clock: func() time.Time { return time.Now() }}).Run(ctx)
	if err != nil {
		t.Fatalf("committed prune reported an error: %v", err)
	}
	if store.finishCtxErr != nil {
		t.Fatalf("finish received a canceled context: %v", store.finishCtxErr)
	}
	if store.job.Outcome != OutcomeComplete || store.job.RawResponses != 3 || store.job.PointGenerations != 2 || result.RawResponses != 3 {
		t.Fatalf("unexpected committed summary: result=%+v job=%+v", result, store.job)
	}
}

func TestPruneReportsFinishFailureSeparatelyFromDelete(t *testing.T) {
	store := &fakeStore{raw: 1, finishErr: errors.New("finish detail")}
	got, err := (&Pruner{Store: store, Clock: func() time.Time { return time.Now() }}).Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "finish job") || strings.Contains(err.Error(), "delete expired data") ||
		got.Outcome != OutcomeFailed || got.FailureCategory != FailurePersistence || got.RawResponses != 0 || got.PointGenerations != 0 {
		t.Fatalf("finish failure summary=%+v error=%v; want failed persistence summary without a delete error", got, err)
	}
}

func TestPruneDoesNotDeleteWhenStartFails(t *testing.T) {
	store := &fakeStore{startErr: errors.New("start detail")}
	started := time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC)
	finished := started.Add(20 * time.Millisecond)
	times := []time.Time{started, finished}
	index := 0
	got, err := (&Pruner{Store: store, Clock: func() time.Time { value := times[index]; index++; return value }}).Run(context.Background())
	if err == nil || store.deleted || store.finished {
		t.Fatalf("start failure: err=%v deleted=%v finished=%v; want error before any delete", err, store.deleted, store.finished)
	}
	if got.Outcome != OutcomeFailed || got.FailureCategory != FailurePersistence || !got.StartedAt.Equal(started) || !got.FinishedAt.Equal(finished) || got.RawResponses != 0 || got.PointGenerations != 0 {
		t.Fatalf("start failure summary = %+v; want safe failed summary", got)
	}
}
