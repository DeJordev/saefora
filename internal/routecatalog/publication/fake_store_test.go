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
	missing   bool
	failLoad  error
	// failPublish fails the pointer and decision writes, rolling them back.
	failPublish error
	// loseCommit commits the transaction but reports a failure, as a lost
	// commit acknowledgement does.
	loseCommit error
	sessions   int
}

func newFakeStore(c publication.Candidate) *fakeStore { return &fakeStore{candidate: c} }

func (s *fakeStore) WithPromotion(ctx context.Context, routeID uuid.UUID, number int, fn func(context.Context, publication.Session) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions++
	if s.missing || routeID != s.candidate.RouteID || number != s.candidate.Number {
		return publication.ErrNotFound
	}
	tx := &fakeSession{store: s, candidate: s.candidate}
	if err := fn(ctx, tx); err != nil {
		return err
	}
	s.candidate = tx.candidate
	s.decisions = append(s.decisions, tx.written...)
	if s.loseCommit != nil {
		err := s.loseCommit
		s.loseCommit = nil
		return err
	}
	return nil
}

// fakeSession holds uncommitted writes until its transaction commits.
type fakeSession struct {
	store     *fakeStore
	candidate publication.Candidate
	written   []publication.Decision
}

func (s *fakeSession) Load(context.Context) (publication.Candidate, error) {
	if s.store.failLoad != nil {
		return publication.Candidate{}, s.store.failLoad
	}
	return s.candidate, nil
}

func (s *fakeSession) Publish(_ context.Context, revisionID int64, actor string, at time.Time) (publication.Decision, error) {
	if s.store.failPublish != nil {
		return publication.Decision{}, s.store.failPublish
	}
	if s.candidate.RoutePublished || revisionID != s.candidate.ID {
		return publication.Decision{}, publication.ErrConflict
	}
	d := publication.Decision{ID: int64(len(s.store.decisions) + 1), Actor: actor, DecidedAt: at}
	s.candidate.Published, s.candidate.RoutePublished, s.candidate.Decision = true, true, &d
	s.written = append(s.written, d)
	return d, nil
}

// public reports whether the committed state publishes the revision.
func (s *fakeStore) public() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.candidate.Published
}
