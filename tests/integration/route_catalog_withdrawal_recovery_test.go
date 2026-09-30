//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/google/uuid"
)

// withdrawalRecoveryRegistry injects a failure after a real deactivation and
// records which references each invocation attempts.
type withdrawalRecoveryRegistry struct {
	staging.Registry
	calls           []string
	afterDeactivate func() error
}

func (r *withdrawalRecoveryRegistry) Deactivate(ctx context.Context, capability, reference string) (forecast.TargetReference, error) {
	r.calls = append(r.calls, reference)
	got, err := r.Registry.Deactivate(ctx, capability, reference)
	if err == nil && r.afterDeactivate != nil {
		after := r.afterDeactivate
		r.afterDeactivate = nil
		err = after()
	}
	return got, err
}

func TestRouteCatalogWithdrawal_RecoversPostCommitFailures(t *testing.T) {
	for slot, mode := range []string{"lost deactivation acknowledgement", "outcome write failure", "cancelled after deactivation"} {
		t.Run(mode, func(t *testing.T) { proveWithdrawalRecovery(t, 11+slot, mode) })
	}
}

func proveWithdrawalRecovery(t *testing.T, slot int, mode string) {
	t.Helper()
	f := newStagingFixture(t)
	routeID := f.importApprovedWithdrawalTrack(t, slot)
	first := f.publishFirst(t, routeID)
	deriveApprovedRevision2(t, f, routeID)
	f.stage(t, routeID, 2)
	at := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	registry := &withdrawalRecoveryRegistry{Registry: f.registry}
	removeFault := configureWithdrawalRecoveryFault(t, f, routeID, mode, registry, cancel)
	clock := func() time.Time { return at }
	uc := publication.NewUseCase(f.store, staging.NewUseCase(f.store, registry, clock), clock)

	got, err := uc.Withdraw(ctx, withdrawal(routeID, 1))
	if !errors.Is(err, publication.ErrRetirementPending) || got.Retired || got.Decision.ID == 0 {
		t.Fatalf("Withdraw = %+v, %v; want a confirmed withdrawal pending retirement", got, err)
	}
	removeFault()
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 1, Withdrawn: true})
	assertOriginalWithdrawal(t, f.pool, routeID, at)
	// The first effect happened, even though its outcome could not be saved.
	if refs := registryReferences(t, f.pool, first.Targets[0].SourceReference); len(refs) != 1 || refs[0].active {
		t.Fatalf("first reference = %+v, want the real deactivation committed", refs)
	}
	assertWithdrawalRecoveryRetry(t, f, routeID, registry, uc, got, mode)
}

func configureWithdrawalRecoveryFault(t *testing.T, f stagingFixture, routeID uuid.UUID, mode string, registry *withdrawalRecoveryRegistry, cancel context.CancelFunc) func() {
	t.Helper()
	switch mode {
	case "lost deactivation acknowledgement":
		registry.afterDeactivate = func() error { return errors.New("injected lost deactivation acknowledgement") }
	case "outcome write failure":
		return failWithdrawalOutcomeWrites(t, f, routeID)
	case "cancelled after deactivation":
		registry.afterDeactivate = func() error { cancel(); return nil }
	}
	return func() {}
}

func assertWithdrawalRecoveryRetry(t *testing.T, f stagingFixture, routeID uuid.UUID, registry *withdrawalRecoveryRegistry, uc *publication.UseCase, original publication.WithdrawResult, mode string) {
	t.Helper()
	wantOutcomes := []string{"", "deactivated", "deactivated"}
	wantRetry := []string{staging.SourceReference(routeID, 1, 0)}
	if mode != "lost deactivation acknowledgement" {
		wantOutcomes = []string{"", "", ""}
		wantRetry = append(wantRetry, staging.SourceReference(routeID, 1, 1), staging.SourceReference(routeID, 1, 2))
	}
	pending := stagingClosure{status: "ready", retirement: "pending", outcomes: wantOutcomes}
	if mode != "cancelled after deactivation" {
		pending.attempts = 1
	}
	assertStagingClosure(t, f.pool, routeID, 1, pending)
	registry.calls = nil
	repeated, err := uc.Withdraw(t.Context(), publication.WithdrawInput{RouteID: routeID, RevisionNumber: 1, Actor: "revisor", Reason: "otro motivo"})
	if err != nil || !repeated.Retired || repeated.Decision != original.Decision || !slices.Equal(registry.calls, wantRetry) {
		t.Fatalf("retry = %+v, %v, references %v; want original decision and pending references %v", repeated, err, registry.calls, wantRetry)
	}
	assertKeysInactive(t, f.pool, routeID, 1, 3)
	assertKeysRegistered(t, f.pool, routeID, 2, 3)
	assertOriginalWithdrawal(t, f.pool, routeID, original.Decision.DecidedAt)
	registry.calls = nil
	if _, err := uc.Withdraw(t.Context(), withdrawal(routeID, 1)); err != nil || len(registry.calls) != 0 {
		t.Fatalf("completed repeat = %v, calls %v", err, registry.calls)
	}
}

// failWithdrawalOutcomeWrites rejects only this route's retirement writes.
func failWithdrawalOutcomeWrites(t *testing.T, f stagingFixture, routeID uuid.UUID) func() {
	t.Helper()
	name := "withdrawal_outcome_" + fmt.Sprintf("%x", routeID[:])
	mustExec(t, f.pool, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
 IF EXISTS (SELECT 1 FROM route_revisions WHERE id = NEW.route_revision_id AND route_id = '%s'::uuid) THEN
 RAISE EXCEPTION 'injected retirement outcome failure';
 END IF;
 RETURN NEW;
 END $$`, name, routeID))
	mustExec(t, f.pool, fmt.Sprintf(`CREATE TRIGGER %s BEFORE UPDATE ON route_target_references
 FOR EACH ROW EXECUTE FUNCTION %s()`, name, name))
	var once sync.Once
	remove := func() {
		once.Do(func() {
			mustExec(t, f.pool, fmt.Sprintf("DROP TRIGGER IF EXISTS %s ON route_target_references", name))
			mustExec(t, f.pool, fmt.Sprintf("DROP FUNCTION IF EXISTS %s()", name))
		})
	}
	t.Cleanup(remove)
	return remove
}
