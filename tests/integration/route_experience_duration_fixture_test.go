//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// The duration tests own list bands 7 to 10, which no other test publishes
// in, so each area filter sees only its own routes.
const (
	durationBoundaryBand = 7
	durationAreaBand     = 8
	durationPagingBand   = 9
	durationChangesBand  = 10
)

// importListDraft imports s in band as a ready draft and schedules cleanup
// of its forecast references.
func (f stagingFixture) importListDraft(t *testing.T, s listSegment, band int) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, s.gpx(band))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	return imported.RouteID
}

// publishEdited applies edit to revision 1 of routeID through the editorial
// use case, then approves, stages and publishes it.
func (f stagingFixture) publishEdited(t *testing.T, routeID uuid.UUID, edit drafts.EditInput) {
	t.Helper()
	edit.RouteID, edit.RevisionNumber = routeID, 1
	if _, err := f.drafts.Edit(context.Background(), edit); err != nil {
		t.Fatalf("edit revision 1: %v", err)
	}
	f.approve(t, routeID, 1)
	f.publishFirst(t, routeID)
}

// publishLasting publishes s in band with an intended duration of minutes.
func (f stagingFixture) publishLasting(t *testing.T, s listSegment, band, minutes int) uuid.UUID {
	t.Helper()
	routeID := f.importListDraft(t, s, band)
	f.publishEdited(t, routeID, drafts.EditInput{IntendedDurationMinutes: drafts.Set(minutes)})
	return routeID
}

// replaceDuration derives revision 2 of routeID with a new intended
// duration, approves, stages and publishes it in place of revision 1.
func (f stagingFixture) replaceDuration(t *testing.T, routeID uuid.UUID, minutes int) {
	t.Helper()
	edit := drafts.EditInput{RouteID: routeID, RevisionNumber: 1, IntendedDurationMinutes: drafts.Set(minutes)}
	if _, err := f.drafts.Edit(context.Background(), edit); err != nil {
		t.Fatalf("derive revision 2: %v", err)
	}
	f.approve(t, routeID, 2)
	f.stage(t, routeID, 2)
	if _, err := f.publisher(time.Now()).Promote(context.Background(), replacement(routeID, 2, publication.RouteState{PublicRevision: 1})); err != nil {
		t.Fatalf("replace with revision 2: %v", err)
	}
}

// bandTrack is the i-th short parallel track of a band, 0.01° east of the
// previous one; bandArea covers indexes 0 to 6.
func bandTrack(i int) listSegment {
	west := -7.320 + 0.01*float64(i)
	return segment(west, 42.700, west+0.005, 42.705)
}

// legacyListCursor spells, byte by byte and independently of the production
// encoder, a version-1 token continuing after the route after with page size
// limit over area.
func legacyListCursor(after uuid.UUID, limit int, area publicroute.Area) string {
	raw := append([]byte{1}, after[:]...)
	raw = append(raw, byte(limit), 1)
	for _, v := range []float64{area.West, area.South, area.East, area.North} {
		raw = binary.BigEndian.AppendUint64(raw, math.Float64bits(v))
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// durationsOf returns the intended durations of page's items, in order.
func durationsOf(page publicroute.Page) []int {
	durations := make([]int, len(page.Items))
	for i, item := range page.Items {
		durations[i] = item.IntendedDurationMinutes
	}
	return durations
}
