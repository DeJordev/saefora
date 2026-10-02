//go:build integration

package integration_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

func TestRouteCatalogPublication_PreservesDurationsAboveEvaluationLimit(t *testing.T) {
	const band = 6
	f := newStagingFixture(t)
	ctx := context.Background()
	for i, minutes := range []int{721, 2147483647} {
		track := segment(-7.320+0.015*float64(i), 42.690, -7.315+0.015*float64(i), 42.695)
		imported := f.importReady(t, track.gpx(band))
		t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
		_, err := f.drafts.Edit(ctx, drafts.EditInput{
			RouteID: imported.RouteID, RevisionNumber: 1, IntendedDurationMinutes: drafts.Set(minutes),
		})
		if err != nil {
			t.Fatalf("set %d-minute duration: %v", minutes, err)
		}
		f.approve(t, imported.RouteID, 1)
		f.publishFirst(t, imported.RouteID)
		got, err := publicReaderAt(f, time.Now()).Get(ctx, imported.RouteID)
		if err != nil || got.IntendedDurationMinutes != minutes {
			t.Fatalf("detail duration = %d, %v; want %d", got.IntendedDurationMinutes, err, minutes)
		}
	}
	page, err := listerAt(f, time.Now()).List(ctx, publicroute.ListRequest{Area: bandArea(band)})
	if err != nil || len(page.Items) != 2 || page.NextCursor != nil {
		t.Fatalf("list = %+v, %v; want both published routes", page, err)
	}
	var durations []int
	for _, item := range page.Items {
		durations = append(durations, item.IntendedDurationMinutes)
	}
	slices.Sort(durations)
	if !slices.Equal(durations, []int{721, 2147483647}) {
		t.Fatalf("list durations = %v; want unchanged editorial minutes", durations)
	}
}
