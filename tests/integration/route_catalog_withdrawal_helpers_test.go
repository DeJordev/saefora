//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"strings"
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
