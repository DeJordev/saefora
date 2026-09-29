//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	routepostgres "github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// failStatementFor installs a trigger that aborts table's event for routeID
// only, and returns a function that removes it. Cleanup also removes it.
func failStatementFor(t *testing.T, pool *pgxpool.Pool, event, table, column string, routeID uuid.UUID) func() {
	t.Helper()
	name := fmt.Sprintf("routecatalog_test_fail_%s_%s", table, strings.ReplaceAll(routeID.String(), "-", ""))
	mustExec(t, pool, fmt.Sprintf(`
		CREATE FUNCTION %[1]s() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'injected publication failure'; END $$`, name))
	mustExec(t, pool, fmt.Sprintf(`
		CREATE TRIGGER %[1]s BEFORE %[2]s ON %[3]s FOR EACH ROW
		WHEN (NEW.%[4]s = '%[5]s'::uuid) EXECUTE FUNCTION %[1]s()`, name, event, table, column, routeID))
	var once sync.Once
	remove := func() {
		once.Do(func() {
			mustExec(t, pool, fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON %s`, name, table))
			mustExec(t, pool, fmt.Sprintf(`DROP FUNCTION IF EXISTS %s()`, name))
		})
	}
	t.Cleanup(remove)
	return remove
}

func TestRouteCatalogPublication_FailedWriteLeavesNoPartialPublication(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 38)
	f.stage(t, routeID, 1)

	for _, step := range []struct {
		name                 string
		event, table, column string
	}{
		{"before the pointer update", "UPDATE", "routes", "id"},
		{"between the pointer update and the decision", "INSERT", "route_publication_decisions", "route_id"},
	} {
		remove := failStatementFor(t, f.pool, step.event, step.table, step.column, routeID)
		_, err := f.publisher(time.Now()).Promote(ctx, promotion(routeID, 1, "editora"))
		if !errors.Is(err, publication.ErrStorageFailure) || strings.Contains(err.Error(), "injected") {
			t.Fatalf("failure %s: %v, want a safe ErrStorageFailure", step.name, err)
		}
		assertStillPrivate(t, f.pool, routeID)
		remove()
	}

	if _, err := f.publisher(time.Now()).Promote(ctx, promotion(routeID, 1, "editora")); err != nil {
		t.Fatalf("Promote after the faults cleared: %v", err)
	}
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 {
		t.Fatalf("decisions = %+v, want one", decisions)
	}
}

// lostAcknowledgementStore commits every promotion but reports a failure, as
// a connection lost before the commit acknowledgement does.
type lostAcknowledgementStore struct {
	publication.Store
}

func (s lostAcknowledgementStore) WithPromotion(ctx context.Context, routeID uuid.UUID, number int, fn func(context.Context, publication.Session) error) error {
	if err := s.Store.WithPromotion(ctx, routeID, number, fn); err != nil {
		return err
	}
	return errors.New("connection lost before the commit acknowledgement")
}

func TestRouteCatalogPublication_RepeatDiscoversAnUnacknowledgedCommit(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 39)
	f.stage(t, routeID, 1)
	at := time.Now().UTC().Truncate(time.Microsecond)
	lost := publication.NewUseCase(lostAcknowledgementStore{Store: f.store}, f.useCase(at), func() time.Time { return at })

	if _, err := lost.Promote(ctx, promotion(routeID, 1, "editora")); !errors.Is(err, publication.ErrStorageFailure) {
		t.Fatalf("unacknowledged Promote: %v, want ErrStorageFailure", err)
	}
	got, err := f.publisher(at.Add(time.Minute)).Promote(ctx, promotion(routeID, 1, "revisor"))
	if err != nil {
		t.Fatalf("repeat: %v", err)
	}
	if got.Decision.Actor != "editora" || !got.Decision.DecidedAt.Equal(at) {
		t.Fatalf("repeat decision = %+v, want the original by editora at %v", got.Decision, at)
	}
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 {
		t.Fatalf("decisions = %+v, want one", decisions)
	}
}

func TestRouteCatalogPublication_ConcurrentPromotionsOfOneRevisionConverge(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApproved(t, 40)
	f.stage(t, routeID, 1)
	const attempts = 6
	results := make([]publication.Result, attempts)
	errs := make([]error, attempts)

	var wg sync.WaitGroup
	for i := range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = f.publisher(time.Now()).Promote(context.Background(), promotion(routeID, 1, fmt.Sprintf("editora-%d", i)))
		}()
	}
	wg.Wait()

	for i := range attempts {
		if errs[i] != nil || results[i].Decision != results[0].Decision {
			t.Fatalf("attempt %d = %+v, %v; want the decision %+v", i, results[i], errs[i], results[0].Decision)
		}
	}
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 || decisions[0].id != results[0].Decision.ID {
		t.Fatalf("decisions = %+v, want only %+v", decisions, results[0].Decision)
	}
}

func TestRouteCatalogPublication_ConcurrentRevisionsOfOneRouteHaveOneWinner(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApproved(t, 41)
	deriveApprovedRevision2(t, f, routeID)
	f.stage(t, routeID, 1)
	f.stage(t, routeID, 2)
	errs := make([]error, 3)

	var wg sync.WaitGroup
	for _, number := range []int{1, 2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[number] = f.publisher(time.Now()).Promote(context.Background(), promotion(routeID, number, "editora"))
		}()
	}
	wg.Wait()

	winner, loser := 1, 2
	if errs[1] != nil {
		winner, loser = 2, 1
	}
	if errs[winner] != nil || !errors.Is(errs[loser], publication.ErrConflict) {
		t.Fatalf("revision 1: %v, revision 2: %v; want one winner and one ErrConflict", errs[1], errs[2])
	}
	assertPublicRevisionNumber(t, f.pool, routeID, winner)
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 || decisions[0].revision != winner {
		t.Fatalf("decisions = %+v, want one for revision %d", decisions, winner)
	}
}

// TestRouteCatalogPublication_CancellationRacingPromotion queues a
// cancellation and a promotion of the same staged revision behind its
// staging lock, in each order. PostgreSQL grants the queued requests in
// order: the first wins, and the loser leaves no public revision whose
// staging closed and no closed staging of a public revision.
func TestRouteCatalogPublication_CancellationRacingPromotion(t *testing.T) {
	f := newStagingFixture(t)
	for _, tc := range []struct {
		slot           int
		promotionFirst bool
	}{{slot: 42, promotionFirst: true}, {slot: 43, promotionFirst: false}} {
		routeID := f.importApproved(t, tc.slot)
		f.stage(t, routeID, 1)
		release := holdStagingLock(t, f.pool, routeID, 1)
		var promoteErr, cancelErr error
		promote := func() {
			_, promoteErr = f.publisher(time.Now()).Promote(context.Background(), promotion(routeID, 1, "editora"))
		}
		cancel := func() {
			_, cancelErr = f.useCase(time.Now()).Cancel(context.Background(), cancelRevision(routeID, 1))
		}
		first, second := cancel, promote
		if tc.promotionFirst {
			first, second = promote, cancel
		}
		var wg sync.WaitGroup
		for i, queue := range []func(){first, second} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				queue()
			}()
			waitForAdvisoryWaiters(t, f.pool, i+1)
		}
		release()
		wg.Wait()

		assertRaceOutcome(t, f.pool, routeID, tc.promotionFirst, promoteErr, cancelErr)
	}
}

func assertRaceOutcome(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, promotionWon bool, promoteErr, cancelErr error) {
	t.Helper()
	status := stagingStatus(t, pool, routeID, 1)
	if promotionWon {
		if promoteErr != nil || !errors.Is(cancelErr, staging.ErrPublished) || status != "ready" {
			t.Fatalf("promotion first: promotion %v, cancellation %v, staging %s", promoteErr, cancelErr, status)
		}
		assertPublicRevisionNumber(t, pool, routeID, 1)
		return
	}
	if !errors.Is(promoteErr, publication.ErrStagingClosed) || cancelErr != nil || status != "closed" {
		t.Fatalf("cancellation first: promotion %v, cancellation %v, staging %s", promoteErr, cancelErr, status)
	}
	assertStillPrivate(t, pool, routeID)
}

// holdStagingLock takes revision number's staging lock on a pooled
// connection and returns a function that releases it.
func holdStagingLock(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, number int) func() {
	t.Helper()
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire lock connection: %v", err)
	}
	var revisionID int64
	if err := conn.QueryRow(ctx, `SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = $2`, routeID, number).Scan(&revisionID); err != nil {
		t.Fatalf("resolve revision: %v", err)
	}
	key := `hashtextextended('routecatalog.target_staging:' || $1::bigint::text, 0)`
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(`+key+`)`, revisionID); err != nil {
		t.Fatalf("take staging lock: %v", err)
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock(`+key+`)`, revisionID); err != nil {
				t.Errorf("release staging lock: %v", err)
			}
			conn.Release()
		})
	}
	t.Cleanup(release)
	return release
}

// waitForAdvisoryWaiters waits until at least n sessions wait for an
// advisory lock. Only one integration test runs at a time, so every waiter
// belongs to the calling test.
func waitForAdvisoryWaiters(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`).Scan(&waiting)
		if err != nil {
			t.Fatalf("count advisory waiters: %v", err)
		}
		if waiting >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d sessions wait for the staging lock, want %d", waiting, n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestRouteCatalogPublication_WaitingPromotionDoesNotExhaustSharedPool queues
// a promotion behind a staging that holds the revision lock while its
// registry call needs the pool's only connection. The staging finishes and
// the promotion then publishes its ready targets.
func TestRouteCatalogPublication_WaitingPromotionDoesNotExhaustSharedPool(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApproved(t, 44)
	pool := stagingPoolWithLimit(t, 1)
	store := routepostgres.NewStore(pool)
	barrier := registrationBarrier{
		Registry: forecastpostgres.NewTargetRegistry(pool),
		arrived:  make(chan struct{}, 10),
		release:  make(chan struct{}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	staged := make(chan error, 1)
	go func() {
		_, err := staging.NewUseCase(store, barrier, time.Now).Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1})
		staged <- err
	}()
	if err := awaitRegistrations(ctx, barrier.arrived, 1); err != nil {
		close(barrier.release)
		t.Fatalf("staging did not reach the registry: %v", err)
	}
	promoted := make(chan error, 1)
	go func() {
		_, err := publication.NewUseCase(store, f.useCase(time.Now()), time.Now).Promote(ctx, promotion(routeID, 1, "editora"))
		promoted <- err
	}()
	waitForAdvisoryWaiters(t, f.pool, 1)
	close(barrier.release)

	if err := <-staged; err != nil {
		t.Fatalf("staging with a promotion queued: %v", err)
	}
	if err := <-promoted; err != nil {
		t.Fatalf("promotion queued behind staging: %v", err)
	}
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
}
