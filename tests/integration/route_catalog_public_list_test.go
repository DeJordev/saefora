//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

// The list tests publish tracks around (-7.30, 42.70), in Lugo, away from
// every other route-catalog fixture. Each test owns one band of latitude so
// that its area filter sees only its own routes.
const (
	listBaseLongitude = -7.30
	listBaseLatitude  = 42.70
	listBandHeight    = 0.05
)

// listSegment is a straight track from one coordinate to another, offset by
// its test's band.
type listSegment struct {
	from, to routecatalog.Coordinate
}

func segment(fromLon, fromLat, toLon, toLat float64) listSegment {
	return listSegment{
		from: routecatalog.Coordinate{Longitude: fromLon, Latitude: fromLat},
		to:   routecatalog.Coordinate{Longitude: toLon, Latitude: toLat},
	}
}

// gpx returns s as a five-vertex GPX track in band whose elevation climbs
// 10 m per vertex; creator distinguishes otherwise identical documents.
func (s listSegment) gpx(band int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="public-list"><trk><trkseg>`)
	for i := range 5 {
		f := float64(i) / 4
		lat := s.from.Latitude + f*(s.to.Latitude-s.from.Latitude) + listBandHeight*float64(band)
		lon := s.from.Longitude + f*(s.to.Longitude-s.from.Longitude)
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>%d</ele></trkpt>`, lat, lon, 300+10*i)
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	return []byte(b.String())
}

// listArea returns the area west,south,east,north shifted into band.
func listArea(band int, west, south, east, north float64) *publicroute.Area {
	shift := listBandHeight * float64(band)
	return &publicroute.Area{West: west, South: south + shift, East: east, North: north + shift}
}

// bandArea covers the whole of band, and nothing of any other band.
func bandArea(band int) *publicroute.Area {
	return listArea(band, -7.33, 42.685, -7.25, 42.73)
}

// importApprovedListTrack imports s in band with complete editorial data,
// approves revision 1 and schedules cleanup of its forecast references.
func (f stagingFixture) importApprovedListTrack(t *testing.T, s listSegment, band int) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, s.gpx(band))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

func (f stagingFixture) publishListTrack(t *testing.T, s listSegment, band int) uuid.UUID {
	t.Helper()
	routeID := f.importApprovedListTrack(t, s, band)
	f.publishFirst(t, routeID)
	return routeID
}

func listerAt(f stagingFixture, at time.Time) *publicroute.ListUseCase {
	return publicroute.NewListUseCase(f.store, func() time.Time { return at })
}

// listAll follows every continuation of request and returns the route ids in
// the order they were served.
func listAll(t *testing.T, lister *publicroute.ListUseCase, request publicroute.ListRequest) []uuid.UUID {
	t.Helper()
	ids, _ := listPages(t, lister, request)
	return ids
}

// listPages follows every continuation of request and returns the route ids
// in the order they were served and the size of each page.
func listPages(t *testing.T, lister *publicroute.ListUseCase, request publicroute.ListRequest) (ids []uuid.UUID, sizes []int) {
	t.Helper()
	for {
		page, err := lister.List(context.Background(), request)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		sizes = append(sizes, len(page.Items))
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		if page.NextCursor == nil {
			return ids, sizes
		}
		request.Cursor = page.NextCursor
	}
}

func sortedIDs(ids ...uuid.UUID) []uuid.UUID {
	sorted := slices.Clone(ids)
	slices.SortFunc(sorted, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return sorted
}

func TestRouteCatalogPublicList_FiltersByExactTrackIntersection(t *testing.T) {
	const band = 0
	f := newStagingFixture(t)
	// The request area is [-7.300, -7.290] × [42.700, 42.710].
	area := listArea(band, -7.300, 42.700, -7.290, 42.710)
	matching := map[string]listSegment{
		"inside":          segment(-7.298, 42.702, -7.292, 42.708),
		"crossing":        segment(-7.305, 42.7055, -7.285, 42.7065),
		"start outside":   segment(-7.310, 42.715, -7.296, 42.704),
		"touching edge":   segment(-7.280, 42.703, -7.290, 42.703),
		"touching corner": segment(-7.305, 42.695, -7.300, 42.700),
	}
	missing := map[string]listSegment{
		"disjoint": segment(-7.270, 42.720, -7.265, 42.725),
		// Its extent overlaps the area's north-west corner; the line passes
		// outside it.
		"extent overlap only": segment(-7.315, 42.705, -7.295, 42.725),
	}
	names := map[uuid.UUID]string{}
	var want []uuid.UUID
	for name, s := range matching {
		id := f.publishListTrack(t, s, band)
		names[id] = name
		want = append(want, id)
	}
	for name, s := range missing {
		names[f.publishListTrack(t, s, band)] = name
	}

	got := listAll(t, listerAt(f, time.Now()), publicroute.ListRequest{Area: area})
	if !slices.Equal(got, sortedIDs(want...)) {
		t.Fatalf("served %v, want the intersecting routes %v (names %v)", got, sortedIDs(want...), names)
	}
}

func TestRouteCatalogPublicList_ReportsTheWholeTrackExtent(t *testing.T) {
	const band = 1
	f := newStagingFixture(t)
	crossing := f.publishListTrack(t, segment(-7.305, 42.7055, -7.285, 42.7065), band)

	page, err := listerAt(f, time.Now()).List(context.Background(), publicroute.ListRequest{Area: listArea(band, -7.300, 42.700, -7.290, 42.710)})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != crossing {
		t.Fatalf("page = %+v, %v; want only the crossing route", page, err)
	}
	got, want := page.Items[0], publicroute.Area{West: -7.305, South: 42.7055 + listBandHeight, East: -7.285, North: 42.7065 + listBandHeight}
	if !sameCoordinate(routecatalog.Coordinate{Longitude: got.Extent.West, Latitude: got.Extent.South}, routecatalog.Coordinate{Longitude: want.West, Latitude: want.South}) ||
		!sameCoordinate(routecatalog.Coordinate{Longitude: got.Extent.East, Latitude: got.Extent.North}, routecatalog.Coordinate{Longitude: want.East, Latitude: want.North}) {
		t.Fatalf("extent = %+v, want the whole track's %+v", got.Extent, want)
	}
	if got.Name.GL != "Ruta do Tambre" || got.AscentMeters != 40 || got.IntendedDurationMinutes != 180 || got.DistanceMeters <= 0 {
		t.Fatalf("summary = %+v", got)
	}
}

func TestRouteCatalogPublicList_ServesAnEmptyPageForAnAreaWithoutRoutes(t *testing.T) {
	f := newStagingFixture(t)
	page, err := listerAt(f, time.Now()).List(context.Background(), publicroute.ListRequest{Area: &publicroute.Area{West: -20, South: -10, East: -19, North: -9}})
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
		t.Fatalf("page = %+v, %v; want an empty final page", page, err)
	}
}

func TestRouteCatalogPublicList_HidesIneligibleRoutes(t *testing.T) {
	const band = 2
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)

	f.importReady(t, segment(-7.320, 42.690, -7.315, 42.695).gpx(band))
	validated := f.importReady(t, segment(-7.310, 42.690, -7.305, 42.695).gpx(band)).RouteID
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: validated, RevisionNumber: 1, Actor: "editora", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	f.importApprovedListTrack(t, segment(-7.300, 42.690, -7.295, 42.695), band)
	withdrawn := f.publishListTrack(t, segment(-7.290, 42.690, -7.285, 42.695), band)
	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(withdrawn, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	expiring := f.importExpiringListTrack(t, segment(-7.280, 42.690, -7.275, 42.695), band, expires)
	f.publishFirst(t, expiring)
	eligible := f.publishListTrack(t, segment(-7.270, 42.690, -7.265, 42.695), band)

	for _, tc := range []struct {
		name string
		at   time.Time
		want []uuid.UUID
	}{
		{"just before expiry", expires.Add(-time.Microsecond), sortedIDs(expiring, eligible)},
		{"at expiry", expires, []uuid.UUID{eligible}},
		{"after expiry", expires.Add(time.Hour), []uuid.UUID{eligible}},
	} {
		if got := listAll(t, listerAt(f, tc.at), publicroute.ListRequest{Area: bandArea(band)}); !slices.Equal(got, tc.want) {
			t.Errorf("%s: served %v, want %v", tc.name, got, tc.want)
		}
	}
}

// importExpiringListTrack approves s in band with a permission that ends at
// expires and schedules cleanup of its references.
func (f stagingFixture) importExpiringListTrack(t *testing.T, s listSegment, band int, expires time.Time) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, s.gpx(band))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	edit := drafts.EditInput{RouteID: imported.RouteID, RevisionNumber: 1, PermissionExpiresAt: drafts.Set(expires)}
	if _, err := f.drafts.Edit(context.Background(), edit); err != nil {
		t.Fatalf("set permission expiry: %v", err)
	}
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}
