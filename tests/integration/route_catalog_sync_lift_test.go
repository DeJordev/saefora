//go:build integration

package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

func TestRouteCatalogSyncLiftPreservesWithdrawal(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	public := f.admitPublished(t, record)
	f.admit(t, syncedChange(record, "ef"))
	f.stageSynced(t, public.RouteID, 2)
	uc := f.publisher(reviewTime)
	in := publication.LiftSyncBlockInput{RouteID: public.RouteID, RevisionNumber: 1, Actor: "editor", Reason: "verified"}

	assertMissingLift(t, uc, in)
	if _, err := uc.Withdraw(ctx, withdrawal(public.RouteID, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	wrong := in
	wrong.RevisionNumber = 2
	assertMissingLift(t, uc, wrong)
	assertBlocks(t, f, public.RouteID, 1)

	lift, err := uc.LiftSyncBlock(ctx, in)
	want := publication.LiftSyncBlockResult{
		RouteID: in.RouteID, RevisionNumber: 1, Actor: in.Actor,
		LiftedAt: reviewTime.UTC(), ThroughRevision: 2,
	}
	normalized := lift
	normalized.LiftedAt = lift.LiftedAt.UTC()
	if err != nil || normalized != want {
		t.Fatalf("lift = %+v, %v, want %+v", lift, err, want)
	}
	assertMissingLift(t, uc, wrong)
	checkLiftPreservesWithdrawal(t, f, in)
	publishAfterLift(t, f, record, in)

	in.Actor, in.Reason = "second editor", "different reason"
	repeat, err := f.publisher(reviewTime.Add(time.Hour)).LiftSyncBlock(ctx, in)
	if err != nil || repeat != lift {
		t.Fatalf("repeat after a later publication = %+v, %v, want %+v", repeat, err, lift)
	}
	if n := f.countRows(t, `SELECT count(*) FROM route_sync_blocks WHERE route_id = $1 AND lift_reason = 'verified'`, in.RouteID); n != 1 {
		t.Fatalf("original audit reasons = %d, want 1", n)
	}
}

// A lift names one route: neither its first run nor its replay reads, lifts or
// counts the revisions of another route.
func TestRouteCatalogSyncLiftLeavesOtherRoutesBlocked(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(6)
	first := f.admitPublished(t, record)
	f.admit(t, syncedChange(record, "ef"))
	second := f.admitPublished(t, syncedRecord(7))
	uc := f.publisher(reviewTime)
	lift := func(in publication.LiftSyncBlockInput, through int) {
		t.Helper()
		got, err := uc.LiftSyncBlock(ctx, in)
		if err != nil || got.RouteID != in.RouteID || got.ThroughRevision != through {
			t.Fatalf("lift = %+v, %v, want watermark %d of %s", got, err, through, in.RouteID)
		}
	}
	firstIn := publication.LiftSyncBlockInput{RouteID: first.RouteID, RevisionNumber: 1, Actor: "editor", Reason: "verified"}
	secondIn := firstIn
	secondIn.RouteID = second.RouteID

	if _, err := uc.Withdraw(ctx, withdrawal(first.RouteID, 1)); err != nil {
		t.Fatalf("withdraw the first route: %v", err)
	}
	lift(firstIn, 2)
	assertMissingLift(t, uc, secondIn)

	if _, err := uc.Withdraw(ctx, withdrawal(second.RouteID, 1)); err != nil {
		t.Fatalf("withdraw the second route: %v", err)
	}
	lift(firstIn, 2)
	assertBlocks(t, f, second.RouteID, 1)
	lift(secondIn, 1)
}

func assertMissingLift(t *testing.T, uc *publication.UseCase, in publication.LiftSyncBlockInput) {
	t.Helper()
	if _, err := uc.LiftSyncBlock(context.Background(), in); !errors.Is(err, publication.ErrNoSyncBlock) {
		t.Fatalf("lift revision %d: %v, want ErrNoSyncBlock", in.RevisionNumber, err)
	}
}

func checkLiftPreservesWithdrawal(t *testing.T, f stagingFixture, in publication.LiftSyncBlockInput) {
	t.Helper()
	hidden := publication.RouteState{PublicRevision: 1, Withdrawn: true}
	assertRouteState(t, f, in.RouteID, hidden)
	f.assertObserved(t, in.RouteID, hidden)
	assertOriginalWithdrawal(t, f.pool, in.RouteID, reviewTime)
	assertKeysInactive(t, f.pool, in.RouteID, 1, 3)
	if decisions := publicationDecisions(t, f.pool, in.RouteID); len(decisions) != 1 {
		t.Fatalf("lift left %d publication decisions, want 1", len(decisions))
	}
	if _, err := f.publisher(reviewTime).Promote(context.Background(), syncedPromotion(in.RouteID, 2, hidden)); !errors.Is(err, publication.ErrSyncBlocked) {
		t.Fatalf("promote revision admitted before lift: %v, want ErrSyncBlocked", err)
	}
}

func publishAfterLift(t *testing.T, f stagingFixture, record syncedroute.Record, in publication.LiftSyncBlockInput) {
	t.Helper()
	ctx := context.Background()
	later := syncedroute.NewRevision{
		RouteID: in.RouteID, Number: 3, Record: syncedChange(record, "12"), Actor: "sync:xunta", DecidedAt: reviewTime,
	}
	if err := f.store.AdmitRevision(ctx, later, func(syncedroute.Assessment) error { return nil }); err != nil {
		t.Fatalf("admit a revision after lift: %v", err)
	}
	restored := syncedroute.Admission{Provider: syncedroute.ProviderXunta, RouteID: in.RouteID, RevisionNumber: 3}
	if _, err := f.synced(nil).Publish(ctx, restored); err != nil {
		t.Fatalf("publish a revision after lift: %v", err)
	}
	assertRouteState(t, f, in.RouteID, publication.RouteState{PublicRevision: 3})
}

func TestRouteCatalogSyncLiftIncludesAConcurrentAdmissionThatCommitsFirst(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	public := f.admitPublished(t, record)
	uc := f.publisher(reviewTime)
	if _, err := uc.Withdraw(context.Background(), withdrawal(public.RouteID, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	in := publication.LiftSyncBlockInput{RouteID: public.RouteID, RevisionNumber: 1, Actor: "editor", Reason: "verified"}
	rev := syncedroute.NewRevision{
		RouteID: public.RouteID, Number: 2, Record: syncedChange(record, "ef"), Actor: "sync:xunta", DecidedAt: reviewTime,
	}
	assertLiftWaitsForAdmission(t, f, uc, in, rev)
}

func assertLiftWaitsForAdmission(t *testing.T, f stagingFixture, uc *publication.UseCase, in publication.LiftSyncBlockInput, rev syncedroute.NewRevision) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	var workers sync.WaitGroup
	defer workers.Wait()
	defer cancel()
	inserted, release := make(chan struct{}), make(chan struct{})
	admitted := make(chan error, 1)
	workers.Go(func() {
		admitted <- f.store.AdmitRevision(ctx, rev, func(syncedroute.Assessment) error {
			close(inserted)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	})
	select {
	case <-inserted:
	case err := <-admitted:
		t.Fatalf("admission ended early: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var lift publication.LiftSyncBlockResult
	lifted := make(chan error, 1)
	workers.Go(func() {
		var err error
		lift, err = uc.LiftSyncBlock(ctx, in)
		lifted <- err
	})
	waitForQueuedPromotion(t, f)
	close(release)
	if err := <-admitted; err != nil {
		t.Fatalf("admit: %v", err)
	}
	if err := <-lifted; err != nil || lift.ThroughRevision != rev.Number {
		t.Fatalf("lift = %+v, %v, want watermark %d", lift, err, rev.Number)
	}
}
