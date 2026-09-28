//go:build integration

package integration_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

func cancelRevision(routeID uuid.UUID, number int) staging.CancelInput {
	return staging.CancelInput{RouteID: routeID, RevisionNumber: number, Actor: "editora", Reason: "O titular retirou o permiso."}
}

// stagingClosure is the durable closure and retirement state of one revision.
type stagingClosure struct {
	status, kind, retirement, actor string
	attempts                        int
	outcomes                        []string
}

func assertStagingClosure(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, number int, want stagingClosure) {
	t.Helper()
	got := readStagingClosure(t, pool, routeID, number)
	if got.status != want.status || got.kind != want.kind || got.retirement != want.retirement ||
		got.actor != want.actor || got.attempts != want.attempts || !slices.Equal(got.outcomes, want.outcomes) {
		t.Fatalf("closure = %+v, want %+v", got, want)
	}
}

func readStagingClosure(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, number int) stagingClosure {
	t.Helper()
	ctx := context.Background()
	var c stagingClosure
	var revisionID int64
	err := pool.QueryRow(ctx, `
		SELECT s.route_revision_id, s.status, COALESCE(s.closure_kind, ''), COALESCE(s.retirement_status, ''),
		       COALESCE(s.cancelled_by, ''), s.retirement_attempts
		FROM route_target_stagings s JOIN route_revisions r ON r.id = s.route_revision_id
		WHERE r.route_id = $1 AND r.revision_number = $2`, routeID, number).
		Scan(&revisionID, &c.status, &c.kind, &c.retirement, &c.actor, &c.attempts)
	if err != nil {
		t.Fatalf("read staging closure: %v", err)
	}
	rows, err := pool.Query(ctx, `
		SELECT COALESCE(retirement_outcome, '') FROM route_target_references
		WHERE route_revision_id = $1 ORDER BY ordinal`, revisionID)
	if err != nil {
		t.Fatalf("read retirement outcomes: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var outcome string
		if err := rows.Scan(&outcome); err != nil {
			t.Fatalf("scan retirement outcome: %v", err)
		}
		c.outcomes = append(c.outcomes, outcome)
	}
	return c
}

func assertKeysInactive(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, number, points int) {
	t.Helper()
	for i := 0; i < points; i++ {
		for _, ref := range registryReferences(t, pool, staging.SourceReference(routeID, number, i)) {
			if ref.active {
				t.Errorf("revision %d point %d is still active", number, i)
			}
		}
	}
}

func TestRouteCatalogStaging_CancellationBeforeStagingClosesPublication(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApproved(t, 25)
	uc := f.useCase(time.Now())

	result, err := uc.Cancel(context.Background(), cancelRevision(routeID, 1))
	if err != nil || !result.Retired || result.Closure.Kind != staging.ClosureCancelled {
		t.Fatalf("cancel = %+v, %v", result, err)
	}

	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{
		status: "closed", kind: "cancelled", retirement: "retired", actor: "editora", attempts: 1,
	})
	if _, err := uc.Stage(context.Background(), staging.StageInput{RouteID: routeID, RevisionNumber: 1}); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("stage after cancellation: %v, want ErrClosed", err)
	}
	if refs := registryReferences(t, f.pool, staging.SourceReference(routeID, 1, 0)); len(refs) != 0 {
		t.Fatalf("cancelled revision registered %+v", refs)
	}
	assertNoPublicRevision(t, f.pool, routeID)
}

// faultingRegistry fails the first Deactivate of one key, modelling a
// registry outage in the middle of a retirement.
type faultingRegistry struct {
	staging.Registry
	failKey string
	once    sync.Once
}

func (r *faultingRegistry) Deactivate(ctx context.Context, capability, reference string) (forecast.TargetReference, error) {
	failed := false
	if reference == r.failKey {
		r.once.Do(func() { failed = true })
	}
	if failed {
		return forecast.TargetReference{}, errors.New("injected deactivation failure")
	}
	return r.Registry.Deactivate(ctx, capability, reference)
}

func TestRouteCatalogStaging_CancellationOfIncompleteStagingRetriesRetirement(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 26)
	now := time.Now()
	// Point 0 is confirmed, point 1's registration is uncertain, point 2 was never attempted.
	faulted := staging.NewUseCase(faultingStagingStore{Store: f.store, failOrdinal: 1}, f.registry, func() time.Time { return now })
	if _, err := faulted.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 1}); !errors.Is(err, staging.ErrStorageFailure) {
		t.Fatalf("seed incomplete staging: %v", err)
	}
	outage := &faultingRegistry{Registry: f.registry, failKey: staging.SourceReference(routeID, 1, 0)}

	_, err := staging.NewUseCase(f.store, outage, func() time.Time { return now }).Cancel(ctx, cancelRevision(routeID, 1))

	if !errors.Is(err, staging.ErrRetirementPending) {
		t.Fatalf("cancel during outage: %v, want ErrRetirementPending", err)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{
		status: "closed", kind: "cancelled", retirement: "pending", actor: "editora", attempts: 1,
		outcomes: []string{"", "deactivated", "never_registered"},
	})

	result, err := f.useCase(now).Cancel(ctx, cancelRevision(routeID, 1))
	if err != nil || !result.Retired {
		t.Fatalf("retried cancel = %+v, %v", result, err)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{
		status: "closed", kind: "cancelled", retirement: "retired", actor: "editora", attempts: 2,
		outcomes: []string{"deactivated", "deactivated", "never_registered"},
	})
	assertKeysInactive(t, f.pool, routeID, 1, 3)
}

func TestRouteCatalogStaging_CancellationOfReplacementKeepsPublishedRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 27)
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
	// A new draft derived from revision 2 does not cancel it.
	if _, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: routeID, RevisionNumber: 2, ShortDescriptionGL: drafts.Set("Outro texto.")}); err != nil {
		t.Fatalf("derive revision 3: %v", err)
	}
	if _, err := uc.Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 2}); err != nil {
		t.Fatalf("stage revision 2 after a newer draft: %v", err)
	}

	if _, err := uc.Cancel(ctx, cancelRevision(routeID, 2)); err != nil {
		t.Fatalf("cancel revision 2: %v", err)
	}

	assertKeysInactive(t, f.pool, routeID, 2, 3)
	assertRegisteredOnce(t, f.pool, published.Targets)
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
	if _, err := uc.Cancel(ctx, cancelRevision(routeID, 1)); !errors.Is(err, staging.ErrPublished) {
		t.Fatalf("cancel the published revision: %v, want ErrPublished", err)
	}
}
