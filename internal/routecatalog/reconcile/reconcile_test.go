package reconcile_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/reconcile"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/google/uuid"
)

var errInjected = errors.New("private evidence at 42.880,-8.545")
var initial = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

// fakeQueue exposes candidate selection and durable attempt recording failures.
type fakeQueue struct {
	candidates         []reconcile.Candidate
	scanErr, recordErr error
	failRecordID       int64
	recorded           []int64
	at                 time.Time
	limit              int
}

func (q *fakeQueue) ListReconciliationCandidates(_ context.Context, at time.Time, limit int) ([]reconcile.Candidate, error) {
	q.at, q.limit = at, limit
	return q.candidates, q.scanErr
}
func (q *fakeQueue) RecordReconciliationAttempt(_ context.Context, id int64, _ time.Time) error {
	if q.recordErr != nil && (q.failRecordID == 0 || q.failRecordID == id) {
		return q.recordErr
	}
	q.recorded = append(q.recorded, id)
	return nil
}

// fakeOperations models independently failing revision business operations.
type fakeOperations struct {
	queue   *fakeQueue
	problem error
	at      []time.Time
	cancel  context.CancelFunc
	staged  *staging.ReconcileOutcome
}

func (f *fakeOperations) ExpireOneAt(_ context.Context, key staging.RevisionKey, at time.Time) (publication.ExpiryOutcome, bool) {
	f.at = append(f.at, at)
	if len(f.queue.recorded) == 0 {
		panic("business operation before durable selection")
	}
	if f.cancel != nil {
		f.cancel()
	}
	return publication.ExpiryOutcome{RouteID: key.RouteID, RevisionNumber: key.RevisionNumber, RecordedNow: f.problem == nil, Retired: f.problem == nil, Err: f.problem}, true
}
func (f *fakeOperations) ReconcileOneAt(_ context.Context, key staging.RevisionKey, at time.Time) staging.ReconcileOutcome {
	f.at = append(f.at, at)
	if len(f.queue.recorded) == 0 {
		panic("business operation before durable selection")
	}
	if f.staged != nil {
		out := *f.staged
		out.RouteID = key.RouteID
		out.RevisionNumber = key.RevisionNumber
		return out
	}
	return staging.ReconcileOutcome{RouteID: key.RouteID, RevisionNumber: key.RevisionNumber, Released: true, Retired: true}
}
func candidate(id int64, category reconcile.Category) reconcile.Candidate {
	return reconcile.Candidate{RevisionID: id, Key: staging.RevisionKey{RouteID: uuid.MustParse("11111111-1111-4111-8111-111111111111"), RevisionNumber: int(id)}, Category: category}
}
func runQueue(ctx context.Context, q *fakeQueue, ops *fakeOperations, limit int) (reconcile.Report, error) {
	return reconcile.NewUseCase(q, ops, ops, func() time.Time { return initial }).Run(ctx, limit)
}

func TestRunIsolatesBusinessFailureWithinOneMixedBoundedPass(t *testing.T) {
	q := &fakeQueue{candidates: []reconcile.Candidate{candidate(1, reconcile.PublicExpiry), candidate(2, reconcile.Released)}}
	ops := &fakeOperations{queue: q, problem: publication.Failure(publication.ErrStorageFailure, errInjected)}
	report, err := runQueue(context.Background(), q, ops, 2)
	want := reconcile.Counts{Processed: 2, Retired: 1, Failed: 1}
	if err != nil || report.Counts() != want || !report.Unresolved() || report.Outcomes[0].Problem != reconcile.StorageFailure || report.Outcomes[1].Category != reconcile.Released {
		t.Fatalf("report=%+v counts=%+v error=%v; want isolated failure and healthy retirement", report, report.Counts(), err)
	}
	if strings.Contains(report.Outcomes[0].Err.Error(), "42.880") {
		t.Fatal("private failure leaked")
	}
}

func TestRunUsesOneEvaluationInstantAcrossBothCategories(t *testing.T) {
	q := &fakeQueue{candidates: []reconcile.Candidate{candidate(1, reconcile.PublicExpiry), candidate(2, reconcile.Released)}}
	ops := &fakeOperations{queue: q}
	ticks := 0
	clock := func() time.Time { ticks++; return initial.Add(time.Duration(ticks-1) * time.Hour) }
	report, err := reconcile.NewUseCase(q, ops, ops, clock).Run(context.Background(), 2)
	if err != nil || ticks != 1 || !q.at.Equal(initial) || len(report.Outcomes) != 2 {
		t.Fatalf("report=%+v ticks=%d error=%v", report, ticks, err)
	}
	for _, at := range ops.at {
		if !at.Equal(initial) {
			t.Fatalf("evaluation=%v; want initial", at)
		}
	}
}

func TestRunDeduplicatesAndBoundsCandidates(t *testing.T) {
	for _, limit := range []int{1, 100} {
		q := &fakeQueue{}
		for id := 1; id <= 101; id++ {
			q.candidates = append(q.candidates, candidate(int64(id), reconcile.PublicExpiry))
		}
		q.candidates = append(q.candidates[:1], q.candidates...)
		report, err := runQueue(context.Background(), q, &fakeOperations{queue: q}, limit)
		if err != nil || len(report.Outcomes) != limit || len(q.recorded) != limit || q.limit != limit {
			t.Fatalf("limit=%d report=%+v error=%v", limit, report, err)
		}
	}
}

func TestRunStopsOnSelectionStorageFailureWithoutDependentEffects(t *testing.T) {
	for _, mode := range []string{"scan", "record"} {
		q := &fakeQueue{candidates: []reconcile.Candidate{candidate(1, reconcile.PublicExpiry)}}
		if mode == "scan" {
			q.scanErr = errInjected
		} else {
			q.recordErr = errInjected
		}
		ops := &fakeOperations{queue: q}
		report, err := runQueue(context.Background(), q, ops, 1)
		if !errors.Is(err, reconcile.ErrStorageFailure) || !errors.Is(err, errInjected) || len(report.Outcomes) != 0 || len(ops.at) != 0 || strings.Contains(err.Error(), "42.880") {
			t.Fatalf("%s: report=%+v error=%v effects=%v", mode, report, err, ops.at)
		}
	}
}

func TestRunCancellationKeepsCompletedWorkAndStopsBeforeNextRevision(t *testing.T) {
	q := &fakeQueue{candidates: []reconcile.Candidate{candidate(1, reconcile.PublicExpiry), candidate(2, reconcile.Released)}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	report, err := runQueue(ctx, q, &fakeOperations{queue: q, cancel: cancel}, 2)
	if !errors.Is(err, context.Canceled) || len(report.Outcomes) != 1 || !report.Outcomes[0].Retired || len(q.recorded) != 1 {
		t.Fatalf("report=%+v error=%v attempts=%v", report, err, q.recorded)
	}
}

func TestRunEmptyAndInvalidLimit(t *testing.T) {
	q := &fakeQueue{}
	report, err := runQueue(context.Background(), q, &fakeOperations{queue: q}, 1)
	if err != nil || report.Unresolved() || len(report.Outcomes) != 0 {
		t.Fatalf("empty: %+v %v", report, err)
	}
	for _, limit := range []int{-1, 0, 101} {
		q := &fakeQueue{}
		if _, err := runQueue(context.Background(), q, &fakeOperations{queue: q}, limit); !errors.Is(err, reconcile.ErrInvalidInput) || q.limit != 0 {
			t.Fatalf("limit=%d error=%v", limit, err)
		}
	}
}

func TestRunKeepsCompletedOutcomesWhenALaterAttemptWriteFails(t *testing.T) {
	q := &fakeQueue{candidates: []reconcile.Candidate{candidate(1, reconcile.PublicExpiry), candidate(2, reconcile.Released)}, recordErr: errInjected, failRecordID: 2}
	ops := &fakeOperations{queue: q}
	report, err := runQueue(context.Background(), q, ops, 2)
	if !errors.Is(err, reconcile.ErrStorageFailure) || len(report.Outcomes) != 1 || !report.Outcomes[0].Retired || len(ops.at) != 1 {
		t.Fatalf("report=%+v error=%v effects=%v", report, err, ops.at)
	}
}

func TestReportCountsOverlappingExpiryAndPendingOutcomes(t *testing.T) {
	report := reconcile.Report{Outcomes: []reconcile.Outcome{
		{Category: reconcile.PublicExpiry, ExpiryRecorded: true, Retired: true},
		{Category: reconcile.PublicExpiry, ExpiryRecorded: true, Problem: reconcile.RetirementPending},
		{Category: reconcile.PrivateExpiry, ExpiryRecorded: true, Retired: true},
		{Category: reconcile.Cancelled, Retired: true},
		{Category: reconcile.Released, Problem: reconcile.StorageFailure},
	}}
	want := reconcile.Counts{Processed: 5, ExpiriesRecorded: 3, Retired: 3, Pending: 1, Failed: 1}
	if report.Counts() != want || !report.Unresolved() {
		t.Fatalf("counts=%+v want=%+v", report.Counts(), want)
	}
}

func TestRunClassifiesPrivateClosureAndRetirementFailures(t *testing.T) {
	for _, tc := range []struct {
		name     string
		category reconcile.Category
		staged   staging.ReconcileOutcome
		problem  reconcile.Problem
	}{
		{"cancelled", reconcile.Cancelled, staging.ReconcileOutcome{Closure: staging.ClosureCancelled, Retired: true}, reconcile.NoProblem},
		{"private expiry", reconcile.PrivateExpiry, staging.ReconcileOutcome{Closure: staging.ClosurePermissionExpired, ClosedNow: true, Retired: true}, reconcile.NoProblem},
		{"private load failure", reconcile.PrivateExpiry, staging.ReconcileOutcome{Err: staging.Failure(staging.ErrStorageFailure, errInjected)}, reconcile.StorageFailure},
		{"released pending", reconcile.Released, staging.ReconcileOutcome{Released: true, Err: staging.Failure(staging.ErrRetirementPending, errInjected)}, reconcile.RetirementPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := &fakeQueue{candidates: []reconcile.Candidate{candidate(1, tc.category)}}
			report, err := runQueue(context.Background(), q, &fakeOperations{queue: q, staged: &tc.staged}, 1)
			if err != nil || len(report.Outcomes) != 1 {
				t.Fatalf("report=%+v error=%v", report, err)
			}
			out := report.Outcomes[0]
			if out.Category != tc.category || out.Problem != tc.problem || out.ExpiryRecorded != tc.staged.ClosedNow || out.Retired != tc.staged.Retired {
				t.Fatalf("outcome=%+v", out)
			}
		})
	}
}
