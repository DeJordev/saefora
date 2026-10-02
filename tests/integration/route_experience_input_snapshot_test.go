//go:build integration

package integration_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// pausingTracer holds the first query whose SQL contains statement until the
// test resumes it or the query's context ends. It lets a test commit a
// concurrent change inside a reader's open snapshot without timing sleeps.
type pausingTracer struct {
	statement string
	reached   chan struct{}
	resume    chan struct{}
	once      sync.Once
}

func newPausingTracer(statement string) *pausingTracer {
	return &pausingTracer{statement: statement, reached: make(chan struct{}), resume: make(chan struct{})}
}

func (p *pausingTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, p.statement) {
		p.once.Do(func() {
			close(p.reached)
			select {
			case <-p.resume:
			case <-ctx.Done():
			}
		})
	}
	return ctx
}

func (p *pausingTracer) awaitPause(t *testing.T, ctx context.Context) {
	t.Helper()
	select {
	case <-p.reached:
	case <-ctx.Done():
		t.Fatalf("query %q never started: %v", p.statement, ctx.Err())
	}
}

func (p *pausingTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func tracedRouteCatalogStore(t *testing.T, ctx context.Context, tracer pgx.QueryTracer) *postgres.Store {
	t.Helper()
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("parse pool configuration: %v", err)
	}
	config.ConnConfig.Tracer = tracer
	config.MinConns, config.MinIdleConns = 0, 0
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create traced pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return postgres.NewStore(pool)
}

type evaluationInputResult struct {
	input publicroute.EvaluationInput
	err   error
}

func TestRouteExperienceInput_SnapshotIsWhollyOldOrWhollyNew(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	f := newStagingFixture(t)
	routeID, oldTargets := f.publishEvaluationInputTrack(t, 12, nil)
	oldRevision := publicRevisionID(t, f.pool, routeID)
	derivePointCorrection(t, f, routeID)
	newTargets := stagedTargetIDs(f.stage(t, routeID, 2))

	// Pause the reader after its snapshot selected revision 1, before points
	// and references are read.
	tracer := newPausingTracer("name: ListRouteRevisionPoints")
	traced := tracedRouteCatalogStore(t, ctx, tracer)
	results := make(chan evaluationInputResult, 1)
	go func() {
		input, err := evaluationInputAt(traced, time.Now()).GetEvaluationInput(ctx, routeID)
		results <- evaluationInputResult{input, err}
	}()
	tracer.awaitPause(t, ctx)

	// Committed replacement switches the revision and retires revision 1's references.
	_, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1}))
	close(tracer.resume)
	if err != nil {
		t.Fatalf("replace with revision 2: %v", err)
	}
	if retired := retiredReferences(t, f.pool, oldRevision); retired != 3 {
		t.Fatalf("revision 1 has %d retired references after replacement, want 3", retired)
	}

	old := <-results
	if old.err != nil {
		t.Fatalf("paused read: %v", old.err)
	}
	assertWhollyRevision(t, "paused read", old.input, oldRevision, oldTargets, 0, 1, 2)

	fresh, err := evaluationInputAt(f.store, time.Now()).GetEvaluationInput(ctx, routeID)
	if err != nil {
		t.Fatalf("fresh read: %v", err)
	}
	assertWhollyRevision(t, "fresh read", fresh, publicRevisionID(t, f.pool, routeID), newTargets, 1, 2, 3)
	// Vertices 1 and 2 keep their coordinates, so both revisions share those targets.
	if !slices.Equal(fresh.Targets[:2], oldTargets[1:]) {
		t.Fatalf("new targets %v do not share revision 1's targets %v at shared vertices", fresh.Targets, oldTargets)
	}
}

// assertWhollyRevision checks that input carries revision with its targets
// and its evaluation points at the given track vertices.
func assertWhollyRevision(t *testing.T, name string, input publicroute.EvaluationInput, revision publicroute.RevisionID, targets []forecast.TargetRevisionID, vertices ...int) {
	t.Helper()
	if input.RevisionID != revision || !slices.Equal(input.Targets, targets) {
		t.Fatalf("%s = revision %d targets %v; want revision %d with %v", name, input.RevisionID, input.Targets, revision, targets)
	}
	assertEvaluationVertices(t, input.Route, vertices...)
}

func retiredReferences(t *testing.T, pool *pgxpool.Pool, revision publicroute.RevisionID) int {
	t.Helper()
	var retired int
	err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM route_target_references WHERE route_revision_id = $1 AND retired_at IS NOT NULL`,
		int64(revision)).Scan(&retired)
	if err != nil {
		t.Fatalf("count retired references: %v", err)
	}
	return retired
}

// assertEvaluationVertices checks that route's points are its track vertices
// in editorial order.
func assertEvaluationVertices(t *testing.T, route publicroute.Route, vertices ...int) {
	t.Helper()
	if len(route.Points) != len(vertices) {
		t.Fatalf("points = %+v, want vertices %v", route.Points, vertices)
	}
	for i, v := range vertices {
		if route.Points[i].Coordinate != route.Track[v] {
			t.Fatalf("point %d = %+v, want vertex %d %+v", i+1, route.Points[i], v, route.Track[v])
		}
	}
}
