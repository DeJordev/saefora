//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

func TestRouteCatalogReconcile_PreCommitExpiryFailureDoesNotStarveOtherCategories(t *testing.T) {
	f := newStagingFixture(t)
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	failing := f.publishExpiring(t, 27, expires)
	healthy := f.publishExpiring(t, 28, expires.Add(time.Minute))
	released := f.importApprovedExpiryTrack(t, 29)
	f.publishFirst(t, released)
	at := expires.Add(time.Hour)
	if _, err := f.outageWithdrawer(at, staging.SourceReference(released, 1, 0)).Withdraw(context.Background(), withdrawal(released, 1)); !errors.Is(err, publication.ErrRetirementPending) {
		t.Fatalf("seed pending withdrawal: %v", err)
	}
	remove := failStatementFor(t, f.pool, "INSERT", "route_permission_expiries", "route_id", failing)
	defer remove()
	// The same instant on every pass also exercises tie-breaking between attempts.
	for pass := 0; pass < 5; pass++ {
		report, err := f.reconciler(at, f.registry).Run(context.Background(), 1)
		if err != nil || len(report.Outcomes) > 1 {
			t.Fatalf("pass %d: %+v %v", pass, report, err)
		}
	}
	if len(expiryRows(t, f.pool, healthy)) != 1 || readStagingClosure(t, f.pool, released, 1).retirement != "retired" {
		t.Fatal("persistent pre-commit expiry failure starved a healthy expiry or pending withdrawal")
	}
	if len(expiryRows(t, f.pool, failing)) != 0 {
		t.Fatal("failing expiry committed unexpectedly")
	}
	assertKeysRegistered(t, f.pool, failing, 1, 3)
	assertKeysInactive(t, f.pool, healthy, 1, 3)
	assertKeysInactive(t, f.pool, released, 1, 3)
	assertOriginalWithdrawal(t, f.pool, released, at)
}

func TestRouteCatalogReconcile_PrivateClosureFailureDoesNotStarveOtherCategories(t *testing.T) {
	f := newStagingFixture(t)
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	failing := f.importExpiringWithdrawalTrack(t, 30, expires)
	f.stage(t, failing, 1)
	healthy := f.publishExpiring(t, 31, expires)
	released := f.importApprovedExpiryTrack(t, 32)
	f.publishFirst(t, released)
	at := expires.Add(time.Hour)
	if _, err := f.outageWithdrawer(at, staging.SourceReference(released, 1, 0)).Withdraw(context.Background(), withdrawal(released, 1)); !errors.Is(err, publication.ErrRetirementPending) {
		t.Fatalf("seed pending: %v", err)
	}
	remove := failStatementFor(t, f.pool, "UPDATE", "route_target_stagings", "route_id", failing)
	defer remove()
	for pass := 0; pass < 5; pass++ {
		report, err := f.reconciler(at, f.registry).Run(context.Background(), 1)
		if err != nil || len(report.Outcomes) > 1 {
			t.Fatalf("pass=%d report=%+v error=%v", pass, report, err)
		}
	}
	if len(expiryRows(t, f.pool, healthy)) != 1 || readStagingClosure(t, f.pool, released, 1).retirement != "retired" {
		t.Fatal("private closure failure starved other categories")
	}
	if readStagingClosure(t, f.pool, failing, 1).status != "ready" {
		t.Fatal("failed private closure changed state")
	}
	assertKeysRegistered(t, f.pool, failing, 1, 3)
	assertKeysInactive(t, f.pool, healthy, 1, 3)
	assertKeysInactive(t, f.pool, released, 1, 3)
}
