//go:build integration

package integration_test

import (
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

func TestPromotedForecastTimeReadsPartialRunInsteadOfLaterObservation(t *testing.T) {
	f := newReadFixture(t, 42.947)
	store := forecastpostgres.NewOperationalStore(f.pool)
	ctx := t.Context()

	t.Run("observation without promotion", func(t *testing.T) {
		if _, _, err := store.ObserveRunAndRecordGap(ctx, f.model, readGrid, readRunOld); err != nil {
			t.Fatal(err)
		}
		assertPromotedTime(t, f, nil)
	})

	t.Run("partial promotion followed by new observation", func(t *testing.T) {
		successful := f.revision()
		failed := f.revision()
		f.promote(readRunOld, map[forecast.TargetRevisionID]bool{successful: true, failed: false})
		newer := readRunOld.Add(12 * time.Hour)
		if _, _, err := store.ObserveRunAndRecordGap(ctx, f.model, readGrid, newer); err != nil {
			t.Fatal(err)
		}
		assertPromotedTime(t, f, &readRunOld)
	})
}

func assertPromotedTime(t *testing.T, f *readFixture, want *time.Time) {
	t.Helper()
	got, err := f.reader.PromotedRunTime(t.Context(), f.model, readGrid)
	if err != nil {
		t.Fatal(err)
	}
	if want == nil && got == nil {
		return
	}
	if want == nil || got == nil || !got.Equal(*want) || got.Location() != time.UTC {
		t.Fatalf("promoted time = %v, want %v", got, want)
	}
}
