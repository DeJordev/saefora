//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// evaluationInputTrackGPX returns a five-vertex track of slot, apart from the
// tracks of the other route-catalog integration tests.
func evaluationInputTrackGPX(slot int) []byte {
	lat, lon := 42.25+0.02*float64(slot), -8.10
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="evaluation-input"><trk><trkseg>`)
	for i := range 5 {
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>%d</ele></trkpt>`, lat+0.0005*float64(i), lon-0.0005*float64(i), 300+10*i)
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	return []byte(b.String())
}

// importEvaluationInputTrack imports slot's track with complete editorial
// data, lets prepare edit draft revision 1 when given, approves it and
// schedules cleanup of its forecast references.
func (f stagingFixture) importEvaluationInputTrack(t *testing.T, slot int, prepare func(uuid.UUID)) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, evaluationInputTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	if prepare != nil {
		prepare(imported.RouteID)
	}
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

// publishEvaluationInputTrack publishes slot's track and returns its route id
// and staged targets in editorial order.
func (f stagingFixture) publishEvaluationInputTrack(t *testing.T, slot int, prepare func(uuid.UUID)) (uuid.UUID, []forecast.TargetRevisionID) {
	t.Helper()
	routeID := f.importEvaluationInputTrack(t, slot, prepare)
	staged := f.stage(t, routeID, 1)
	f.publishFirst(t, routeID)
	return routeID, stagedTargetIDs(staged)
}

// editDraft applies edit to draft revision number of routeID.
func (f stagingFixture) editDraft(t *testing.T, routeID uuid.UUID, number int, edit drafts.EditInput) {
	t.Helper()
	edit.RouteID, edit.RevisionNumber = routeID, number
	if _, err := f.drafts.Edit(context.Background(), edit); err != nil {
		t.Fatalf("edit draft revision %d: %v", number, err)
	}
}

func evaluationInputAt(store publicroute.EvaluationReader, at time.Time) *publicroute.EvaluationUseCase {
	return publicroute.NewEvaluationUseCase(store, func() time.Time { return at })
}

func stagedTargetIDs(staged []staging.Target) []forecast.TargetRevisionID {
	ids := make([]forecast.TargetRevisionID, len(staged))
	for _, target := range staged {
		ids[target.Ordinal] = target.TargetRevision
	}
	return ids
}

func publicRevisionID(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) publicroute.RevisionID {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `SELECT current_public_revision_id FROM routes WHERE id = $1`, routeID).Scan(&id); err != nil {
		t.Fatalf("read public revision id: %v", err)
	}
	return publicroute.RevisionID(id)
}

func TestRouteExperienceInput_ReadsCoherentPublishedRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	fivePoints := func(routeID uuid.UUID) {
		points := []drafts.PointSelection{
			{GPXIndex: 0}, {GPXIndex: 1},
			{GPXIndex: 2, EditorialAltitude: &drafts.EditorialAltitude{AltitudeMeters: 999, Source: "IGN"}},
			{GPXIndex: 3}, {GPXIndex: 4},
		}
		f.editDraft(t, routeID, 1, drafts.EditInput{Points: &points})
		f.seedReviewedSpanishAndSentinels(t, routeID)
	}
	for _, tc := range []struct {
		name      string
		slot      int
		prepare   func(uuid.UUID)
		spanish   bool
		altitudes []float64
	}{
		{"three points without Spanish", 0, nil, false, []float64{300, 310, 320}},
		{"five points with reviewed Spanish and editorial altitude", 1, fivePoints, true, []float64{300, 310, 999, 330, 340}},
	} {
		routeID, staged := f.publishEvaluationInputTrack(t, tc.slot, tc.prepare)

		got, err := evaluationInputAt(f.store, time.Now()).GetEvaluationInput(ctx, routeID)
		if err != nil {
			t.Fatalf("%s: get evaluation input: %v", tc.name, err)
		}
		detail, err := publicReaderAt(f, time.Now()).Get(ctx, routeID)
		if err != nil || !reflect.DeepEqual(got.Route, detail) {
			t.Errorf("%s: route = %+v, want the public detail %+v (%v)", tc.name, got.Route, detail, err)
		}
		if (got.Route.Name.ES != nil) != tc.spanish {
			t.Errorf("%s: Spanish name = %v, want present %v", tc.name, got.Route.Name.ES, tc.spanish)
		}
		if altitudes := pointAltitudes(got.Route); !slices.Equal(altitudes, tc.altitudes) {
			t.Errorf("%s: altitudes = %v, want %v", tc.name, altitudes, tc.altitudes)
		}
		if !slices.Equal(got.Targets, staged) || got.RevisionID != publicRevisionID(t, f.pool, routeID) {
			t.Errorf("%s: revision %d targets %v, want the public revision with staged %v", tc.name, got.RevisionID, got.Targets, staged)
		}
	}
}

func pointAltitudes(route publicroute.Route) []float64 {
	var altitudes []float64
	for _, p := range route.Points {
		altitudes = append(altitudes, *p.AltitudeMeters)
	}
	return altitudes
}

func TestRouteExperienceInput_PreservesDurationsAboveEvaluationLimit(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	for i, minutes := range []int{721, 2147483647} {
		routeID, _ := f.publishEvaluationInputTrack(t, 2+i, func(routeID uuid.UUID) {
			f.editDraft(t, routeID, 1, drafts.EditInput{IntendedDurationMinutes: drafts.Set(minutes)})
		})

		got, err := evaluationInputAt(f.store, time.Now()).GetEvaluationInput(ctx, routeID)
		if err != nil || got.Route.IntendedDurationMinutes != minutes {
			t.Errorf("duration = %d, %v; want %d unchanged", got.Route.IntendedDurationMinutes, err, minutes)
		}
	}
}

func TestRouteExperienceInput_HidesIneligibleRoutes(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)

	draft := f.importReady(t, evaluationInputTrackGPX(4)).RouteID
	approved := f.importEvaluationInputTrack(t, 5, nil)
	expiring, _ := f.publishEvaluationInputTrack(t, 6, func(routeID uuid.UUID) {
		f.editDraft(t, routeID, 1, drafts.EditInput{PermissionExpiresAt: drafts.Set(expires)})
	})
	withdrawn, _ := f.publishEvaluationInputTrack(t, 7, nil)
	// A deactivation outage leaves retirement pending; withdrawal still hides the route.
	key := staging.SourceReference(withdrawn, 1, 0)
	if _, err := f.outageWithdrawer(time.Now(), key).Withdraw(ctx, withdrawal(withdrawn, 1)); err == nil {
		t.Fatal("withdraw with a deactivation outage unexpectedly retired every reference")
	}

	for _, tc := range []struct {
		name    string
		routeID uuid.UUID
		at      time.Time
		wantErr error
	}{
		{"absent route", uuid.New(), expires, publicroute.ErrNotFound},
		{"draft", draft, expires, publicroute.ErrNotFound},
		{"approved but unpublished", approved, expires, publicroute.ErrNotFound},
		{"withdrawn with retirement pending", withdrawn, expires.Add(-time.Hour), publicroute.ErrNotFound},
		{"just before expiry", expiring, expires.Add(-time.Microsecond), nil},
		{"at expiry", expiring, expires, publicroute.ErrNotFound},
		{"after expiry", expiring, expires.Add(time.Hour), publicroute.ErrNotFound},
	} {
		got, err := evaluationInputAt(f.store, tc.at).GetEvaluationInput(ctx, tc.routeID)
		if !errors.Is(err, tc.wantErr) || (err != nil && !reflect.DeepEqual(got, publicroute.EvaluationInput{})) {
			t.Errorf("%s: input %+v, err = %v, want %v", tc.name, got, err, tc.wantErr)
		}
	}
}

func TestRouteExperienceInput_RejectsBrokenAssociationsWithoutPartialInput(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	for i, tc := range []struct {
		name  string
		fault string
	}{
		{"missing reference", `DELETE FROM route_target_references WHERE route_revision_id = $1 AND ordinal = 1`},
		{"unconfirmed reference", `UPDATE route_target_references SET target_revision_id = NULL, confirmed_at = NULL WHERE route_revision_id = $1 AND ordinal = 1`},
		{"retired reference", `UPDATE route_target_references SET retirement_outcome = 'deactivated', retired_at = now() WHERE route_revision_id = $1 AND ordinal = 2`},
		{"reference off its point", `UPDATE route_target_references SET latitude = latitude + 0.0001 WHERE route_revision_id = $1 AND ordinal = 0`},
	} {
		routeID, _ := f.publishEvaluationInputTrack(t, 8+i, nil)
		if _, err := f.pool.Exec(ctx, tc.fault, int64(publicRevisionID(t, f.pool, routeID))); err != nil {
			t.Fatalf("%s: inject fault: %v", tc.name, err)
		}

		got, err := evaluationInputAt(f.store, time.Now()).GetEvaluationInput(ctx, routeID)
		if !errors.Is(err, publicroute.ErrCorruptData) || !reflect.DeepEqual(got, publicroute.EvaluationInput{}) {
			t.Errorf("%s: input %+v, err = %v, want ErrCorruptData and no input", tc.name, got, err)
		}
	}
}

func TestRouteExperienceInput_CancelsPoolWaitWithoutResult(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store := postgres.NewStore(occupiedPublicDetailPool(t, ctx))
	bounded, stop := context.WithTimeout(ctx, 200*time.Millisecond)
	defer stop()

	got, err := evaluationInputAt(store, time.Now()).GetEvaluationInput(bounded, uuid.New())
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, publicroute.ErrStorageFailure) {
		t.Fatalf("err = %v, want a storage failure caused by the deadline", err)
	}
	if !reflect.DeepEqual(got, publicroute.EvaluationInput{}) || ctx.Err() != nil {
		t.Fatalf("input %+v after parent %v, want none within the caller's deadline", got, ctx.Err())
	}
}
