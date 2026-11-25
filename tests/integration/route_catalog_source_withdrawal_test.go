//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

func TestRouteCatalogSourceWithdrawalRequiresAFreshRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	first := f.admitPublished(t, record)
	pending := f.admit(t, syncedChange(record, "ef"))
	f.stageSynced(t, first.RouteID, pending.RevisionNumber)

	uc := f.publisher(reviewTime)
	in := publication.WithdrawInput{RouteID: first.RouteID, RevisionNumber: 1, Actor: "sync:xunta", Reason: "verified absence"}
	got, err := uc.WithdrawSource(ctx, in)
	if err != nil || !got.Retired || got.Decision.Actor != in.Actor {
		t.Fatalf("WithdrawSource = %+v, %v", got, err)
	}
	in.Reason = "another complete capture"
	if repeated, err := uc.WithdrawSource(ctx, in); err != nil || repeated != got {
		t.Fatalf("repeated withdrawal = %+v, %v, want %+v", repeated, err, got)
	}
	if _, err := uc.Withdraw(ctx, withdrawal(first.RouteID, 1)); !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("manual withdrawal after the source withdrawal = %v, want ErrWrongState", err)
	}
	assertBlocks(t, f, first.RouteID, 0)
	hidden := publication.RouteState{PublicRevision: 1, Withdrawn: true}
	assertRouteState(t, f, first.RouteID, hidden)
	if _, err := uc.Promote(ctx, syncedPromotion(first.RouteID, 2, hidden)); !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("promote pre-withdrawal revision = %v, want ErrWrongState", err)
	}
	assertRouteState(t, f, first.RouteID, hidden)

	late := syncedroute.NewRevision{RouteID: first.RouteID, Number: 3, Record: record, Actor: in.Actor, DecidedAt: reviewTime}
	if err := f.store.AdmitRevision(ctx, late, func(syncedroute.Assessment) error { return nil }); !errors.Is(err, publication.ErrConflict) {
		t.Fatalf("commit admission observed before withdrawal = %v, want ErrConflict", err)
	}
	assertSyncedRevisions(t, f, first.RouteID, 2)

	restored := assertReadmitted(t, f, record, first.RouteID, 3, 3)
	assertReadmitted(t, f, record, first.RouteID, 3, 3)
	assertRouteState(t, f, first.RouteID, hidden)
	if _, err := f.synced(nil).Publish(ctx, restored); err != nil {
		t.Fatalf("publish freshly validated identical record: %v", err)
	}
	assertRouteState(t, f, first.RouteID, publication.RouteState{PublicRevision: 3})
	assertReadmitted(t, f, syncedChange(record, "12"), first.RouteID, 4, 4)
}

func TestRouteCatalogSourceWithdrawalRevalidatesPendingContent(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	first := f.admitPublished(t, record)
	pendingRecord := syncedChange(record, "ef")
	f.admit(t, pendingRecord)
	in := publication.WithdrawInput{RouteID: first.RouteID, RevisionNumber: 1, Actor: "sync:xunta", Reason: "verified absence"}
	if _, err := f.publisher(reviewTime).WithdrawSource(context.Background(), in); err != nil {
		t.Fatalf("WithdrawSource: %v", err)
	}
	assertReadmitted(t, f, pendingRecord, first.RouteID, 3, 3)
}

// A source withdrawal reaches neither the revisions nor the limit of another
// route.
func TestRouteCatalogSourceWithdrawalLeavesOtherRoutesAlone(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record, otherRecord := syncedRecord(6), syncedRecord(7)
	first := f.admitPublished(t, record)
	f.admit(t, syncedChange(record, "ef"))
	uc := f.publisher(reviewTime)
	withdrawSource := func(routeID uuid.UUID) {
		t.Helper()
		in := publication.WithdrawInput{RouteID: routeID, RevisionNumber: 1, Actor: "sync:xunta", Reason: "verified absence"}
		if _, err := uc.WithdrawSource(ctx, in); err != nil {
			t.Fatalf("WithdrawSource of %s: %v", routeID, err)
		}
	}
	withdrawSource(first.RouteID)

	other := f.admitPublished(t, otherRecord)
	assertRouteState(t, f, other.RouteID, publication.RouteState{PublicRevision: 1})
	withdrawSource(other.RouteID)
	restored := assertReadmitted(t, f, otherRecord, other.RouteID, 2, 2)
	if _, err := f.synced(nil).Publish(ctx, restored); err != nil {
		t.Fatalf("restore the other route: %v", err)
	}
	assertRouteState(t, f, other.RouteID, publication.RouteState{PublicRevision: 2})
}

// The pending revision 2 keeps the admission of revision 3 and the withdrawal
// of revision 1 on different staging locks, so only the route row orders them.
func TestRouteCatalogSourceWithdrawalRacingAdmission(t *testing.T) {
	for name, race := range map[string]func(*testing.T, stagingFixture, publication.WithdrawInput, syncedroute.NewRevision){
		"withdrawal first": assertAdmissionLosesToWithdrawal,
		"admission first":  assertWithdrawalCoversAdmission,
	} {
		t.Run(name, func(t *testing.T) {
			f := newStagingFixture(t)
			record := syncedRecord(6)
			public := f.admitPublished(t, record)
			f.admit(t, syncedChange(record, "ef"))
			race(t, f,
				publication.WithdrawInput{RouteID: public.RouteID, RevisionNumber: 1, Actor: "sync:xunta", Reason: "verified absence"},
				syncedroute.NewRevision{
					RouteID: public.RouteID, Number: 3, Record: syncedChange(record, "12"), Actor: "sync:xunta", DecidedAt: reviewTime,
				})
			assertRouteState(t, f, public.RouteID, publication.RouteState{PublicRevision: 1, Withdrawn: true})
		})
	}
}

func assertAdmissionLosesToWithdrawal(t *testing.T, f stagingFixture, in publication.WithdrawInput, rev syncedroute.NewRevision) {
	t.Helper()
	ctx := context.Background()
	held := heldStore{f.store, make(chan struct{}), make(chan struct{})}
	release := sync.OnceFunc(func() { close(held.release) })
	t.Cleanup(release) // Before the route cleanup, which needs its lock.
	withdrawn, admitted := make(chan error, 1), make(chan error, 1)
	go func() {
		uc := publication.NewUseCase(held, f.useCase(reviewTime), func() time.Time { return reviewTime })
		_, err := uc.WithdrawSource(ctx, in)
		withdrawn <- err
	}()
	<-held.written
	go func() {
		admitted <- f.store.AdmitRevision(ctx, rev, func(syncedroute.Assessment) error { return nil })
	}()
	waitForQueuedPromotion(t, f)
	release()

	if err := <-withdrawn; err != nil {
		t.Fatalf("WithdrawSource: %v", err)
	}
	if err := <-admitted; err == nil {
		t.Fatal("an admission read before the withdrawal was stored after it")
	}
	assertSyncedRevisions(t, f, in.RouteID, 2)
}

func assertWithdrawalCoversAdmission(t *testing.T, f stagingFixture, in publication.WithdrawInput, rev syncedroute.NewRevision) {
	t.Helper()
	ctx := context.Background()
	inserted, proceed := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(proceed) })
	t.Cleanup(release) // Before the route cleanup, which needs its lock.
	withdrawn, admitted := make(chan error, 1), make(chan error, 1)
	go func() {
		admitted <- f.store.AdmitRevision(ctx, rev, func(syncedroute.Assessment) error {
			close(inserted)
			<-proceed
			return nil
		})
	}()
	select {
	case <-inserted:
	case err := <-admitted:
		t.Fatalf("admission ended early: %v", err)
	}
	go func() {
		_, err := f.publisher(reviewTime).WithdrawSource(ctx, in)
		withdrawn <- err
	}()
	waitForQueuedPromotion(t, f)
	release()

	if err := <-admitted; err != nil {
		t.Fatalf("AdmitRevision: %v", err)
	}
	if err := <-withdrawn; err != nil {
		t.Fatalf("WithdrawSource: %v", err)
	}
	hidden := publication.RouteState{PublicRevision: 1, Withdrawn: true}
	if _, err := f.publisher(reviewTime).Promote(ctx, syncedPromotion(in.RouteID, rev.Number, hidden)); !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("promote the revision admitted before the withdrawal = %v, want ErrWrongState", err)
	}
}

func TestRouteCatalogSourceWithdrawalKeepsManualVeto(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	first := f.admitPublished(t, record)
	pendingRecord := syncedChange(record, "ef")
	f.admit(t, pendingRecord)

	uc := f.publisher(reviewTime)
	if _, err := uc.Withdraw(ctx, withdrawal(first.RouteID, 1)); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	in := publication.WithdrawInput{RouteID: first.RouteID, RevisionNumber: 1, Actor: "sync:xunta", Reason: "verified absence"}
	if _, err := uc.WithdrawSource(ctx, in); !errors.Is(err, publication.ErrSyncBlocked) {
		t.Fatalf("source withdrawal after manual withdrawal = %v, want ErrSyncBlocked", err)
	}
	if _, err := f.synced(nil).Admit(ctx, pendingRecord); !errors.Is(err, syncedroute.ErrWithdrawn) {
		t.Fatalf("Admit = %v, want ErrWithdrawn", err)
	}
	assertBlocks(t, f, first.RouteID, 1)
	lift := publication.LiftSyncBlockInput{RouteID: first.RouteID, RevisionNumber: 1, Actor: "editora", Reason: "verified"}
	if _, err := uc.LiftSyncBlock(ctx, lift); err != nil {
		t.Fatalf("LiftSyncBlock: %v", err)
	}
	assertReadmitted(t, f, pendingRecord, first.RouteID, 3, 3)
}

func TestRouteCatalogSourceWithdrawalMigrationGuardsHistory(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "23")

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	fixture := syncedSchemaFixture{synced: uuid.New(), manual: uuid.New(), bare: uuid.New()}
	seedSyncBlockHistory(t, ctx, conn, fixture)
	runGooseCommand(t, dispURL, "up-to", "25")
	runGooseCommand(t, dispURL, "down-to", "24")
	runGooseCommand(t, dispURL, "up-to", "25")

	if _, err := conn.Exec(ctx, `UPDATE route_withdrawal_decisions SET source_withdrawn_through_revision = 3 WHERE route_id = $1`, fixture.synced); err == nil {
		t.Fatal("the migration accepted a source limit for an operator")
	}
	if _, err := conn.Exec(ctx, `UPDATE route_withdrawal_decisions SET actor = 'sync:xunta',
		source_withdrawn_through_revision = 3 WHERE route_id = $1`, fixture.synced); err != nil {
		t.Fatal(err)
	}
	rollback := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "db/migrations", "postgres", dispURL, "down-to", "24")
	rollback.Dir = "../.."
	if out, err := rollback.CombinedOutput(); err == nil || !strings.Contains(string(out), "contains source withdrawal limits") {
		t.Fatalf("rollback with recorded source limits = %v\n%s", err, out)
	}
	assertMigrationVersion(t, ctx, conn, 25)
}
