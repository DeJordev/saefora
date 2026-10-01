//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// publicDetailTrackGPX returns a five-vertex track of slot inland in Galicia,
// apart from the tracks of the other route-catalog integration tests.
func publicDetailTrackGPX(slot int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="public-detail"><trk><trkseg>`)
	for i, c := range publicDetailTrack(slot) {
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>%d</ele></trkpt>`, c.Latitude, c.Longitude, 300+10*i)
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	return []byte(b.String())
}

func publicDetailTrack(slot int) []routecatalog.Coordinate {
	lat, lon := 42.60+0.02*float64(slot), -8.35
	track := make([]routecatalog.Coordinate, 5)
	for i := range track {
		track[i] = routecatalog.Coordinate{Latitude: lat + 0.0005*float64(i), Longitude: lon - 0.0005*float64(i)}
	}
	return track
}

// importApprovedPublicDetailTrack imports publicDetailTrackGPX(slot) and
// approves its revision 1, scheduling cleanup of its forecast references.
func (f stagingFixture) importApprovedPublicDetailTrack(t *testing.T, slot int) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, publicDetailTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

func publicReaderAt(f stagingFixture, at time.Time) *publicroute.UseCase {
	return publicroute.NewUseCase(f.store, func() time.Time { return at })
}

func TestRouteCatalogPublicDetail_ReadsThePublishedRevisionFromPostgreSQL(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.importApprovedPublicDetailTrack(t, 0)
	f.publishFirst(t, routeID)

	got, err := publicReaderAt(f, time.Now()).Get(context.Background(), routeID)
	if err != nil {
		t.Fatalf("read public route: %v", err)
	}

	track := publicDetailTrack(0)
	if got.ID != routeID || got.Name.GL != "Ruta do Tambre" || got.Name.ES != nil || got.IntendedDurationMinutes != 180 {
		t.Fatalf("unexpected public route %+v", got)
	}
	if got.Rights != (publicroute.Rights{Author: "Comunidade de Montes", Source: "Federación Galega", Basis: "license", PublicAttribution: "Comunidade de Montes (CC-BY-SA 4.0)"}) {
		t.Fatalf("rights = %+v", got.Rights)
	}
	if want := time.Now().Add(-48 * time.Hour).In(madrid(t)).Format(time.DateOnly); got.AccessReviewedOn.Format(time.DateOnly) != want {
		t.Fatalf("access reviewed on %s, want %s", got.AccessReviewedOn.Format(time.DateOnly), want)
	}
	assertPublicGeometry(t, got, track)
}

func assertPublicGeometry(t *testing.T, got publicroute.Route, track []routecatalog.Coordinate) {
	t.Helper()
	if len(got.Track) != len(track) {
		t.Fatalf("track has %d vertices, want %d", len(got.Track), len(track))
	}
	for i := range track {
		if !sameCoordinate(got.Track[i], track[i]) {
			t.Fatalf("track vertex %d = %+v, want %+v", i, got.Track[i], track[i])
		}
	}
	assertPublicPoints(t, got.Points, track)
	if got.AscentMeters != 40 {
		t.Fatalf("ascent = %v, want the GPX-calculated 40", got.AscentMeters)
	}
}

// assertPublicPoints checks the three seeded points: track vertices 0-2 in
// editorial order with their GPX elevation.
func assertPublicPoints(t *testing.T, points []publicroute.Point, track []routecatalog.Coordinate) {
	t.Helper()
	if len(points) != 3 {
		t.Fatalf("points = %+v, want three", points)
	}
	for i, p := range points {
		if p.Order != i+1 || !sameCoordinate(p.Coordinate, track[i]) || p.AltitudeMeters == nil || *p.AltitudeMeters != float64(300+10*i) {
			t.Fatalf("point %d = %+v, want vertex %d at %d m", i, p, i, 300+10*i)
		}
	}
}

func sameCoordinate(a, b routecatalog.Coordinate) bool {
	const tolerance = 1e-9
	return math.Abs(a.Latitude-b.Latitude) < tolerance && math.Abs(a.Longitude-b.Longitude) < tolerance
}

func madrid(t *testing.T) *time.Location {
	t.Helper()
	location, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatalf("load Europe/Madrid: %v", err)
	}
	return location
}

func TestRouteCatalogPublicDetail_ReaderHidesIneligibleRoutes(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)

	draft := f.importReady(t, publicDetailTrackGPX(1)).RouteID
	approved := f.importApprovedPublicDetailTrack(t, 2)
	expiring := f.importExpiringPublicDetailTrack(t, 3, expires)
	f.publishFirst(t, expiring)

	for _, tc := range []struct {
		name    string
		routeID uuid.UUID
		at      time.Time
		wantErr error
	}{
		{"absent route", uuid.New(), expires, publicroute.ErrNotFound},
		{"draft", draft, expires, publicroute.ErrNotFound},
		{"approved but unpublished", approved, expires, publicroute.ErrNotFound},
		{"just before expiry", expiring, expires.Add(-time.Microsecond), nil},
		{"at expiry", expiring, expires, publicroute.ErrNotFound},
		{"after expiry", expiring, expires.Add(time.Hour), publicroute.ErrNotFound},
	} {
		_, err := publicReaderAt(f, tc.at).Get(ctx, tc.routeID)
		if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.wantErr)
		}
	}
}

// importExpiringPublicDetailTrack approves publicDetailTrackGPX(slot) with a
// permission that ends at expires and schedules cleanup of its references.
func (f stagingFixture) importExpiringPublicDetailTrack(t *testing.T, slot int, expires time.Time) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, publicDetailTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	edit := drafts.EditInput{RouteID: imported.RouteID, RevisionNumber: 1, PermissionExpiresAt: drafts.Set(expires)}
	if _, err := f.drafts.Edit(context.Background(), edit); err != nil {
		t.Fatalf("set permission expiry: %v", err)
	}
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}
