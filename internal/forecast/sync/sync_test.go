package sync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/operations"
)

type fakeSolarProvider struct{}

func (*fakeSolarProvider) FetchSolar(context.Context, Point, forecast.CivilDate, forecast.CivilDate) ([]forecast.SolarDay, []forecast.SolarAbsence, error) {
	return nil, nil, nil
}

type fakeRawResponseStore struct{}

func (*fakeRawResponseStore) Store(context.Context, ingestion.RawResponseArtifact) (ingestion.RawResponseID, error) {
	return 1, nil
}

func (*fakeRawResponseStore) Get(context.Context, ingestion.RawResponseID) (ingestion.RawResponseArtifact, error) {
	return ingestion.RawResponseArtifact{}, nil
}

func (*fakeRawResponseStore) DeleteOlderThan(context.Context, time.Time) (int64, error) {
	return 0, nil
}

type fakeValueStore struct{}

func (*fakeValueStore) StoreValue(context.Context, TargetRevisionID, NumericValue) (bool, error) {
	return false, nil
}
func (*fakeValueStore) StoreSkyCondition(context.Context, TargetRevisionID, forecast.SkyCondition) (bool, error) {
	return false, nil
}
func (*fakeValueStore) StoreAbsence(context.Context, TargetRevisionID, string, string, time.Time, NumericAbsence) error {
	return nil
}
func (*fakeValueStore) StoreSolarDay(context.Context, TargetRevisionID, forecast.SolarDay) error {
	return nil
}
func (*fakeValueStore) StoreSolarAbsence(context.Context, TargetRevisionID, forecast.SolarAbsence) error {
	return nil
}

func fixedClock() forecast.Clock {
	return func() time.Time { return time.Date(2026, 9, 21, 7, 30, 0, 0, time.UTC) }
}

// sequencedNumericProvider returns a distinct response or error per call, in
// call order, so a test can make different active targets confirm different
// outcomes (unlike fakeNumericProvider, which is fixed for its lifetime).
type sequencedNumericProvider struct {
	responses []NumericForecast
	errs      map[int]error
	points    []Point
	calls     int
	afterCall func(callIndex int)
}

func (p *sequencedNumericProvider) FetchNumeric(_ context.Context, point Point) (NumericForecast, error) {
	i := p.calls
	p.calls++
	p.points = append(p.points, point)
	if p.afterCall != nil {
		p.afterCall(i)
	}
	if err, ok := p.errs[i]; ok {
		return NumericForecast{}, err
	}
	if i >= len(p.responses) {
		return NumericForecast{}, errors.New("sequencedNumericProvider: no response configured")
	}
	return p.responses[i], nil
}

type fakeTargetRegistry struct {
	active []TargetReference
	err    error
}

func (r *fakeTargetRegistry) Register(context.Context, string, string, Point) (TargetReference, error) {
	panic("not used by SyncCoordinator tests")
}

func (r *fakeTargetRegistry) Deactivate(context.Context, string, string) (TargetReference, error) {
	panic("not used by SyncCoordinator tests")
}

func (r *fakeTargetRegistry) Reactivate(context.Context, string, string) (TargetReference, error) {
	panic("not used by SyncCoordinator tests")
}

func (r *fakeTargetRegistry) List(_ context.Context, includeInactive bool) ([]TargetReference, error) {
	if r.err != nil {
		return nil, r.err
	}
	if includeInactive {
		panic("SyncCoordinator must only list active targets")
	}
	return r.active, nil
}

type recordedAttempt struct {
	pass      PassID
	revision  TargetRevisionID
	succeeded bool
}

type fakePassCoordinatorStore struct {
	beginErr  error
	recordErr error
	// recordErrFor fails RecordAttempt only for this revision.
	recordErrFor   TargetRevisionID
	promoteErr     error
	promoted       bool
	begun          bool
	beginModel     string
	beginGrid      string
	beginModelRun  time.Time
	beginRevisions []TargetRevisionID
	attempts       []recordedAttempt
	beginCalls     int
	promoteCalls   int
	beforePromote  func()
}

func (s *fakePassCoordinatorStore) BeginPass(_ context.Context, model, grid string, modelRun time.Time, activeRevisions []TargetRevisionID) (PassID, RunID, error) {
	s.beginCalls++
	if s.beginErr != nil {
		return 0, 0, s.beginErr
	}
	s.begun = true
	s.beginModel = model
	s.beginGrid = grid
	s.beginModelRun = modelRun
	s.beginRevisions = activeRevisions
	return 1, 1, nil
}

func (s *fakePassCoordinatorStore) RecordAttempt(_ context.Context, pass PassID, revision TargetRevisionID, succeeded bool) error {
	if s.recordErr != nil && (s.recordErrFor == 0 || s.recordErrFor == revision) {
		return s.recordErr
	}
	s.attempts = append(s.attempts, recordedAttempt{pass: pass, revision: revision, succeeded: succeeded})
	return nil
}

func (s *fakePassCoordinatorStore) PromotePass(_ context.Context, _ PassID) (bool, error) {
	s.promoteCalls++
	if s.beforePromote != nil {
		s.beforePromote()
	}
	if s.promoteErr != nil {
		return false, s.promoteErr
	}
	return s.promoted, nil
}

// fakeOperationalStore records every OperationalStore call so a coordinator
// test can assert exactly what Run wired through it, without a real database.
type fakeOperationalStore struct {
	job         SyncJobID
	observedRun RunID
	gapRecorded bool
	startErr    error
	observeErr  error
	attachErr   error
	failureErr  error
	finishErr   error
	attachedJob SyncJobID
	attachedRun RunID
	failures    []recordedFailure
	finishCalls int
	finished    SyncJobSummary
}

type recordedFailure struct {
	pass     PassID
	revision TargetRevisionID
	category FailureCategory
}

func (s *fakeOperationalStore) StartJob(context.Context, time.Time) (SyncJobID, error) {
	if s.startErr != nil {
		return 0, s.startErr
	}
	s.job = 1
	return s.job, nil
}

func (s *fakeOperationalStore) AttachJobRun(_ context.Context, job SyncJobID, run RunID) error {
	if s.attachErr != nil {
		return s.attachErr
	}
	s.attachedJob = job
	s.attachedRun = run
	return nil
}

func (s *fakeOperationalStore) ObserveRunAndRecordGap(context.Context, string, string, time.Time) (RunID, bool, error) {
	if s.observeErr != nil {
		return 0, false, s.observeErr
	}
	if s.observedRun != 0 {
		return s.observedRun, s.gapRecorded, nil
	}
	return 1, s.gapRecorded, nil
}

func (s *fakeOperationalStore) RecordAttemptFailure(_ context.Context, pass PassID, revision TargetRevisionID, category FailureCategory) error {
	if s.failureErr != nil {
		return s.failureErr
	}
	s.failures = append(s.failures, recordedFailure{pass: pass, revision: revision, category: category})
	return nil
}

func (s *fakeOperationalStore) FinishJob(_ context.Context, _ SyncJobID, summary SyncJobSummary) error {
	s.finishCalls++
	s.finished = summary
	return s.finishErr
}

func TestSyncCoordinatorReportsActualObservedRun(t *testing.T) {
	point := Point{Longitude: -8.5, Latitude: 43.2}
	coordinator := newCoordinator(
		&fakeTargetRegistry{active: []TargetReference{activeReference(1, point)}},
		&sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC), point)}},
		&fakePassCoordinatorStore{promoted: false},
	)
	coordinator.Operations = &fakeOperationalStore{observedRun: 42}

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result.ObservedRunID != 42 || result.Promoted {
		t.Fatalf("expected actual observed run without promotion, got %+v", result)
	}
}

func TestSyncCoordinatorReturnsSummaryFailureAfterSuccessfulPass(t *testing.T) {
	point := Point{Longitude: -8.5, Latitude: 43.2}
	finishErr := errors.New("finish failed")
	coordinator := newCoordinator(
		&fakeTargetRegistry{active: []TargetReference{activeReference(1, point)}},
		&sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC), point)}},
		&fakePassCoordinatorStore{promoted: true},
	)
	coordinator.Operations = &fakeOperationalStore{finishErr: finishErr}

	result, err := coordinator.Run(context.Background())
	if !errors.Is(err, finishErr) || !result.Promoted {
		t.Fatalf("expected promoted result and summary failure, got result=%+v err=%v", result, err)
	}
}

func TestSyncCoordinatorPreservesOriginalFailureWhenSummaryAlsoFails(t *testing.T) {
	listErr := errors.New("list failed")
	finishErr := errors.New("finish failed")
	coordinator := newCoordinator(&fakeTargetRegistry{err: listErr}, &sequencedNumericProvider{}, &fakePassCoordinatorStore{})
	coordinator.Operations = &fakeOperationalStore{finishErr: finishErr}

	_, err := coordinator.Run(context.Background())
	if !errors.Is(err, listErr) || !errors.Is(err, finishErr) {
		t.Fatalf("expected both causes, got %v", err)
	}
}

var _ TargetRegistry = (*fakeTargetRegistry)(nil)
var _ PassCoordinatorStore = (*fakePassCoordinatorStore)(nil)
var _ OperationalStore = (*fakeOperationalStore)(nil)

func activeReference(revision TargetRevisionID, point Point) TargetReference {
	return TargetReference{
		SourceCapability: "hiking-evaluation",
		SourceReference:  "test",
		Revision:         revision,
		Point:            point,
		ValidFrom:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func confirmingForecast(modelRun time.Time, point Point) NumericForecast {
	return NumericForecast{
		Model:       "WRF",
		Grid:        "1km",
		ModelRun:    modelRun,
		RawResponse: []byte(`{"type":"FeatureCollection"}`),
		Values: []NumericValue{{
			Model: "WRF", Grid: "1km", ModelRun: modelRun,
			ValidInstant: modelRun.Add(time.Hour), Variable: VariableAirTemperature, Unit: UnitDegreesCelsius,
			Value: 12.5, RequestedPoint: point, EffectivePoint: point,
			Provenance: Provenance{SourceField: "temperature", SourceVersion: "meteosix_v5"},
		}},
	}
}

// unconfirmedForecast is a valid response (no Go error) that never confirms
// a run instant: a whole-point target_error, the only case ModelRun is zero
// (see NumericProvider.FetchNumeric's own doc comment).
func unconfirmedForecast(point Point) NumericForecast {
	return NumericForecast{
		Model:       "WRF",
		Grid:        "1km",
		RawResponse: []byte(`{"type":"FeatureCollection"}`),
		Absences: []NumericAbsence{{
			Cause: CauseTargetError, RequestedPoint: point,
		}},
	}
}

func newCoordinator(registry TargetRegistry, provider NumericProvider, runs PassCoordinatorStore) *SyncCoordinator {
	return &SyncCoordinator{
		Targets:  registry,
		Provider: provider,
		Solar:    &fakeSolarProvider{},
		RawStore: &fakeRawResponseStore{},
		Values:   &fakeValueStore{},
		Runs:     runs,
		Clock:    fixedClock(),
	}
}

func TestSyncCoordinatorHandlesEmptyRegistry(t *testing.T) {
	registry := &fakeTargetRegistry{}
	runs := &fakePassCoordinatorStore{}
	coordinator := newCoordinator(registry, &sequencedNumericProvider{}, runs)

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result.Promoted || len(result.Attempts) != 0 || result.Model != "" {
		t.Fatalf("expected zero-value result, got %+v", result)
	}
	if runs.beginCalls != 0 {
		t.Fatalf("expected BeginPass never called, got %d calls", runs.beginCalls)
	}
}

func TestSyncCoordinatorPromotesAfterFullSuccess(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{
		confirmingForecast(modelRun, pointA),
		confirmingForecast(modelRun, pointB),
	}}
	runs := &fakePassCoordinatorStore{promoted: true}
	coordinator := newCoordinator(registry, provider, runs)

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	assertBegunPass(t, runs, modelRun, []TargetRevisionID{1, 2})
	assertRecordedAttempts(t, runs.attempts, true, true)
	if !result.Promoted {
		t.Fatalf("expected Promoted true, got %+v", result)
	}
	if result.Model != "WRF" || result.Grid != "1km" || !result.ModelRun.Equal(modelRun) {
		t.Fatalf("unexpected result identity: %+v", result)
	}
	if len(result.Attempts) != 2 || result.Succeeded() != 2 || result.Failed() != 0 {
		t.Fatalf("unexpected attempts in result: %+v", result)
	}
}

// assertBegunPass checks the pass was begun for the WRF 1 km run at
// modelRun over exactly the revisions in want, in order.
func assertBegunPass(t *testing.T, runs *fakePassCoordinatorStore, modelRun time.Time, want []TargetRevisionID) {
	t.Helper()
	if !runs.begun || runs.beginModel != "WRF" || runs.beginGrid != "1km" || !runs.beginModelRun.Equal(modelRun) {
		t.Fatalf("pass not begun with expected identity: %+v", runs)
	}
	if !slices.Equal(runs.beginRevisions, want) {
		t.Fatalf("unexpected snapshot: %+v", runs.beginRevisions)
	}
}

// assertRecordedAttempts checks one recorded attempt per entry in succeeded,
// in order, with that outcome.
func assertRecordedAttempts(t *testing.T, attempts []recordedAttempt, succeeded ...bool) {
	t.Helper()
	if len(attempts) != len(succeeded) {
		t.Fatalf("expected %d recorded attempts, got %+v", len(succeeded), attempts)
	}
	for i, attempt := range attempts {
		if attempt.succeeded != succeeded[i] {
			t.Fatalf("unexpected attempt outcomes: %+v", attempts)
		}
	}
}

func TestSyncCoordinatorDeduplicatesSharedRevision(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	point := Point{Longitude: -8.5, Latitude: 43.2}
	registry := &fakeTargetRegistry{active: []TargetReference{
		{SourceCapability: "hiking-evaluation", SourceReference: "route-1", Revision: 5, Point: point},
		{SourceCapability: "location-experience", SourceReference: "poi-9", Revision: 5, Point: point},
	}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(modelRun, point)}}
	runs := &fakePassCoordinatorStore{promoted: true}
	coordinator := newCoordinator(registry, provider, runs)

	if _, err := coordinator.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("expected one provider call for the shared revision, got %d", provider.calls)
	}
	if len(runs.beginRevisions) != 1 || runs.beginRevisions[0] != 5 {
		t.Fatalf("expected one snapshot entry for the shared revision, got %+v", runs.beginRevisions)
	}
	if len(runs.attempts) != 1 {
		t.Fatalf("expected one recorded attempt for the shared revision, got %+v", runs.attempts)
	}
}

func TestSyncCoordinatorPromotesAfterLocalizedFailure(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	transportErr := errors.New("transport failed")
	provider := &sequencedNumericProvider{
		responses: []NumericForecast{confirmingForecast(modelRun, pointA)},
		errs:      map[int]error{1: transportErr},
	}
	runs := &fakePassCoordinatorStore{promoted: true}
	coordinator := newCoordinator(registry, provider, runs)

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(runs.attempts) != 2 {
		t.Fatalf("expected both targets attempted, got %+v", runs.attempts)
	}
	if !runs.attempts[0].succeeded || runs.attempts[1].succeeded {
		t.Fatalf("expected target 1 to succeed and target 2 to fail: %+v", runs.attempts)
	}
	if !result.Promoted {
		t.Fatalf("expected a partial pass to still be promotable, got %+v", result)
	}
	if result.Succeeded() != 1 || result.Failed() != 1 {
		t.Fatalf("unexpected attempt counts: succeeded=%d failed=%d", result.Succeeded(), result.Failed())
	}
}

// TestSyncCoordinatorRecordsOperationalOutcomeOnLocalizedFailure proves that
// Run's Operations wiring persists a safe failure category for the one
// failed target and a partial job summary — the RecordAttemptFailure/
// FinishJob path the review found untested through the real Run() method.
func TestSyncCoordinatorRecordsOperationalOutcomeOnLocalizedFailure(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	transportErr := errors.New("transport failed")
	provider := &sequencedNumericProvider{
		responses: []NumericForecast{confirmingForecast(modelRun, pointA)},
		errs:      map[int]error{1: transportErr},
	}
	runs := &fakePassCoordinatorStore{promoted: true}
	operations := &fakeOperationalStore{}
	coordinator := newCoordinator(registry, provider, runs)
	coordinator.Operations = operations

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !result.Promoted || result.Succeeded() != 1 || result.Failed() != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	assertPartialJobWithProviderFailure(t, operations, 2)
}

// assertPartialJobWithProviderFailure checks the job was attached to a run,
// recorded exactly one provider failure for revision, and finished once as a
// partial job with one success and one failure.
func assertPartialJobWithProviderFailure(t *testing.T, operations *fakeOperationalStore, revision TargetRevisionID) {
	t.Helper()
	if operations.attachedRun == 0 {
		t.Fatalf("expected the job to be attached to the confirmed run")
	}
	if len(operations.failures) != 1 || operations.failures[0].revision != revision || operations.failures[0].category != FailureProvider {
		t.Fatalf("expected exactly one recorded provider failure for revision %d, got %+v", revision, operations.failures)
	}
	if operations.finishCalls != 1 {
		t.Fatalf("expected exactly one finish call, got %d", operations.finishCalls)
	}
	if operations.finished.Outcome != SyncOutcomePartial || operations.finished.Succeeded != 1 || operations.finished.Failed != 1 {
		t.Fatalf("unexpected finished summary: %+v", operations.finished)
	}
}

// TestSyncCoordinatorRecordsFailedJobWhenNoRunConfirmed proves the global
// failure path finishes exactly one job with a run_identity category and no
// attached run, since Run's own error wraps ErrNoRunIdentityConfirmed.
func TestSyncCoordinatorRecordsFailedJobWhenNoRunConfirmed(t *testing.T) {
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{
		unconfirmedForecast(pointA),
		unconfirmedForecast(pointB),
	}}
	runs := &fakePassCoordinatorStore{}
	operations := &fakeOperationalStore{}
	coordinator := newCoordinator(registry, provider, runs)
	coordinator.Operations = operations

	_, err := coordinator.Run(context.Background())
	if !errors.Is(err, ErrNoRunIdentityConfirmed) {
		t.Fatalf("expected ErrNoRunIdentityConfirmed, got %v", err)
	}
	if operations.attachedRun != 0 {
		t.Fatalf("expected no run ever attached, got %d", operations.attachedRun)
	}
	if len(operations.failures) != 0 {
		t.Fatalf("expected no per-target failure recorded (no pass was ever opened), got %+v", operations.failures)
	}
	if operations.finishCalls != 1 {
		t.Fatalf("expected exactly one finish call, got %d", operations.finishCalls)
	}
	if operations.finished.Outcome != SyncOutcomeFailed || operations.finished.RunID != nil {
		t.Fatalf("unexpected finished summary: %+v", operations.finished)
	}
	if operations.finished.FailureCategory == nil || *operations.finished.FailureCategory != FailureRunIdentity {
		t.Fatalf("expected FailureRunIdentity category, got %+v", operations.finished.FailureCategory)
	}
}

func TestSyncCoordinatorRecordsLaterRunMismatchAsLocalizedFailure(t *testing.T) {
	firstRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	laterRun := firstRun.Add(24 * time.Hour)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{
		confirmingForecast(firstRun, pointA),
		confirmingForecast(laterRun, pointB),
	}}
	runs := &fakePassCoordinatorStore{promoted: true}
	coordinator := newCoordinator(registry, provider, runs)

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !result.Promoted {
		t.Fatalf("expected the partial pass to remain promotable, got %+v", result)
	}
	if result.Succeeded() != 1 || result.Failed() != 1 {
		t.Fatalf("expected one successful and one failed attempt, got %+v", result)
	}
	if len(runs.attempts) != 2 || runs.attempts[1].succeeded {
		t.Fatalf("expected the later run to be recorded as a failed attempt, got %+v", runs.attempts)
	}
}

func TestSyncCoordinatorRecoversRunIdentityFromLaterTarget(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{
		unconfirmedForecast(pointA),
		confirmingForecast(modelRun, pointB),
	}}
	runs := &fakePassCoordinatorStore{promoted: true}
	coordinator := newCoordinator(registry, provider, runs)

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !runs.beginModelRun.Equal(modelRun) {
		t.Fatalf("expected pass to use target 2's confirmed run, got %v", runs.beginModelRun)
	}
	if len(runs.attempts) != 2 || runs.attempts[0].revision != 1 || !runs.attempts[0].succeeded {
		t.Fatalf("expected target 1's already-fetched outcome to be recorded as succeeded: %+v", runs.attempts)
	}
	if runs.attempts[1].revision != 2 || !runs.attempts[1].succeeded {
		t.Fatalf("expected target 2 recorded as succeeded: %+v", runs.attempts)
	}
	if provider.calls != 2 {
		t.Fatalf("expected exactly one fetch per target (no re-fetch), got %d", provider.calls)
	}
	if !result.Promoted {
		t.Fatalf("expected the pass to promote, got %+v", result)
	}
}

func TestSyncCoordinatorSkipsPassWhenNoRunConfirmed(t *testing.T) {
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{
		unconfirmedForecast(pointA),
		unconfirmedForecast(pointB),
	}}
	runs := &fakePassCoordinatorStore{}
	coordinator := newCoordinator(registry, provider, runs)

	result, err := coordinator.Run(context.Background())
	if !errors.Is(err, ErrNoRunIdentityConfirmed) {
		t.Fatalf("expected ErrNoRunIdentityConfirmed, got %v", err)
	}
	if result.Promoted || len(result.Attempts) != 0 || result.Model != "" {
		t.Fatalf("expected zero-value result, got %+v", result)
	}
	if runs.beginCalls != 0 || runs.promoteCalls != 0 {
		t.Fatalf("expected no pass to have been begun or promoted, got %+v", runs)
	}
}

func TestSyncCoordinatorStopsOnCancellationBeforePassBegins(t *testing.T) {
	registry := &fakeTargetRegistry{active: []TargetReference{activeReference(1, Point{Longitude: -8.5, Latitude: 43.2})}}
	provider := &sequencedNumericProvider{}
	runs := &fakePassCoordinatorStore{}
	coordinator := newCoordinator(registry, provider, runs)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := coordinator.Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if provider.calls != 0 {
		t.Fatalf("expected no provider call once already cancelled, got %d", provider.calls)
	}
	if runs.beginCalls != 0 {
		t.Fatalf("expected BeginPass never called, got %d", runs.beginCalls)
	}
}

func TestSyncCoordinatorRecordsCancellationDuringFirstProviderFetch(t *testing.T) {
	point := Point{Longitude: -8.5, Latitude: 43.2}
	ctx, cancel := context.WithCancel(context.Background())
	provider := &sequencedNumericProvider{
		errs:      map[int]error{0: context.Canceled},
		afterCall: func(int) { cancel() },
	}
	store := &fakeOperationalStore{}
	coordinator := newCoordinator(
		&fakeTargetRegistry{active: []TargetReference{activeReference(1, point)}},
		provider,
		&fakePassCoordinatorStore{},
	)
	coordinator.Operations = store

	_, err := coordinator.Run(ctx)
	if !errors.Is(err, context.Canceled) || store.finished.Outcome != operations.SyncOutcomeCanceled {
		t.Fatalf("expected canceled error and summary, err=%v summary=%+v", err, store.finished)
	}
}

func TestSyncCoordinatorStopsOnCancellationDuringPass(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	ctx, cancel := context.WithCancel(context.Background())
	provider := &sequencedNumericProvider{
		responses: []NumericForecast{confirmingForecast(modelRun, pointA)},
		afterCall: func(callIndex int) {
			if callIndex == 0 {
				cancel()
			}
		},
	}
	runs := &fakePassCoordinatorStore{promoted: true}
	coordinator := newCoordinator(registry, provider, runs)

	_, err := coordinator.Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("expected the walk to stop before fetching target 2, got %d calls", provider.calls)
	}
	if runs.promoteCalls != 0 {
		t.Fatalf("expected PromotePass never called after cancellation, got %d", runs.promoteCalls)
	}
}

func TestSyncCoordinatorReturnsErrorOnBeginPassFailure(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	point := Point{Longitude: -8.5, Latitude: 43.2}
	registry := &fakeTargetRegistry{active: []TargetReference{activeReference(1, point)}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(modelRun, point)}}
	beginErr := errors.New("begin pass failed")
	runs := &fakePassCoordinatorStore{beginErr: beginErr}
	coordinator := newCoordinator(registry, provider, runs)

	_, err := coordinator.Run(context.Background())
	if !errors.Is(err, beginErr) {
		t.Fatalf("expected wrapped begin pass error, got %v", err)
	}
	if len(runs.attempts) != 0 || runs.promoteCalls != 0 {
		t.Fatalf("expected no attempt recorded and no promotion, got %+v", runs)
	}
}

func TestSyncCoordinatorReturnsErrorOnRecordAttemptFailure(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{
		activeReference(1, pointA),
		activeReference(2, pointB),
	}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{
		confirmingForecast(modelRun, pointA),
		confirmingForecast(modelRun, pointB),
	}}
	recordErr := errors.New("record attempt failed")
	runs := &fakePassCoordinatorStore{recordErr: recordErr}
	coordinator := newCoordinator(registry, provider, runs)

	_, err := coordinator.Run(context.Background())
	if !errors.Is(err, recordErr) {
		t.Fatalf("expected wrapped record attempt error, got %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("expected the walk to stop after the first failed record, got %d calls", provider.calls)
	}
	if runs.promoteCalls != 0 {
		t.Fatalf("expected no promotion attempt, got %d", runs.promoteCalls)
	}
}

func TestSyncCoordinatorReturnsErrorOnPromotePassFailure(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	point := Point{Longitude: -8.5, Latitude: 43.2}
	registry := &fakeTargetRegistry{active: []TargetReference{activeReference(1, point)}}
	provider := &sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(modelRun, point)}}
	promoteErr := errors.New("promote pass failed")
	runs := &fakePassCoordinatorStore{promoteErr: promoteErr}
	coordinator := newCoordinator(registry, provider, runs)

	_, err := coordinator.Run(context.Background())
	if !errors.Is(err, promoteErr) {
		t.Fatalf("expected wrapped promote pass error, got %v", err)
	}
	if len(runs.attempts) != 1 {
		t.Fatalf("expected the one target to still be recorded as attempted, got %+v", runs.attempts)
	}
}

func TestSyncCoordinatorReturnsErrorOnListFailure(t *testing.T) {
	listErr := errors.New("list failed")
	registry := &fakeTargetRegistry{err: listErr}
	runs := &fakePassCoordinatorStore{}
	coordinator := newCoordinator(registry, &sequencedNumericProvider{}, runs)

	_, err := coordinator.Run(context.Background())
	if !errors.Is(err, listErr) {
		t.Fatalf("expected wrapped list error, got %v", err)
	}
}

func TestClassifyFailure(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want FailureCategory
	}{
		{"no run identity", fmt.Errorf("sync: %w", ErrNoRunIdentityConfirmed), operations.FailureRunIdentity},
		{"run identity mismatch", errRunIdentityMismatch, operations.FailureRunIdentity},
		{"canceled", fmt.Errorf("sync: %w", context.Canceled), operations.FailureCanceled},
		{"deadline", fmt.Errorf("sync: %w", context.DeadlineExceeded), operations.FailureCanceled},
		{"canceled persistence call", fmt.Errorf("%w: %w", operations.ErrPersistence, context.Canceled), operations.FailureCanceled},
		{"persistence", fmt.Errorf("sync: %w: db down", operations.ErrPersistence), operations.FailurePersistence},
		{"provider", errors.New("transport failed"), operations.FailureProvider},
	}
	for _, tc := range cases {
		if got := ClassifyFailure(tc.err); got != tc.want {
			t.Errorf("%s: ClassifyFailure = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestSyncCoordinatorRecordsPersistenceCategoryForStoreFailures proves every
// global store failure is summarized as persistence rather than provider.
func TestSyncCoordinatorRecordsPersistenceCategoryForStoreFailures(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	storeErr := errors.New("store failed")
	cases := []struct {
		name     string
		registry *fakeTargetRegistry
		runs     *fakePassCoordinatorStore
	}{
		{"list targets", &fakeTargetRegistry{err: storeErr}, &fakePassCoordinatorStore{}},
		{"begin pass", &fakeTargetRegistry{active: []TargetReference{activeReference(1, pointA)}}, &fakePassCoordinatorStore{beginErr: storeErr}},
		{"record attempt", &fakeTargetRegistry{active: []TargetReference{activeReference(1, pointA), activeReference(2, pointB)}}, &fakePassCoordinatorStore{recordErr: storeErr}},
		{"promote pass", &fakeTargetRegistry{active: []TargetReference{activeReference(1, pointA)}}, &fakePassCoordinatorStore{promoteErr: storeErr}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := &sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(modelRun, pointA), confirmingForecast(modelRun, pointB)}}
			store := &fakeOperationalStore{}
			coordinator := newCoordinator(tc.registry, provider, tc.runs)
			coordinator.Operations = store

			_, err := coordinator.Run(context.Background())
			if !errors.Is(err, storeErr) || ClassifyFailure(err) != operations.FailurePersistence {
				t.Fatalf("expected persistence failure wrapping the store cause, got %v", err)
			}
			if store.finished.FailureCategory == nil || *store.finished.FailureCategory != operations.FailurePersistence {
				t.Fatalf("expected persisted persistence category, got %+v", store.finished)
			}
		})
	}
}

func TestSyncCoordinatorClassifiesSummaryFailureAsPersistence(t *testing.T) {
	point := Point{Longitude: -8.5, Latitude: 43.2}
	coordinator := newCoordinator(
		&fakeTargetRegistry{active: []TargetReference{activeReference(1, point)}},
		&sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC), point)}},
		&fakePassCoordinatorStore{promoted: true},
	)
	coordinator.Operations = &fakeOperationalStore{finishErr: errors.New("finish failed")}

	result, err := coordinator.Run(context.Background())
	if !result.Promoted || ClassifyFailure(err) != operations.FailurePersistence {
		t.Fatalf("expected promoted result with persistence failure, got result=%+v err=%v", result, err)
	}
}

func TestSyncCoordinatorSummarizesInterruptedStoreFailureAsCanceled(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	point := Point{Longitude: -8.5, Latitude: 43.2}
	ctx, cancel := context.WithCancel(context.Background())
	runs := &fakePassCoordinatorStore{promoteErr: errors.New("connection closed")}
	store := &fakeOperationalStore{}
	provider := &sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(modelRun, point)}}
	coordinator := newCoordinator(&fakeTargetRegistry{active: []TargetReference{activeReference(1, point)}}, provider, runs)
	coordinator.Operations = store
	runs.beforePromote = cancel

	_, err := coordinator.Run(ctx)
	if ClassifyFailure(err) != operations.FailureCanceled || store.finished.Outcome != operations.SyncOutcomeCanceled {
		t.Fatalf("expected canceled error and summary, err=%v summary=%+v", err, store.finished)
	}
}
