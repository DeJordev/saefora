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

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

const withdrawalReason = "permiso retirado por la autoria"

// withdrawalTrackGPX returns a five-vertex track of slot inland in Galicia,
// away from the tracks of the other route-catalog integration tests.
func withdrawalTrackGPX(slot int) []byte {
	lat, lon := 42.60+0.02*float64(slot), -8.20
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="withdrawal"><trk><trkseg>`)
	for i := range 5 {
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>%d</ele></trkpt>`, lat+0.0005*float64(i), lon-0.0005*float64(i), 300+10*i)
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	return []byte(b.String())
}

// importApprovedWithdrawalTrack imports withdrawalTrackGPX(slot) and approves
// its revision 1, scheduling cleanup of its forecast references.
func (f stagingFixture) importApprovedWithdrawalTrack(t *testing.T, slot int) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, withdrawalTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

func withdrawal(routeID uuid.UUID, number int) publication.WithdrawInput {
	return publication.WithdrawInput{RouteID: routeID, RevisionNumber: number, Actor: "editora", Reason: withdrawalReason}
}

// outageWithdrawer returns a use case whose registry fails once to deactivate
// the reference with source reference failKey.
func (f stagingFixture) outageWithdrawer(at time.Time, failKey string) *publication.UseCase {
	outage := &faultingRegistry{Registry: f.registry, failKey: failKey}
	return publication.NewUseCase(f.store, staging.NewUseCase(f.store, outage, func() time.Time { return at }), func() time.Time { return at })
}

type withdrawalRow struct {
	revision      int
	actor, reason string
	decidedAt     time.Time
}

func withdrawalRows(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) []withdrawalRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT r.revision_number, w.actor, w.reason, w.decided_at
		FROM route_withdrawal_decisions w JOIN route_revisions r ON r.id = w.route_revision_id
		WHERE w.route_id = $1 ORDER BY w.id`, routeID)
	if err != nil {
		t.Fatalf("read withdrawals: %v", err)
	}
	defer rows.Close()
	var got []withdrawalRow
	for rows.Next() {
		var w withdrawalRow
		if err := rows.Scan(&w.revision, &w.actor, &w.reason, &w.decidedAt); err != nil {
			t.Fatalf("scan withdrawal: %v", err)
		}
		got = append(got, w)
	}
	return got
}

// assertOriginalWithdrawal checks that routeID has exactly one withdrawal, of
// revision 1, with the original actor, reason and instant.
func assertOriginalWithdrawal(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, at time.Time) {
	t.Helper()
	rows := withdrawalRows(t, pool, routeID)
	if len(rows) != 1 || rows[0].revision != 1 || rows[0].actor != "editora" || rows[0].reason != withdrawalReason || !rows[0].decidedAt.Equal(at) {
		t.Fatalf("withdrawals = %+v, want only the original at %v", rows, at)
	}
}

func assertKeysRegistered(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, number, points int) {
	t.Helper()
	for i := range points {
		if refs := registryReferences(t, pool, staging.SourceReference(routeID, number, i)); len(refs) != 1 || !refs[0].active {
			t.Fatalf("revision %d point %d: registry references %+v, want one active", number, i, refs)
		}
	}
}

func TestRouteCatalogWithdrawal_HidesTheRouteAndRetiresOnlyItsRevisionReferences(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApprovedWithdrawalTrack(t, 0)
	first := f.publishFirst(t, routeID)
	// Revision 2 shares revision 1's target revisions and stays private.
	deriveApprovedRevision2(t, f, routeID)
	staged := f.stage(t, routeID, 2)
	at := time.Now().UTC().Truncate(time.Microsecond)

	got, err := f.publisher(at).Withdraw(ctx, withdrawal(routeID, 1))
	if err != nil || !got.Retired || got.RevisionNumber != 1 || got.Decision.Actor != "editora" || !got.Decision.DecidedAt.Equal(at) {
		t.Fatalf("Withdraw = %+v, %v", got, err)
	}

	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 1, Withdrawn: true})
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
	assertOriginalWithdrawal(t, f.pool, routeID, at)
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 || decisions[0].id != first.Decision.ID {
		t.Fatalf("publication decisions = %+v, want only the original", decisions)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
	assertKeysInactive(t, f.pool, routeID, 1, 3)
	// The private staged revision keeps its references, even at shared targets.
	assertStagingClosure(t, f.pool, routeID, 2, stagingClosure{status: "ready", outcomes: []string{"", "", ""}})
	assertRegisteredOnce(t, f.pool, staged)
	if state := f.state(t, routeID, 2); state != "approved" {
		t.Fatalf("revision 2 state = %s, want approved", state)
	}

}

func TestRouteCatalogWithdrawal_OnlyANewRevisionRestoresAWithdrawnRoute(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApprovedWithdrawalTrack(t, 9)
	f.publishFirst(t, routeID)
	deriveApprovedRevision2(t, f, routeID)
	f.stage(t, routeID, 2)
	at := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := f.publisher(at).Withdraw(ctx, withdrawal(routeID, 1)); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}

	// The withdrawn publication cannot be replayed; a new approved revision restores the route.
	if _, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 1, publication.RouteState{PublicRevision: 1, Withdrawn: true})); !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("replay of the withdrawn publication: %v, want ErrWrongState", err)
	}
	restored, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1, Withdrawn: true}))
	if err != nil || restored.Replaced == nil || !restored.Replaced.Retired {
		t.Fatalf("restore = %+v, %v", restored, err)
	}
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 2})

	// An old withdrawal request after the restoration is a conflict and keeps the history.
	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(routeID, 1)); !errors.Is(err, publication.ErrConflict) {
		t.Fatalf("stale withdrawal: %v, want ErrConflict", err)
	}
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 2})
	assertOriginalWithdrawal(t, f.pool, routeID, at)
	assertRegisteredOnce(t, f.pool, restored.Targets)
}

func TestRouteCatalogWithdrawal_RefusesWhatIsNotPublic(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApprovedWithdrawalTrack(t, 1)
	f.stage(t, routeID, 1)

	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(routeID, 1)); !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("withdraw a staged, unpublished revision: %v, want ErrWrongState", err)
	}
	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(routeID, 2)); !errors.Is(err, publication.ErrNotFound) {
		t.Fatalf("withdraw a missing revision: %v, want ErrNotFound", err)
	}
	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(uuid.New(), 1)); !errors.Is(err, publication.ErrNotFound) {
		t.Fatalf("withdraw a missing route: %v, want ErrNotFound", err)
	}
	assertStillPrivate(t, f.pool, routeID)
	if rows := withdrawalRows(t, f.pool, routeID); len(rows) != 0 {
		t.Fatalf("withdrawals = %+v, want none", rows)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", outcomes: []string{"", "", ""}})
}

func TestRouteCatalogWithdrawal_FailedWriteLeavesThePublicationUntouched(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApprovedWithdrawalTrack(t, 2)
	first := f.publishFirst(t, routeID)

	for _, step := range []struct{ name, event, table, column string }{
		{"route hiding", "UPDATE", "routes", "id"},
		{"withdrawal decision", "INSERT", "route_withdrawal_decisions", "route_id"},
		{"release of the staging", "UPDATE", "route_target_stagings", "route_id"},
	} {
		remove := failStatementFor(t, f.pool, step.event, step.table, step.column, routeID)
		_, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(routeID, 1))
		remove()
		if !errors.Is(err, publication.ErrStorageFailure) || strings.Contains(err.Error(), "injected") {
			t.Fatalf("failure in the %s: %v, want a safe ErrStorageFailure", step.name, err)
		}
		f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 1})
		if rows := withdrawalRows(t, f.pool, routeID); len(rows) != 0 {
			t.Fatalf("%s left withdrawals %+v", step.name, rows)
		}
		assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", outcomes: []string{"", "", ""}})
		assertRegisteredOnce(t, f.pool, first.Targets)
	}
}

func TestRouteCatalogWithdrawal_RetirementFailureKeepsTheWithdrawalAndResumes(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	for ordinal, slot := range []int{3, 4, 5} {
		routeID := f.importApprovedWithdrawalTrack(t, slot)
		first := f.publishFirst(t, routeID)
		at := time.Now().UTC().Truncate(time.Microsecond)

		got, err := f.outageWithdrawer(at, first.Targets[ordinal].SourceReference).Withdraw(ctx, withdrawal(routeID, 1))
		if !errors.Is(err, publication.ErrRetirementPending) || strings.Contains(err.Error(), "injected") || got.Retired {
			t.Fatalf("point %d: Withdraw with a deactivation outage = %+v, %v", ordinal, got, err)
		}
		f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 1, Withdrawn: true})
		outcomes := []string{"deactivated", "deactivated", "deactivated"}
		outcomes[ordinal] = ""
		assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "pending", attempts: 1, outcomes: outcomes})

		// A repeat by another actor keeps the original audit and resumes only the pending reference.
		again := publication.WithdrawInput{RouteID: routeID, RevisionNumber: 1, Actor: "revisor", Reason: "otro motivo"}
		resumed, err := f.publisher(at.Add(time.Hour)).Withdraw(ctx, again)
		if err != nil || !resumed.Retired || resumed.Decision != got.Decision {
			t.Fatalf("point %d: repeat = %+v, %v; want the original decision", ordinal, resumed, err)
		}
		assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 2, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
		assertKeysInactive(t, f.pool, routeID, 1, 3)

		// A completed withdrawal performs no further effect.
		if _, err := f.publisher(at.Add(2*time.Hour)).Withdraw(ctx, again); err != nil {
			t.Fatalf("point %d: third request: %v", ordinal, err)
		}
		assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 2, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
		assertOriginalWithdrawal(t, f.pool, routeID, at)
	}
}

func TestRouteCatalogWithdrawal_LostAcknowledgementConverges(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApprovedWithdrawalTrack(t, 6)
	f.publishFirst(t, routeID)
	at := time.Now().UTC().Truncate(time.Microsecond)
	lost := publication.NewUseCase(lostAcknowledgementStore{Store: f.store}, f.useCase(at), func() time.Time { return at })

	if _, err := lost.Withdraw(ctx, withdrawal(routeID, 1)); !errors.Is(err, publication.ErrStorageFailure) {
		t.Fatalf("lost acknowledgement: %v, want ErrStorageFailure", err)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "pending", outcomes: []string{"", "", ""}})
	got, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(routeID, 1))
	if err != nil || !got.Retired || !got.Decision.DecidedAt.Equal(at) {
		t.Fatalf("retry after the lost acknowledgement = %+v, %v", got, err)
	}
	if rows := withdrawalRows(t, f.pool, routeID); len(rows) != 1 {
		t.Fatalf("withdrawals = %+v, want one", rows)
	}
	assertKeysInactive(t, f.pool, routeID, 1, 3)
}

func TestRouteCatalogWithdrawal_ConcurrentWithdrawalsConvergeOnOneDecision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApprovedWithdrawalTrack(t, 7)
	f.publishFirst(t, routeID)

	results := make([]publication.WithdrawResult, 4)
	errs := make([]error, len(results))
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = f.publisher(time.Now()).Withdraw(ctx, withdrawal(routeID, 1))
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil || results[i].Decision != results[0].Decision {
			t.Fatalf("request %d = %+v, %v; want the single decision %+v", i, results[i], err, results[0].Decision)
		}
	}
	if rows := withdrawalRows(t, f.pool, routeID); len(rows) != 1 {
		t.Fatalf("withdrawals = %+v, want one", rows)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
}

func TestRouteCatalogWithdrawal_CompetingReplacementHasOneCoherentWinner(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApprovedWithdrawalTrack(t, 8)
	f.publishFirst(t, routeID)
	deriveApprovedRevision2(t, f, routeID)
	f.stage(t, routeID, 2)

	var withdrawErr, promoteErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, withdrawErr = f.publisher(time.Now()).Withdraw(ctx, withdrawal(routeID, 1))
	}()
	go func() {
		defer wg.Done()
		_, promoteErr = f.publisher(time.Now()).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1}))
	}()
	wg.Wait()

	switch {
	case withdrawErr == nil && errors.Is(promoteErr, publication.ErrConflict):
		f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 1, Withdrawn: true})
		assertStagingClosure(t, f.pool, routeID, 2, stagingClosure{status: "ready", outcomes: []string{"", "", ""}})
		assertKeysInactive(t, f.pool, routeID, 1, 3)
	case promoteErr == nil && errors.Is(withdrawErr, publication.ErrConflict):
		f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 2})
		if rows := withdrawalRows(t, f.pool, routeID); len(rows) != 0 {
			t.Fatalf("withdrawals = %+v, want none after the replacement won", rows)
		}
		assertKeysInactive(t, f.pool, routeID, 1, 3)
		assertKeysRegistered(t, f.pool, routeID, 2, 3)
	default:
		t.Fatalf("withdraw = %v, promote = %v; want exactly one winner and one conflict", withdrawErr, promoteErr)
	}
}
