//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// stageSynced prepares revision number of a synced route without publishing it.
func (f stagingFixture) stageSynced(t *testing.T, routeID uuid.UUID, number int) {
	t.Helper()
	in := staging.StageInput{RouteID: routeID, RevisionNumber: number, Origin: routecatalog.OriginSynced}
	if _, err := f.useCase(reviewTime).Stage(context.Background(), in); err != nil {
		t.Fatalf("stage synced revision %d: %v", number, err)
	}
}

func syncedPromotion(routeID uuid.UUID, number int, observed publication.RouteState) publication.PromoteInput {
	return publication.PromoteInput{
		RouteID: routeID, RevisionNumber: number, Actor: "sync:xunta",
		Origin: routecatalog.OriginSynced, Observed: observed,
	}
}

// assertRouteState reads the stored state, which Observe refuses to report for
// a blocked route.
func assertRouteState(t *testing.T, f stagingFixture, routeID uuid.UUID, want publication.RouteState) {
	t.Helper()
	matching := f.countRows(t, `
		SELECT count(*) FROM routes ro JOIN route_revisions r ON r.id = ro.current_public_revision_id
		WHERE ro.id = $1 AND r.revision_number = $2 AND (ro.withdrawn_at IS NOT NULL) = $3`,
		routeID, want.PublicRevision, want.Withdrawn)
	if matching != 1 {
		t.Fatalf("route state is not %+v", want)
	}
}

// assertBlocks proves that the route has want blocks, all of them active and
// tied to the withdrawal of its public revision.
func assertBlocks(t *testing.T, f stagingFixture, routeID uuid.UUID, want int) {
	t.Helper()
	active := f.countRows(t, `
		SELECT count(*) FROM route_sync_blocks b
		JOIN routes ro ON ro.id = b.route_id AND ro.current_public_revision_id = b.route_revision_id
		WHERE b.route_id = $1 AND b.lifted_at IS NULL`, routeID)
	if all := f.countRows(t, `SELECT count(*) FROM route_sync_blocks WHERE route_id = $1`, routeID); all != want || active != want {
		t.Fatalf("blocks = %d, %d of them active, want %d", all, active, want)
	}
}

func TestRouteCatalogSyncBlock_AManualWithdrawalBlocksAPreparedRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	public := f.admitPublished(t, record)
	pending := f.admit(t, syncedChange(record, "ef"))
	f.stageSynced(t, public.RouteID, 2)

	withdrawn, err := f.publisher(reviewTime).Withdraw(ctx, withdrawal(public.RouteID, 1))
	if err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	again := publication.WithdrawInput{RouteID: public.RouteID, RevisionNumber: 1, Actor: "revisor", Reason: "otro motivo"}
	repeated, err := f.publisher(reviewTime.Add(time.Hour)).Withdraw(ctx, again)
	if err != nil || repeated.Decision != withdrawn.Decision {
		t.Fatalf("repeat = %+v, %v, want decision %+v", repeated, err, withdrawn.Decision)
	}
	assertBlocks(t, f, public.RouteID, 1)

	if _, err := f.synced(nil).Publish(ctx, pending); !errors.Is(err, publication.ErrSyncBlocked) {
		t.Fatalf("publish a prepared revision: %v, want ErrSyncBlocked", err)
	}
	hidden := publication.RouteState{PublicRevision: 1, Withdrawn: true}
	for number, observed := range map[int]publication.RouteState{1: hidden, 2: {PublicRevision: 1}} {
		if _, err := f.publisher(reviewTime).Promote(ctx, syncedPromotion(public.RouteID, number, observed)); !errors.Is(err, publication.ErrSyncBlocked) {
			t.Fatalf("promote revision %d: %v, want ErrSyncBlocked", number, err)
		}
	}
	assertRouteState(t, f, public.RouteID, hidden)
	assertOriginalWithdrawal(t, f.pool, public.RouteID, reviewTime)
	if decisions := publicationDecisions(t, f.pool, public.RouteID); len(decisions) != 1 {
		t.Fatalf("publication decisions = %+v, want only the first", decisions)
	}
	assertKeysInactive(t, f.pool, public.RouteID, 1, 3)
	assertKeysRegistered(t, f.pool, public.RouteID, 2, 3)

	f.admitPublished(t, syncedRecord(7))
}

func TestRouteCatalogSyncBlock_ABlockedPublicationStagesNothing(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	public := f.admitPublished(t, record)
	pending := f.admit(t, syncedChange(record, "ef"))
	if _, err := f.publisher(reviewTime).Withdraw(ctx, withdrawal(public.RouteID, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}

	if _, err := f.synced(nil).Publish(ctx, pending); !errors.Is(err, publication.ErrSyncBlocked) {
		t.Fatalf("publish an unstaged revision: %v, want ErrSyncBlocked", err)
	}
	if n := f.countRows(t, `
		SELECT count(*) FROM route_target_stagings s JOIN route_revisions r ON r.id = s.route_revision_id
		WHERE s.route_id = $1 AND r.revision_number = 2`, public.RouteID); n != 0 {
		t.Fatalf("a blocked publication left %d stagings", n)
	}
	if refs := registryReferences(t, f.pool, staging.SourceReference(public.RouteID, 2, 0)); len(refs) != 0 {
		t.Fatalf("a blocked publication registered %+v", refs)
	}
}

func TestRouteCatalogSyncBlock_AManualRouteIsNotBlocked(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApprovedWithdrawalTrack(t, 1)
	f.publishFirst(t, routeID)
	if _, err := f.publisher(time.Now()).Withdraw(context.Background(), withdrawal(routeID, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	assertBlocks(t, f, routeID, 0)
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 1, Withdrawn: true})
}

func TestRouteCatalogSyncBlock_AFailedBlockKeepsThePublication(t *testing.T) {
	f := newStagingFixture(t)
	public := f.admitPublished(t, syncedRecord(6))
	remove := failStatementFor(t, f.pool, "INSERT", "route_sync_blocks", "route_id", public.RouteID)
	_, err := f.publisher(reviewTime).Withdraw(context.Background(), withdrawal(public.RouteID, 1))
	remove()

	if !errors.Is(err, publication.ErrStorageFailure) || strings.Contains(err.Error(), "injected") {
		t.Fatalf("withdraw with a failing block: %v, want a safe ErrStorageFailure", err)
	}
	assertRouteState(t, f, public.RouteID, publication.RouteState{PublicRevision: 1})
	if rows := withdrawalRows(t, f.pool, public.RouteID); len(rows) != 0 {
		t.Fatalf("withdrawals = %+v, want none", rows)
	}
	assertBlocks(t, f, public.RouteID, 0)
	assertKeysRegistered(t, f.pool, public.RouteID, 1, 3)
}

// A lifted block still refuses every revision that existed when it was lifted.
func TestRouteCatalogSyncBlock_OnlyALaterRevisionPublishesAfterALift(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	public := f.admitPublished(t, record)
	f.admit(t, syncedChange(record, "ef"))
	f.stageSynced(t, public.RouteID, 2)
	if _, err := f.publisher(reviewTime).Withdraw(ctx, withdrawal(public.RouteID, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	mustExec(t, f.pool, `
		UPDATE route_sync_blocks SET lifted_at = now(), lifted_by = 'editora', lift_reason = 'motivo', lifted_through_revision = 2
		WHERE route_id = '`+public.RouteID.String()+`'`)

	hidden := publication.RouteState{PublicRevision: 1, Withdrawn: true}
	if _, err := f.publisher(reviewTime).Promote(ctx, syncedPromotion(public.RouteID, 2, hidden)); !errors.Is(err, publication.ErrSyncBlocked) {
		t.Fatalf("promote a revision from before the lift: %v, want ErrSyncBlocked", err)
	}
	assertRouteState(t, f, public.RouteID, hidden)

	later := syncedroute.NewRevision{
		RouteID: public.RouteID, Number: 3, Record: syncedChange(record, "12"), Actor: "sync:xunta", DecidedAt: reviewTime,
	}
	if err := f.store.AdmitRevision(ctx, later, func(syncedroute.Assessment) error { return nil }); err != nil {
		t.Fatalf("admit a revision after the lift: %v", err)
	}
	restored := syncedroute.Admission{Provider: syncedroute.ProviderXunta, RouteID: public.RouteID, RevisionNumber: 3}
	if _, err := f.synced(nil).Publish(ctx, restored); err != nil {
		t.Fatalf("publish a revision from after the lift: %v", err)
	}
	assertRouteState(t, f, public.RouteID, publication.RouteState{PublicRevision: 3})
}

// heldStore keeps the first transaction open after its writes until released.
type heldStore struct {
	publication.Store
	written, release chan struct{}
}

func (s heldStore) WithPromotion(ctx context.Context, routeID uuid.UUID, number int, fn func(context.Context, publication.Session) error) error {
	return s.Store.WithPromotion(ctx, routeID, number, func(ctx context.Context, session publication.Session) error {
		err := fn(ctx, session)
		close(s.written)
		<-s.release
		return err
	})
}

func TestRouteCatalogSyncBlock_WithdrawalRacingPublication(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name            string
		withdrawalFirst bool
		want            publication.RouteState
		blocks          int
	}{
		{"withdrawal first", true, publication.RouteState{PublicRevision: 1, Withdrawn: true}, 1},
		{"publication first", false, publication.RouteState{PublicRevision: 2}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStagingFixture(t)
			record := syncedRecord(6)
			public := f.admitPublished(t, record)
			f.admit(t, syncedChange(record, "ef"))
			f.stageSynced(t, public.RouteID, 2)
			held := heldStore{f.store, make(chan struct{}), make(chan struct{})}
			publisher := func(store publication.Store) *publication.UseCase {
				return publication.NewUseCase(store, f.useCase(reviewTime), func() time.Time { return reviewTime })
			}
			withdraw := func(store publication.Store) error {
				_, err := publisher(store).Withdraw(ctx, withdrawal(public.RouteID, 1))
				return err
			}
			promote := func(store publication.Store) error {
				_, err := publisher(store).Promote(ctx, syncedPromotion(public.RouteID, 2, publication.RouteState{PublicRevision: 1}))
				return err
			}
			first, second, refusal := withdraw, promote, publication.ErrSyncBlocked
			if !tc.withdrawalFirst {
				first, second, refusal = promote, withdraw, publication.ErrConflict
			}
			release := sync.OnceFunc(func() { close(held.release) })
			t.Cleanup(release) // Before the route cleanup, which needs its lock.
			firstErr, secondErr := make(chan error, 1), make(chan error, 1)
			go func() { firstErr <- first(held) }()
			<-held.written
			go func() { secondErr <- second(f.store) }()
			waitForQueuedPromotion(t, f)
			release()

			if err := <-firstErr; err != nil {
				t.Fatalf("first: %v", err)
			}
			if err := <-secondErr; !errors.Is(err, refusal) {
				t.Fatalf("second: %v, want %v", err, refusal)
			}
			assertRouteState(t, f, public.RouteID, tc.want)
			assertBlocks(t, f, public.RouteID, tc.blocks)
		})
	}
}

// waitForQueuedPromotion returns once a promotion or withdrawal waits for the
// route row lock.
func waitForQueuedPromotion(t *testing.T, f stagingFixture) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if f.countRows(t, `
			SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%LockPromotionRoute%'`) > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the second operation never waited for the route lock")
}
