//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// expiryTrackGPX returns a five-vertex track of slot inland in Galicia, apart
// from the tracks of the other route-catalog integration tests.
func expiryTrackGPX(slot int) []byte {
	lat, lon := 42.60+0.02*float64(slot), -8.05
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="expiry"><trk><trkseg>`)
	for i := range 5 {
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>%d</ele></trkpt>`, lat+0.0005*float64(i), lon-0.0005*float64(i), 300+10*i)
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	return []byte(b.String())
}

// importApprovedExpiryTrack imports expiryTrackGPX(slot) and approves its
// revision 1, scheduling cleanup of its forecast references.
func (f stagingFixture) importApprovedExpiryTrack(t *testing.T, slot int) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, expiryTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

// clearPermissionExpiry removes the permission expiry that a derived revision
// inherited, so that it stays publishable after its predecessor expires.
func clearPermissionExpiry(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, number int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		UPDATE route_revisions SET permission_expires_at = NULL WHERE route_id = $1 AND revision_number = $2`, routeID, number); err != nil {
		t.Fatalf("clear permission expiry: %v", err)
	}
}

// importExpiringWithdrawalTrack approves expiryTrackGPX(slot) with a
// permission that ends at expires and schedules cleanup of its references.
func (f stagingFixture) importExpiringWithdrawalTrack(t *testing.T, slot int, expires time.Time) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, expiryTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	edit := drafts.EditInput{RouteID: imported.RouteID, RevisionNumber: 1, PermissionExpiresAt: drafts.Set(expires)}
	if _, err := f.drafts.Edit(context.Background(), edit); err != nil {
		t.Fatalf("set permission expiry: %v", err)
	}
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

// publishExpiring publishes revision 1 of a route whose permission ends at
// expires, an hour before it ends.
func (f stagingFixture) publishExpiring(t *testing.T, slot int, expires time.Time) uuid.UUID {
	t.Helper()
	routeID := f.importExpiringWithdrawalTrack(t, slot, expires)
	f.stage(t, routeID, 1)
	if _, err := f.publisher(expires.Add(-time.Hour)).Promote(context.Background(), promotion(routeID, 1, "editora")); err != nil {
		t.Fatalf("publish revision 1: %v", err)
	}
	return routeID
}

// dueOutcome returns routeID's revision 1 outcome from a pass that may also
// hold other routes' work found in the shared database.
func dueOutcome(t *testing.T, outcomes []publication.ExpiryOutcome, routeID uuid.UUID) (publication.ExpiryOutcome, bool) {
	t.Helper()
	for _, out := range outcomes {
		if out.RouteID == routeID && out.RevisionNumber == 1 {
			return out, true
		}
	}
	return publication.ExpiryOutcome{}, false
}

type expiryRow struct {
	revision              int
	effectiveAt, recorded time.Time
}

func expiryRows(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) []expiryRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT r.revision_number, x.effective_at, x.recorded_at
		FROM route_permission_expiries x JOIN route_revisions r ON r.id = x.route_revision_id
		WHERE x.route_id = $1 ORDER BY x.id`, routeID)
	if err != nil {
		t.Fatalf("read expiries: %v", err)
	}
	defer rows.Close()
	var got []expiryRow
	for rows.Next() {
		var e expiryRow
		if err := rows.Scan(&e.revision, &e.effectiveAt, &e.recorded); err != nil {
			t.Fatalf("scan expiry: %v", err)
		}
		got = append(got, e)
	}
	return got
}

// eligibleRevision returns the revision number the eligibility rule exposes at
// the instant, or zero when the route has none.
func eligibleRevision(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, at time.Time) int {
	t.Helper()
	number, err := generated.New(pool).EligiblePublicRevision(context.Background(), generated.EligiblePublicRevisionParams{
		ID: pgtype.UUID{Bytes: routeID, Valid: true},
		At: pgtype.Timestamptz{Time: at, Valid: true},
	})
	if err != nil {
		return 0
	}
	return int(number)
}

func TestRouteCatalogExpiry_EligibilityEndsAtTheInstantBeforeAnyReconciliation(t *testing.T) {
	f := newStagingFixture(t)
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.publishExpiring(t, 10, expires)

	for _, tc := range []struct {
		name string
		at   time.Time
		want int
	}{
		{"just before expiry", expires.Add(-time.Microsecond), 1},
		{"at expiry", expires, 0},
		{"after expiry", expires.Add(time.Hour), 0},
	} {
		if got := eligibleRevision(t, f.pool, routeID, tc.at); got != tc.want {
			t.Errorf("%s: eligible revision = %d, want %d", tc.name, got, tc.want)
		}
	}
	if rows := expiryRows(t, f.pool, routeID); len(rows) != 0 {
		t.Fatalf("expiries = %+v, want none before reconciliation", rows)
	}
}

func TestRouteCatalogExpiry_RecordsOnceRetiresAndKeepsThePublicHistory(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.publishExpiring(t, 11, expires)
	unexpired := f.publishExpiring(t, 12, expires.Add(24*time.Hour))

	// One microsecond before expiry nothing is due, for either route.
	early, err := f.publisher(expires.Add(-time.Microsecond)).ExpireDue(ctx, staging.MaxReconcileBatch)
	if err != nil {
		t.Fatalf("ExpireDue before expiry: %v", err)
	}
	assertNotDue(t, f, early, routeID, 0)

	at := expires.Add(time.Minute)
	got, err := f.publisher(at).ExpireDue(ctx, staging.MaxReconcileBatch)
	if err != nil {
		t.Fatalf("ExpireDue: %v", err)
	}
	out, found := dueOutcome(t, got, routeID)
	if !found || !out.RecordedNow || !out.Retired || out.Err != nil {
		t.Fatalf("outcome = %+v (found %v), want the expiry recorded and retired", out, found)
	}

	assertExpiryRecorded(t, f, routeID, expires, at)
	assertUnexpiredUntouched(t, f, got, unexpired)

	// A repeat finds nothing due for the recorded revision and changes nothing.
	again, err := f.publisher(at.Add(time.Hour)).ExpireDue(ctx, staging.MaxReconcileBatch)
	if err != nil {
		t.Fatalf("repeat ExpireDue: %v", err)
	}
	assertNotDue(t, f, again, routeID, 1)
	if rows := expiryRows(t, f.pool, routeID); !rows[0].recorded.Equal(at) {
		t.Fatalf("expiries after repeat = %+v, want the original record", rows)
	}
}

// assertNotDue checks that a pass skipped routeID and left exactly want
// expiry records for it.
func assertNotDue(t *testing.T, f stagingFixture, pass []publication.ExpiryOutcome, routeID uuid.UUID, want int) {
	t.Helper()
	if _, found := dueOutcome(t, pass, routeID); found || len(expiryRows(t, f.pool, routeID)) != want {
		t.Fatalf("outcomes = %+v; want the route skipped with %d expiry records", pass, want)
	}
}

func TestRouteCatalogExpiry_AnExpiredOldRevisionNeverWithdrawsTheNewPublicOne(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.publishExpiring(t, 13, expires)
	deriveApprovedRevision2(t, f, routeID)
	clearPermissionExpiry(t, f.pool, routeID, 2)
	f.stage(t, routeID, 2)
	if _, err := f.publisher(expires.Add(-time.Minute)).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1})); err != nil {
		t.Fatalf("replace revision 1: %v", err)
	}

	got, err := f.publisher(expires.Add(time.Hour)).ExpireDue(ctx, staging.MaxReconcileBatch)
	if err != nil {
		t.Fatalf("ExpireDue: %v", err)
	}
	if _, found := dueOutcome(t, got, routeID); found || len(expiryRows(t, f.pool, routeID)) != 0 {
		t.Fatalf("outcomes = %+v; the replaced revision must not be expired", got)
	}
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 2})
	assertKeysRegistered(t, f.pool, routeID, 2, 3)
}

func TestRouteCatalogExpiry_AWithdrawnRouteKeepsItsWithdrawalDecisionOnly(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.publishExpiring(t, 14, expires)
	withdrawn := expires.Add(-time.Minute)
	if _, err := f.publisher(withdrawn).Withdraw(ctx, withdrawal(routeID, 1)); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}

	got, err := f.publisher(expires.Add(time.Hour)).ExpireDue(ctx, staging.MaxReconcileBatch)
	if err != nil {
		t.Fatalf("ExpireDue: %v", err)
	}
	if _, found := dueOutcome(t, got, routeID); found || len(expiryRows(t, f.pool, routeID)) != 0 {
		t.Fatalf("outcomes = %+v; a withdrawn route has no expiry to record", got)
	}
	assertOriginalWithdrawal(t, f.pool, routeID, withdrawn)
}

// assertExpiryRecorded checks the single expiry record of revision 1 and that
// it left the public pointer, publication history and withdrawals untouched
// while retiring every reference.
func assertExpiryRecorded(t *testing.T, f stagingFixture, routeID uuid.UUID, expires, at time.Time) {
	t.Helper()
	rows := expiryRows(t, f.pool, routeID)
	if len(rows) != 1 || rows[0].revision != 1 || !rows[0].effectiveAt.Equal(expires) || !rows[0].recorded.Equal(at) {
		t.Fatalf("expiries = %+v, want one at %v recorded %v", rows, expires, at)
	}
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 1})
	if w := withdrawalRows(t, f.pool, routeID); len(w) != 0 {
		t.Fatalf("withdrawals = %+v, want none: expiry is not a withdrawal", w)
	}
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 {
		t.Fatalf("publication decisions = %+v, want the original only", decisions)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
	assertKeysInactive(t, f.pool, routeID, 1, 3)
}

// assertUnexpiredUntouched checks that a pass neither recorded nor retired a
// route whose permission has not expired.
func assertUnexpiredUntouched(t *testing.T, f stagingFixture, pass []publication.ExpiryOutcome, routeID uuid.UUID) {
	t.Helper()
	if _, found := dueOutcome(t, pass, routeID); found || len(expiryRows(t, f.pool, routeID)) != 0 {
		t.Fatalf("unexpired route was processed: %+v", pass)
	}
	assertKeysRegistered(t, f.pool, routeID, 1, 3)
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 1})
}
