package prune

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	cutoff time.Time
	raw    int64
	point  int64
	err    error
	job    Summary
}

func (s *fakeStore) Start(context.Context, time.Time) (JobID, error) { return 1, nil }
func (s *fakeStore) DeleteExpired(_ context.Context, cutoff time.Time) (int64, int64, error) {
	s.cutoff = cutoff
	return s.raw, s.point, s.err
}
func (s *fakeStore) Finish(_ context.Context, _ JobID, summary Summary) error {
	s.job = summary
	return nil
}

func TestRunUsesStrictNinetyDayCutoffAndRecordsCounts(t *testing.T) {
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
	if result.RawResponses != 3 || result.PointGenerations != 2 || store.job.Outcome != OutcomeComplete {
		t.Fatalf("unexpected result/job: result=%+v job=%+v", result, store.job)
	}
}

func TestRunRecordsFailureWithoutCounts(t *testing.T) {
	store := &fakeStore{raw: 3, point: 2, err: errors.New("database detail")}
	_, err := (&Pruner{Store: store, Clock: func() time.Time { return time.Now() }}).Run(context.Background())
	if err == nil || store.job.Outcome != OutcomeFailed || store.job.FailureCategory != FailurePersistence || store.job.RawResponses != 0 || store.job.PointGenerations != 0 {
		t.Fatalf("unexpected failure summary: err=%v job=%+v", err, store.job)
	}
}

func TestRunRecordsCancellationWithoutCounts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := &fakeStore{err: context.Canceled}
	_, err := (&Pruner{Store: store, Clock: func() time.Time { return time.Now() }}).Run(ctx)
	if !errors.Is(err, context.Canceled) || store.job.Outcome != OutcomeCanceled || store.job.FailureCategory != FailureCanceled {
		t.Fatalf("unexpected cancellation summary: err=%v job=%+v", err, store.job)
	}
}

func TestValidateSummaryRejectsUnsafeTerminalStates(t *testing.T) {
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
