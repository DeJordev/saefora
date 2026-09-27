//go:build integration

package integration_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

type readinessQueryKey struct{}

type readinessSnapshotTracer struct {
	onRevisionRead func() error
	once           sync.Once
	called         bool
	err            error
}

func (tracer *readinessSnapshotTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(data.SQL, "-- name: GetRouteRevision :one") {
		return context.WithValue(ctx, readinessQueryKey{}, true)
	}
	return ctx
}

func (tracer *readinessSnapshotTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if ctx.Value(readinessQueryKey{}) == true && data.Err == nil {
		tracer.once.Do(func() {
			tracer.called = true
			tracer.err = tracer.onRevisionRead()
		})
	}
}

func TestRouteCatalogReadinessSnapshot_ConcurrentEditKeepsOneVersion(t *testing.T) {
	ctx := context.Background()
	pool := routeCatalogPool(t)
	draftsUC := drafts.NewUseCase(postgres.NewStore(pool))
	imported, err := draftsUC.Import(ctx, drafts.ImportInput{
		Source: "Original source",
		RawGPX: []byte(gpxReadinessInterior),
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })
	seedFullEditorialData(t, draftsUC, imported.RouteID, imported.RevisionNumber, "private-evidence")

	tracer := &readinessSnapshotTracer{onRevisionRead: func() error {
		points := []drafts.PointSelection{{GPXIndex: 0}, {GPXIndex: 2}, {GPXIndex: 4}}
		source := "Updated source"
		_, err := draftsUC.Edit(ctx, drafts.EditInput{
			RouteID:        imported.RouteID,
			RevisionNumber: imported.RevisionNumber,
			Source:         &source,
			Points:         &points,
		})
		return err
	}}
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("parse database config: %v", err)
	}
	config.ConnConfig.Tracer = tracer
	readPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create traced pool: %v", err)
	}
	t.Cleanup(readPool.Close)

	snapshot, err := postgres.NewStore(readPool).GetRevisionSnapshot(ctx, imported.RouteID, imported.RevisionNumber)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if !tracer.called || tracer.err != nil {
		t.Fatalf("concurrent edit was not applied: called=%v err=%v", tracer.called, tracer.err)
	}
	if snapshot.Source != "Original source" || len(snapshot.Points) != 3 || snapshot.Points[2].GPXIndex != 2 {
		t.Fatalf("snapshot mixed revision and point versions: source=%q points=%+v", snapshot.Source, snapshot.Points)
	}
}
