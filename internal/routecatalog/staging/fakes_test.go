package staging_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

var (
	stageTime   = time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
	errInjected = errors.New("injected failure")
)

func fixedClock(at time.Time) func() time.Time { return func() time.Time { return at } }

// track is a five-vertex WGS 84 line; each vertex is a distinct coordinate.
var track = []routecatalog.Coordinate{
	{Latitude: 42.880, Longitude: -8.545},
	{Latitude: 42.881, Longitude: -8.546},
	{Latitude: 42.882, Longitude: -8.547},
	{Latitude: 42.883, Longitude: -8.548},
	{Latitude: 42.884, Longitude: -8.549},
	{Latitude: 42.885, Longitude: -8.550},
}

// approvedRevision returns an approved, unpublished revision whose n points
// select the first n track vertices in editorial order.
func approvedRevision(n int) staging.Revision {
	points := make([]staging.StoredPoint, n)
	for i := range points {
		points[i] = staging.StoredPoint{Ordinal: i, GPXIndex: i}
	}
	return staging.Revision{
		ID: 41, RouteID: uuid.New(), Number: 2,
		State:  routecatalog.StateApproved,
		Track:  track,
		Points: points,
	}
}

func pointAt(gpxIndex int) forecast.Point {
	return forecast.Point{Latitude: track[gpxIndex].Latitude, Longitude: track[gpxIndex].Longitude}
}

// fakeStore models one serialized revision whose session writes are durable
// immediately, as the PostgreSQL session's autocommitted statements are.
type fakeStore struct {
	mu         sync.Mutex
	rev        staging.Revision
	missing    bool
	failCreate error
	failReady  error
	// failSave fails the next result write for an ordinal once.
	failSave map[int]error
	// failRetirement fails the next retirement outcome write for an ordinal once.
	failRetirement map[int]error
	sessions       int
	// listLimits records the limit of every scan.
	listLimits []int
}

func newFakeStore(rev staging.Revision) *fakeStore {
	return &fakeStore{rev: rev, failSave: map[int]error{}, failRetirement: map[int]error{}}
}

func (s *fakeStore) WithRevision(ctx context.Context, routeID uuid.UUID, number int, fn func(context.Context, staging.Session) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions++
	if s.missing || routeID != s.rev.RouteID || number != s.rev.Number {
		return staging.ErrNotFound
	}
	return fn(ctx, (*fakeSession)(s))
}

func (s *fakeStore) ListExpiredStagings(_ context.Context, at time.Time, limit int) ([]staging.RevisionKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listLimits = append(s.listLimits, limit)
	st, exp := s.rev.Staging, s.rev.PermissionExpiresAt
	if st == nil || st.Status == staging.StatusClosed || st.Retirement != "" || s.rev.Published || exp == nil || at.Before(*exp) {
		return nil, nil
	}
	return []staging.RevisionKey{{RouteID: s.rev.RouteID, RevisionNumber: s.rev.Number}}, nil
}

func (s *fakeStore) ListPendingRetirements(_ context.Context, limit int) ([]staging.RevisionKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listLimits = append(s.listLimits, limit)
	if st := s.rev.Staging; st == nil || st.Status == staging.StatusStaging || st.Retirement != staging.RetirementPending {
		return nil, nil
	}
	return []staging.RevisionKey{{RouteID: s.rev.RouteID, RevisionNumber: s.rev.Number}}, nil
}

// snapshot returns a deep copy of the stored revision for assertions.
func (s *fakeStore) snapshot() staging.Revision {
	s.mu.Lock()
	defer s.mu.Unlock()
	return copyRevision(s.rev)
}

func copyRevision(rev staging.Revision) staging.Revision {
	rev.Points = append([]staging.StoredPoint(nil), rev.Points...)
	if rev.Staging != nil {
		st := *rev.Staging
		st.References = append([]staging.Reference(nil), st.References...)
		if st.Closure != nil {
			closure := *st.Closure
			st.Closure = &closure
		}
		rev.Staging = &st
	}
	return rev
}

type fakeSession fakeStore

func (s *fakeSession) Load(context.Context) (staging.Revision, error) {
	return copyRevision(s.rev), nil
}

func (s *fakeSession) CreateIntent(_ context.Context, revisionID int64, refs []staging.Reference, _ time.Time) error {
	if s.failCreate != nil {
		return s.failCreate
	}
	if s.rev.Staging != nil || revisionID != s.rev.ID {
		return fmt.Errorf("unexpected intent for revision %d", revisionID)
	}
	s.rev.Staging = &staging.Staging{Status: staging.StatusStaging, References: append([]staging.Reference(nil), refs...)}
	return nil
}

func (s *fakeSession) SaveResult(_ context.Context, revisionID int64, ordinal int, id forecast.TargetRevisionID, _ time.Time) error {
	if err, ok := s.failSave[ordinal]; ok {
		delete(s.failSave, ordinal)
		return err
	}
	ref, err := s.reference(revisionID, ordinal)
	if err != nil {
		return err
	}
	ref.TargetRevision = id
	return nil
}

func (s *fakeSession) MarkReady(_ context.Context, revisionID int64, _ time.Time) error {
	if s.failReady != nil {
		return s.failReady
	}
	if s.rev.Staging == nil || revisionID != s.rev.ID {
		return fmt.Errorf("no staging for revision %d", revisionID)
	}
	s.rev.Staging.Status = staging.StatusReady
	return nil
}

func (s *fakeSession) Close(_ context.Context, revisionID int64, closure staging.Closure) error {
	if revisionID != s.rev.ID {
		return fmt.Errorf("unexpected closure for revision %d", revisionID)
	}
	if s.rev.Staging == nil {
		s.rev.Staging = &staging.Staging{}
	}
	if s.rev.Staging.Status == staging.StatusClosed {
		return errors.New("staging already closed")
	}
	s.rev.Staging.Status = staging.StatusClosed
	s.rev.Staging.Closure = &closure
	s.rev.Staging.Retirement = staging.RetirementPending
	return nil
}

func (s *fakeSession) SaveRetirement(_ context.Context, revisionID int64, ordinal int, outcome staging.RetirementOutcome, _ time.Time) error {
	if err, ok := s.failRetirement[ordinal]; ok {
		delete(s.failRetirement, ordinal)
		return err
	}
	ref, err := s.reference(revisionID, ordinal)
	if err != nil {
		return err
	}
	ref.Retired = outcome
	return nil
}

func (s *fakeSession) RecordRetirementAttempt(_ context.Context, revisionID int64, _ time.Time, complete bool) error {
	if s.rev.Staging == nil || s.rev.Staging.Retirement != staging.RetirementPending || revisionID != s.rev.ID {
		return errors.New("no staging pending retirement")
	}
	s.rev.Staging.RetirementAttempts++
	if complete {
		s.rev.Staging.Retirement = staging.RetirementRetired
	}
	return nil
}

func (s *fakeSession) reference(revisionID int64, ordinal int) (*staging.Reference, error) {
	if s.rev.Staging == nil || revisionID != s.rev.ID {
		return nil, fmt.Errorf("no staging for revision %d", revisionID)
	}
	for i := range s.rev.Staging.References {
		if s.rev.Staging.References[i].Ordinal == ordinal {
			return &s.rev.Staging.References[i], nil
		}
	}
	return nil, fmt.Errorf("no reference for ordinal %d", ordinal)
}

// fakeRegistry models forecast-core's registry: one target revision per
// exact coordinate and one current association per source reference.
type fakeRegistry struct {
	mu        sync.Mutex
	refs      map[string]forecast.TargetReference
	revisions map[forecast.Point]forecast.TargetRevisionID
	next      forecast.TargetRevisionID
	calls     []string
	// failRegister fails the nth Register call (1-based) with its error.
	failRegister map[int]error
	registers    int
	// failDeactivate fails the nth Deactivate call (1-based) with its error.
	failDeactivate map[int]error
	deactivates    int
	// tamperDeactivate, when set, rewrites a successful Deactivate result.
	tamperDeactivate func(forecast.TargetReference) forecast.TargetReference
	// beforeRegister, when set, runs outside the registry lock before each
	// Register, so a test can hold a registration in flight.
	beforeRegister func()
	// tamper, when set, rewrites a successful Register result.
	tamper func(forecast.TargetReference) forecast.TargetReference
}

func newFakeRegistry() *fakeRegistry {
	return &fakeRegistry{
		refs:           map[string]forecast.TargetReference{},
		revisions:      map[forecast.Point]forecast.TargetRevisionID{},
		next:           100,
		failRegister:   map[int]error{},
		failDeactivate: map[int]error{},
	}
}

func (r *fakeRegistry) Register(_ context.Context, capability, reference string, point forecast.Point) (forecast.TargetReference, error) {
	if r.beforeRegister != nil {
		r.beforeRegister()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.registers++
	r.calls = append(r.calls, "register "+reference)
	if err, ok := r.failRegister[r.registers]; ok {
		return forecast.TargetReference{}, err
	}
	id, ok := r.revisions[point]
	if !ok {
		r.next++
		id = r.next
		r.revisions[point] = id
	}
	ref := forecast.TargetReference{SourceCapability: capability, SourceReference: reference, Revision: id, Point: point, ValidFrom: stageTime}
	r.refs[capability+"|"+reference] = ref
	if r.tamper != nil {
		return r.tamper(ref), nil
	}
	return ref, nil
}

func (r *fakeRegistry) Deactivate(_ context.Context, capability, reference string) (forecast.TargetReference, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deactivates++
	r.calls = append(r.calls, "deactivate "+reference)
	if err, ok := r.failDeactivate[r.deactivates]; ok {
		return forecast.TargetReference{}, err
	}
	ref, ok := r.refs[capability+"|"+reference]
	if !ok {
		return forecast.TargetReference{}, forecast.ErrTargetReferenceNotFound
	}
	if ref.Active() {
		closed := stageTime.Add(time.Hour)
		ref.ValidUntil = &closed
		r.refs[capability+"|"+reference] = ref
	}
	if r.tamperDeactivate != nil {
		return r.tamperDeactivate(ref), nil
	}
	return ref, nil
}

// callsOf returns the recorded calls of one kind, "register" or "deactivate".
func (r *fakeRegistry) callsOf(kind string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, call := range r.calls {
		if strings.HasPrefix(call, kind+" ") {
			out = append(out, call)
		}
	}
	return out
}

func (r *fakeRegistry) registerCalls() []string { return r.callsOf("register") }

func (r *fakeRegistry) active(capability, reference string) (forecast.TargetReference, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ref, ok := r.refs[capability+"|"+reference]
	return ref, ok && ref.Active()
}
