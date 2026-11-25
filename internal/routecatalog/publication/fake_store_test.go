package publication_test

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

var (
	promoteTime = time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
	errInjected = errors.New("injected failure at 42.880,-8.545")
)

func fixedClock(at time.Time) func() time.Time { return func() time.Time { return at } }

// track is a six-vertex WGS 84 line; each vertex is a distinct coordinate.
var track = []routecatalog.Coordinate{
	{Latitude: 42.880, Longitude: -8.545},
	{Latitude: 42.881, Longitude: -8.546},
	{Latitude: 42.882, Longitude: -8.547},
	{Latitude: 42.883, Longitude: -8.548},
	{Latitude: 42.884, Longitude: -8.549},
	{Latitude: 42.885, Longitude: -8.550},
}

// stagedCandidate returns an approved, unpublished revision of an unpublished
// route whose n points select the first n track vertices and whose ready
// staging confirmed target revision 100+ordinal for each of them.
func stagedCandidate(n int) publication.Candidate {
	routeID := uuid.New()
	points := make([]staging.StoredPoint, n)
	refs := make([]staging.Reference, n)
	for i := range points {
		points[i] = staging.StoredPoint{Ordinal: i, GPXIndex: i}
		refs[i] = staging.Reference{
			Ordinal:         i,
			SourceReference: staging.SourceReference(routeID, 2, i),
			Point:           forecast.Point{Latitude: track[i].Latitude, Longitude: track[i].Longitude},
			TargetRevision:  forecast.TargetRevisionID(100 + i),
		}
	}
	return publication.Candidate{Revision: staging.Revision{
		ID: 41, RouteID: routeID, Number: 2,
		State:   routecatalog.StateApproved,
		Track:   track,
		Points:  points,
		Staging: &staging.Staging{Status: staging.StatusReady, References: refs},
	}}
}

// fakeStore models one route revision whose promotion transaction commits
// only when the promotion function succeeds.
type fakeStore struct {
	mu        sync.Mutex
	candidate publication.Candidate
	decisions []publication.Decision
	// withdrawals and withdrawalReasons record the committed withdrawal
	// decisions; the reason stays in the store and never reaches a result.
	withdrawals       []publication.Decision
	withdrawalReasons []string
	// replacedBy records, per written decision id, the revision id it replaced.
	replacedBy  map[int64]int64
	missing     bool
	failLoad    error
	failObserve error
	// failPublish fails the pointer and decision writes, rolling them back.
	failPublish error
	// failWithdraw fails the withdrawal writes, rolling them back.
	failWithdraw error
	// failExpire fails the expiry writes, rolling them back.
	failExpire error
	// failScan fails the due-expiry scan.
	failScan error
	// scanStale makes the due-expiry scan offer the revision whatever its
	// state, as a scan that raced with a competing decision does.
	scanStale bool
	// expiries records the committed automatic expiry records.
	expiries []publication.Expiry
	// loseCommit commits the transaction but reports a failure, as a lost
	// commit acknowledgement does.
	loseCommit     error
	sessions       int
	blockedThrough int
	lift           publication.LiftSyncBlockResult
}

func newFakeStore(c publication.Candidate) *fakeStore {
	return &fakeStore{candidate: c, replacedBy: map[int64]int64{}}
}

func (s *fakeStore) WithPromotion(ctx context.Context, routeID uuid.UUID, number int, fn func(context.Context, publication.Session) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions++
	if s.missing || routeID != s.candidate.RouteID || number != s.candidate.Number {
		return publication.ErrNotFound
	}
	tx := &fakeSession{store: s, candidate: copyCandidate(s.candidate), replacedBy: map[int64]int64{}}
	if err := fn(ctx, tx); err != nil {
		return err
	}
	s.candidate = tx.candidate
	s.decisions = append(s.decisions, tx.written...)
	s.withdrawals = append(s.withdrawals, tx.withdrawn...)
	s.expiries = append(s.expiries, tx.expired...)
	s.withdrawalReasons = append(s.withdrawalReasons, tx.reasons...)
	for id, old := range tx.replacedBy {
		s.replacedBy[id] = old
	}
	if s.loseCommit != nil {
		err := s.loseCommit
		s.loseCommit = nil
		return err
	}
	return nil
}

func (s *fakeStore) ObserveRoute(_ context.Context, routeID uuid.UUID) (publication.RouteState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failObserve != nil {
		return publication.RouteState{}, s.failObserve
	}
	if s.missing || routeID != s.candidate.RouteID {
		return publication.RouteState{}, publication.ErrNotFound
	}
	return routeState(s.candidate), nil
}

func routeState(c publication.Candidate) publication.RouteState {
	state := publication.RouteState{Withdrawn: c.Withdrawn}
	if c.Current != nil {
		state.PublicRevision = c.Current.Number
	}
	return state
}

// copyCandidate copies the pointers a session may replace, so an aborted
// transaction leaves the committed candidate untouched.
func copyCandidate(c publication.Candidate) publication.Candidate {
	if c.Current != nil {
		current := *c.Current
		c.Current = &current
	}
	if c.Replaced != nil {
		old := *c.Replaced
		c.Replaced = &old
	}
	return c
}

// fakeSession holds uncommitted writes until its transaction commits.
type fakeSession struct {
	store      *fakeStore
	candidate  publication.Candidate
	written    []publication.Decision
	withdrawn  []publication.Decision
	expired    []publication.Expiry
	reasons    []string
	replacedBy map[int64]int64
}

// ListDueExpiries returns the route's public revision when its unrecorded
// permission expiry is due, as the SQL scan does.
func (s *fakeStore) ListDueExpiries(_ context.Context, at time.Time, limit int) ([]staging.RevisionKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failScan != nil {
		return nil, s.failScan
	}
	c := s.candidate
	due := c.Published && !c.Withdrawn && c.Expiry == nil && c.PermissionExpiresAt != nil && !c.PermissionExpiresAt.After(at)
	if limit < 1 || (!due && !s.scanStale) {
		return nil, nil
	}
	return []staging.RevisionKey{{RouteID: c.RouteID, RevisionNumber: c.Number}}, nil
}

// Expire records the automatic expiry of the visible public revision and
// releases its staging for retirement, as the SQL session does.
func (s *fakeSession) Expire(_ context.Context, revisionID int64, effectiveAt, recordedAt time.Time) (publication.Expiry, error) {
	if s.store.failExpire != nil {
		return publication.Expiry{}, s.store.failExpire
	}
	if s.candidate.Current == nil || s.candidate.Current.ID != revisionID || s.candidate.Withdrawn || s.candidate.Expiry != nil {
		return publication.Expiry{}, publication.ErrConflict
	}
	e := publication.Expiry{ID: int64(len(s.store.expiries) + 1), EffectiveAt: effectiveAt, RecordedAt: recordedAt}
	if s.candidate.Current.Retirement == "" {
		s.candidate.Current.Retirement = staging.RetirementPending
	}
	s.candidate.Expiry = &e
	s.expired = append(s.expired, e)
	return e, nil
}

func (s *fakeSession) Load(context.Context) (publication.Candidate, error) {
	if s.store.failLoad != nil {
		return publication.Candidate{}, s.store.failLoad
	}
	return s.candidate, nil
}

// Publish switches the pointer only while the current public revision is
// still replacing, and releases that revision as the SQL session does.
func (s *fakeSession) Publish(_ context.Context, revisionID, replacing int64, actor string, at time.Time) (publication.Decision, error) {
	if s.store.failPublish != nil {
		return publication.Decision{}, s.store.failPublish
	}
	var current int64
	if s.candidate.Current != nil {
		current = s.candidate.Current.ID
	}
	if current != replacing || revisionID != s.candidate.ID {
		return publication.Decision{}, publication.ErrConflict
	}
	d := publication.Decision{ID: int64(len(s.store.decisions) + 1), Actor: actor, DecidedAt: at}
	if old := s.candidate.Current; old != nil {
		if old.Retirement == "" {
			old.Retirement = staging.RetirementPending
		}
		s.candidate.Replaced = old
		s.replacedBy[d.ID] = old.ID
	}
	s.candidate.Current = &publication.PublicRevision{ID: revisionID, Number: s.candidate.Number}
	s.candidate.Published, s.candidate.Withdrawn, s.candidate.Decision = true, false, &d
	s.written = append(s.written, d)
	return d, nil
}

// Withdraw hides the route only while revisionID is still its visible public
// revision, and releases that revision's staging as the SQL session does.
func (s *fakeSession) Withdraw(_ context.Context, revisionID int64, actor, reason string, at time.Time, kind publication.WithdrawalKind) (publication.Decision, error) {
	if s.store.failWithdraw != nil {
		return publication.Decision{}, s.store.failWithdraw
	}
	if s.candidate.Current == nil || s.candidate.Current.ID != revisionID || s.candidate.Withdrawn {
		return publication.Decision{}, publication.ErrConflict
	}
	d := publication.Decision{ID: int64(len(s.store.withdrawals) + 1), Actor: actor, DecidedAt: at}
	if s.candidate.Current.Retirement == "" {
		s.candidate.Current.Retirement = staging.RetirementPending
	}
	s.candidate.Withdrawn, s.candidate.Withdrawal = true, &d
	s.candidate.SourceStale = kind == publication.SourceWithdrawal
	s.candidate.SyncBlocked = kind == publication.ManualWithdrawal && s.candidate.SyncActor != ""
	s.withdrawn, s.reasons = append(s.withdrawn, d), append(s.reasons, reason)
	return d, nil
}

// public reports whether the committed state publishes the revision.
func (s *fakeStore) public() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.candidate.Published
}

// state returns the committed route state.
func (s *fakeStore) state() publication.RouteState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return routeState(s.candidate)
}

// fakeRetirer records retirement attempts and returns queued failures first.
type fakeRetirer struct {
	mu    sync.Mutex
	calls []staging.RevisionKey
	fail  []error
}

func (r *fakeRetirer) RetireReleased(_ context.Context, key staging.RevisionKey) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, key)
	if len(r.fail) > 0 {
		err := r.fail[0]
		r.fail = r.fail[1:]
		return false, err
	}
	return true, nil
}

func (s *fakeStore) LiftSyncBlock(_ context.Context, in publication.LiftSyncBlockInput, at time.Time) (publication.LiftSyncBlockResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.blockedThrough == 0 || in.RouteID != s.candidate.RouteID || in.RevisionNumber != s.candidate.Number {
		return publication.LiftSyncBlockResult{}, publication.ErrNoSyncBlock
	}
	if s.lift == (publication.LiftSyncBlockResult{}) {
		s.lift = publication.LiftSyncBlockResult{RouteID: in.RouteID, RevisionNumber: in.RevisionNumber, Actor: in.Actor, LiftedAt: at, ThroughRevision: s.blockedThrough}
	}
	return s.lift, nil
}
