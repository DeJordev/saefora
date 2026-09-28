//go:build integration

package integration_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

type stagingFixture struct {
	reviewFixture
	registry *forecastpostgres.TargetRegistry
}

func newStagingFixture(t *testing.T) stagingFixture {
	t.Helper()
	f := newReviewFixture(t)
	return stagingFixture{reviewFixture: f, registry: forecastpostgres.NewTargetRegistry(f.pool)}
}

func (f stagingFixture) useCase(now time.Time) *staging.UseCase {
	return staging.NewUseCase(f.store, f.registry, func() time.Time { return now })
}

// importApproved imports slot's track with points at the given vertices,
// approves revision 1 and schedules cleanup of its forecast references.
func (f stagingFixture) importApproved(t *testing.T, slot int, vertices ...int) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, reviewInteriorGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	if len(vertices) > 0 {
		f.selectPoints(t, imported.RouteID, 1, vertices...)
	}
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

func (f stagingFixture) selectPoints(t *testing.T, routeID uuid.UUID, number int, vertices ...int) {
	t.Helper()
	points := make([]drafts.PointSelection, len(vertices))
	for i, v := range vertices {
		points[i] = drafts.PointSelection{GPXIndex: v}
	}
	if _, err := f.drafts.Edit(context.Background(), drafts.EditInput{RouteID: routeID, RevisionNumber: number, Points: &points}); err != nil {
		t.Fatalf("select points: %v", err)
	}
}

func (f stagingFixture) approve(t *testing.T, routeID uuid.UUID, number int) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: routeID, RevisionNumber: number, Actor: "editora", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("validate revision %d: %v", number, err)
	}
	if _, err := f.review.Approve(ctx, review.ApproveInput{RouteID: routeID, RevisionNumber: number, Actor: "editora", DecidedAt: reviewTime.Add(time.Minute)}); err != nil {
		t.Fatalf("approve revision %d: %v", number, err)
	}
}

// deleteRouteForecastReferences removes the registry rows a staging test
// created: its route's references and any coordinate no reference still uses.
func deleteRouteForecastReferences(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	prefix := "route/" + routeID.String() + "/%"
	_, err := pool.Exec(ctx, `
		WITH removed AS (
			DELETE FROM forecast_target_references
			WHERE source_capability = 'route-catalog' AND source_reference LIKE $1
			RETURNING target_revision_id
		)
		DELETE FROM forecast_target_revisions v
		WHERE v.id IN (SELECT target_revision_id FROM removed)
		  AND NOT EXISTS (
			SELECT 1 FROM forecast_target_references r
			WHERE r.target_revision_id = v.id AND r.source_reference NOT LIKE $1
		  )`, prefix)
	if err != nil {
		t.Logf("delete forecast references of route %s: %v", routeID, err)
	}
}

// registryReference is one forecast-core association of a route key.
type registryReference struct {
	revision int64
	active   bool
}

func registryReferences(t *testing.T, pool *pgxpool.Pool, key string) []registryReference {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT target_revision_id, valid_until IS NULL FROM forecast_target_references
		WHERE source_capability = 'route-catalog' AND source_reference = $1
		ORDER BY valid_from`, key)
	if err != nil {
		t.Fatalf("query registry references: %v", err)
	}
	defer rows.Close()
	var refs []registryReference
	for rows.Next() {
		var ref registryReference
		if err := rows.Scan(&ref.revision, &ref.active); err != nil {
			t.Fatalf("scan registry reference: %v", err)
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate registry references: %v", err)
	}
	return refs
}

func stagingStatus(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, number int) string {
	t.Helper()
	var status string
	err := pool.QueryRow(context.Background(), `
		SELECT COALESCE((SELECT s.status FROM route_target_stagings s WHERE s.route_revision_id = r.id), 'none')
		FROM route_revisions r WHERE r.route_id = $1 AND r.revision_number = $2`, routeID, number).Scan(&status)
	if err != nil {
		t.Fatalf("read staging status: %v", err)
	}
	return status
}

func TestRouteCatalogStaging_RegistersOrderedTargetsPrivately(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApproved(t, 24, 0, 1, 2, 3, 4)
	uc := f.useCase(time.Now())

	result, err := uc.Stage(context.Background(), staging.StageInput{RouteID: routeID, RevisionNumber: 1})
	if err != nil {
		t.Fatalf("stage: %v", err)
	}

	if result.Status != staging.StatusReady || len(result.Targets) != 5 {
		t.Fatalf("result = %+v, want five ready targets", result)
	}
	assertRegisteredOnce(t, f.pool, result.Targets)
	assertStagedAtTrackVertices(t, f.pool, routeID, 5)
	assertNoPublicRevision(t, f.pool, routeID)

	repeat, err := uc.Stage(context.Background(), staging.StageInput{RouteID: routeID, RevisionNumber: 1})
	if err != nil || len(repeat.Targets) != 5 {
		t.Fatalf("repeat stage = %+v, %v", repeat, err)
	}
	if !slices.Equal(repeat.Targets, result.Targets) {
		t.Errorf("repeat targets = %+v, want %+v", repeat.Targets, result.Targets)
	}
	assertRegisteredOnce(t, f.pool, repeat.Targets)
}

// assertRegisteredOnce proves each target, in editorial order, is the single
// active forecast-core association of its key.
func assertRegisteredOnce(t *testing.T, pool *pgxpool.Pool, targets []staging.Target) {
	t.Helper()
	for i, target := range targets {
		refs := registryReferences(t, pool, target.SourceReference)
		if target.Ordinal != i || len(refs) != 1 || !refs[0].active || refs[0].revision != int64(target.TargetRevision) {
			t.Errorf("target %d = %+v, registry %+v", i, target, refs)
		}
	}
}

// assertStagedAtTrackVertices proves that every confirmed reference stores
// its point's track vertex and that forecast-core registered that coordinate.
func assertStagedAtTrackVertices(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, want int) {
	t.Helper()
	var matching int
	err := pool.QueryRow(context.Background(), `
		SELECT count(*)
		FROM route_target_references t
		JOIN route_revision_points p USING (route_revision_id, ordinal)
		JOIN route_revisions r ON r.id = t.route_revision_id
		JOIN forecast_target_revisions v ON v.id = t.target_revision_id
		WHERE r.route_id = $1
		  AND ST_Y(ST_PointN(r.track, p.gpx_index + 1)) = t.latitude
		  AND ST_X(ST_PointN(r.track, p.gpx_index + 1)) = t.longitude
		  AND v.latitude = t.latitude AND v.longitude = t.longitude`, routeID).Scan(&matching)
	if err != nil {
		t.Fatalf("compare staged coordinates: %v", err)
	}
	if matching != want {
		t.Fatalf("%d references match their track vertex and registry coordinate, want %d", matching, want)
	}
}

// faultingStagingStore fails saving one ordinal's registry result, modelling
// a registry success whose route persistence failed.
type faultingStagingStore struct {
	staging.Store
	failOrdinal int
}

func (s faultingStagingStore) WithRevision(ctx context.Context, routeID uuid.UUID, number int, fn func(context.Context, staging.Session) error) error {
	return s.Store.WithRevision(ctx, routeID, number, func(ctx context.Context, session staging.Session) error {
		return fn(ctx, faultingSession{Session: session, failOrdinal: s.failOrdinal})
	})
}

type faultingSession struct {
	staging.Session
	failOrdinal int
}

func (s faultingSession) SaveResult(ctx context.Context, revisionID int64, ordinal int, id forecast.TargetRevisionID, at time.Time) error {
	if ordinal == s.failOrdinal {
		return errors.New("injected result write failure")
	}
	return s.Session.SaveResult(ctx, revisionID, ordinal, id, at)
}

func TestRouteCatalogStaging_RecoversRegistrationWhoseResultWasNotSaved(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApproved(t, 21)
	now := time.Now()
	in := staging.StageInput{RouteID: routeID, RevisionNumber: 1}

	_, err := staging.NewUseCase(faultingStagingStore{Store: f.store, failOrdinal: 1}, f.registry, func() time.Time { return now }).Stage(context.Background(), in)

	if !errors.Is(err, staging.ErrStorageFailure) {
		t.Fatalf("faulted stage error = %v, want storage failure", err)
	}
	uncertain := registryReferences(t, f.pool, staging.SourceReference(routeID, 1, 1))
	if len(uncertain) != 1 || !uncertain[0].active {
		t.Fatalf("uncertain registration = %+v, want one active association", uncertain)
	}
	if never := registryReferences(t, f.pool, staging.SourceReference(routeID, 1, 2)); len(never) != 0 {
		t.Fatalf("point after the failure was registered: %+v", never)
	}
	if status := stagingStatus(t, f.pool, routeID, 1); status != "staging" {
		t.Fatalf("staging status = %s, want an incomplete intent", status)
	}
	assertNoPublicRevision(t, f.pool, routeID)

	result, err := f.useCase(now).Stage(context.Background(), in)
	if err != nil {
		t.Fatalf("resumed stage: %v", err)
	}
	if result.Targets[1].TargetRevision != forecast.TargetRevisionID(uncertain[0].revision) {
		t.Fatalf("recovered id %d, want the registry's %d", result.Targets[1].TargetRevision, uncertain[0].revision)
	}
	if after := registryReferences(t, f.pool, staging.SourceReference(routeID, 1, 1)); len(after) != 1 {
		t.Fatalf("idempotent retry created association history: %+v", after)
	}
	assertStagedAtTrackVertices(t, f.pool, routeID, 3)
}

func TestRouteCatalogStaging_ReplacementSharesCoordinatesWithoutMovingPublishedReferences(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 22)
	// Editing the approved revision derives revision 2 with the same track and points.
	if _, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: routeID, RevisionNumber: 1, ShortDescriptionGL: drafts.Set("Texto revisado.")}); err != nil {
		t.Fatalf("derive revision 2: %v", err)
	}
	f.approve(t, routeID, 2)
	uc := f.useCase(time.Now())
	published, err := uc.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1})
	if err != nil {
		t.Fatalf("stage revision 1: %v", err)
	}
	mustExec(t, f.pool, `
		UPDATE routes SET current_public_revision_id =
			(SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = 1)
		WHERE id = $1`, routeID)

	if _, err := uc.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1}); !errors.Is(err, staging.ErrPublished) {
		t.Fatalf("restaging the published revision: %v, want ErrPublished", err)
	}
	replacement, err := uc.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 2})
	if err != nil {
		t.Fatalf("stage replacement: %v", err)
	}

	assertReplacementSharesTargets(t, f.pool, published.Targets, replacement.Targets)
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
}

// assertReplacementSharesTargets proves the replacement registered new keys
// on the same target revisions while every published reference stayed active.
func assertReplacementSharesTargets(t *testing.T, pool *pgxpool.Pool, published, replacement []staging.Target) {
	t.Helper()
	for i, target := range replacement {
		old := registryReferences(t, pool, published[i].SourceReference)
		if target.SourceReference == published[i].SourceReference || target.TargetRevision != published[i].TargetRevision {
			t.Errorf("replacement target %d = %+v, want a new key sharing %d", i, target, published[i].TargetRevision)
		}
		if len(old) != 1 || !old[0].active || old[0].revision != int64(published[i].TargetRevision) {
			t.Errorf("published reference %d changed: %+v", i, old)
		}
	}
}

func assertPublicRevisionNumber(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, want int) {
	t.Helper()
	var number int
	err := pool.QueryRow(context.Background(), `
		SELECT r.revision_number FROM routes ro JOIN route_revisions r ON r.id = ro.current_public_revision_id
		WHERE ro.id = $1`, routeID).Scan(&number)
	if err != nil || number != want {
		t.Fatalf("public revision = %d (%v), want %d", number, err, want)
	}
}

func TestRouteCatalogStaging_RefusesExpiredPermissionAtTheInstant(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(23))
	routeID := imported.RouteID
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, routeID) })
	expires := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Microsecond)
	if _, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: routeID, RevisionNumber: 1, PermissionExpiresAt: drafts.Set(expires)}); err != nil {
		t.Fatalf("set permission expiry: %v", err)
	}
	f.approve(t, routeID, 1)
	in := staging.StageInput{RouteID: routeID, RevisionNumber: 1}

	if _, err := f.useCase(expires).Stage(ctx, in); !errors.Is(err, staging.ErrPermissionExpired) {
		t.Fatalf("stage at expiry: %v, want ErrPermissionExpired", err)
	}
	if status := stagingStatus(t, f.pool, routeID, 1); status != "none" {
		t.Fatalf("expired revision gained staging %s", status)
	}
	if refs := registryReferences(t, f.pool, staging.SourceReference(routeID, 1, 0)); len(refs) != 0 {
		t.Fatalf("expired revision registered %+v", refs)
	}

	if result, err := f.useCase(expires.Add(-time.Microsecond)).Stage(ctx, in); err != nil || result.Status != staging.StatusReady {
		t.Fatalf("stage just before expiry = %+v, %v", result, err)
	}
}
