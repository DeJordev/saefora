package syncdaily

import (
	"context"
	"errors"
	"testing"
	"time"

	history "github.com/DeJordev/saefora/internal/observationhistory"
)

type source struct {
	from, through time.Time
	err           error
}

func (*source) Stations(context.Context) ([]history.Station, error) {
	return []history.Station{{ID: 10124}}, nil
}

func (s *source) Daily(_ context.Context, _ []int32, from, through time.Time) ([]history.Measurement, error) {
	s.from, s.through = from, through
	return nil, s.err
}

type archive struct {
	last   time.Time
	writes int
}

func (*archive) SaveStations(context.Context, []history.Station) error { return nil }
func (a *archive) Progress(context.Context, []int32) (map[int32]time.Time, error) {
	return map[int32]time.Time{10124: a.last}, nil
}
func (a *archive) SaveDaily(context.Context, []int32, time.Time, []history.Measurement) error {
	a.writes++
	return nil
}

func TestSyncRevisitsRecentDaysWithoutWritingOnSourceFailure(t *testing.T) {
	s := &source{err: errors.New("provider offline")}
	a := &archive{last: time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)}
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if err := Run(context.Background(), s, a, now); !errors.Is(err, s.err) {
		t.Fatalf("got %v, want provider failure", err)
	}
	if s.from.Format(time.DateOnly) != "2026-10-26" || s.through.Format(time.DateOnly) != "2026-11-29" || a.writes != 0 {
		t.Fatalf("requested %v through %v with %d writes", s.from, s.through, a.writes)
	}
}
