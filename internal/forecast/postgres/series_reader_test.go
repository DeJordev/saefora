package postgres

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/reads"
)

func TestSeriesReaderCoverageFromRecordedAttempts(t *testing.T) {
	tests := []struct {
		name         string
		anySucceeded bool
		anyFailed    bool
		want         reads.Coverage
	}{
		{name: "no recorded attempt", want: reads.CoverageNotAttempted},
		{name: "only failures", anyFailed: true, want: reads.CoverageAttemptFailed},
		{name: "only success", anySucceeded: true, want: reads.CoverageAttempted},
		{name: "a later pass succeeded", anySucceeded: true, anyFailed: true, want: reads.CoverageAttempted},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := coverageOf(test.anySucceeded, test.anyFailed); got != test.want {
				t.Fatalf("coverage = %s, want %s", got, test.want)
			}
		})
	}
}

func TestSeriesReaderMapsZeroSentinelsToZeroValues(t *testing.T) {
	sentinelInstant := pgtype.Timestamptz{Time: time.Time{}.In(time.Local), Valid: true}
	if got := fromReadInstant(sentinelInstant); !got.IsZero() {
		t.Fatalf("sentinel instant = %s, want zero", got)
	}
	sentinelDate := pgtype.Date{Time: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), Valid: true}
	if got := fromReadDate(sentinelDate); got != (forecast.CivilDate{}) {
		t.Fatalf("sentinel date = %+v, want zero", got)
	}
}

func TestSeriesReaderMapsInstantsAndDatesToUTC(t *testing.T) {
	madrid := time.FixedZone("CEST", 2*60*60)
	instant := pgtype.Timestamptz{Time: time.Date(2026, 9, 23, 1, 0, 0, 0, madrid), Valid: true}
	if got := fromReadInstant(instant); got.Location() != time.UTC || !got.Equal(instant.Time) {
		t.Fatalf("instant = %s, want the same moment in UTC", got)
	}
	date := pgtype.Date{Time: time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC), Valid: true}
	if got, want := fromReadDate(date), (forecast.CivilDate{Year: 2026, Month: time.September, Day: 22}); got != want {
		t.Fatalf("date = %+v, want %+v", got, want)
	}
}

func TestSeriesReaderSharesSolarDatesAcrossRunsOfOneRevision(t *testing.T) {
	older := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	valueAt := func(instant time.Time) []forecast.NumericValue {
		return []forecast.NumericValue{{ValidInstant: instant}}
	}
	set := &seriesSet{series: []reads.Series{
		{TargetRevision: 7, ModelRun: newer, Values: valueAt(time.Date(2026, 9, 22, 23, 0, 0, 0, time.UTC))},
		{TargetRevision: 7, ModelRun: older, Values: valueAt(time.Date(2026, 9, 22, 1, 0, 0, 0, time.UTC))},
		{TargetRevision: 7, ModelRun: older.Add(-24 * time.Hour)},
	}}
	sept22 := forecast.CivilDate{Year: 2026, Month: time.September, Day: 22}

	revisions, dates := set.solarCoverage()

	if len(revisions) != 2 || len(dates) != 2 {
		t.Fatalf("queried pairs = %v %v, want the shared day and the zero date once each", revisions, dates)
	}
	for _, date := range []forecast.CivilDate{sept22, {}} {
		covering := set.coveringSolarDate(7, date)
		if len(covering) != 2 || covering[0] != &set.series[0] || covering[1] != &set.series[1] {
			t.Fatalf("series covering %+v = %v, want both runs with instants", date, covering)
		}
	}
	if covering := set.coveringSolarDate(8, sept22); len(covering) != 0 {
		t.Fatalf("another revision covers %d series, want none", len(covering))
	}
}
