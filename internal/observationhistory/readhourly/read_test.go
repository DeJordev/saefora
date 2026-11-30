package readhourly

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	history "github.com/DeJordev/saefora/internal/observationhistory"
)

func TestHoursRefusesNewWindowsWhenSaturatedAndServesArchived(t *testing.T) {
	day := time.Date(2024, 10, 27, 0, 0, 0, 0, time.UTC)
	stored := []history.HourlyMeasurement{{Instant: day.Add(time.Hour), Parameter: "PP_SUM_1.5m", Unit: "L/m2", Quality: 1}}
	archive := &fakeArchive{windows: map[time.Time][]history.HourlyMeasurement{day: stored}}
	source := &blockingSource{entered: make(chan struct{}), release: make(chan struct{})}
	reader := New(archive, source)

	var admitted sync.WaitGroup
	for index := range Capacity {
		admitted.Go(func() {
			if _, err := reader.Hours(context.Background(), 1, day.AddDate(0, 0, -1-index)); err != nil {
				t.Errorf("admitted retrieval failed: %v", err)
			}
		})
		<-source.entered
	}

	if _, err := reader.Hours(context.Background(), 1, day.AddDate(0, 0, -10)); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy while saturated, got %v", err)
	}
	if rows, err := reader.Hours(context.Background(), 1, day); err != nil || len(rows) != 1 {
		t.Fatalf("archived window must be served while saturated, got %v, %v", rows, err)
	}
	close(source.release)
	admitted.Wait()
	if source.calls() != Capacity {
		t.Fatalf("source called %d times, want %d", source.calls(), Capacity)
	}
	if _, err := reader.Hours(context.Background(), 1, day.AddDate(0, 0, -10)); err != nil {
		t.Fatalf("released capacity must admit a new retrieval, got %v", err)
	}
}

func TestHoursDistinguishesSourceFailureFromSaturation(t *testing.T) {
	reader := New(&fakeArchive{}, failingSource{})
	_, err := reader.Hours(context.Background(), 1, time.Date(2024, 10, 27, 0, 0, 0, 0, time.UTC))
	if !errors.Is(err, ErrSourceUnavailable) || errors.Is(err, ErrBusy) {
		t.Fatalf("expected a retryable source failure, got %v", err)
	}
}

func TestZeroReaderAdmitsNoRetrieval(t *testing.T) {
	reader := Reader{archive: &fakeArchive{}, source: failingSource{}}
	if _, err := reader.Hours(context.Background(), 1, time.Date(2024, 10, 27, 0, 0, 0, 0, time.UTC)); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
}

type fakeArchive struct {
	mu      sync.Mutex
	windows map[time.Time][]history.HourlyMeasurement
}

func (a *fakeArchive) LoadHours(_ context.Context, _ int32, date time.Time) ([]history.HourlyMeasurement, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rows, found := a.windows[date]
	return rows, found, nil
}

func (a *fakeArchive) SaveHours(_ context.Context, _ int32, date time.Time, rows []history.HourlyMeasurement) ([]history.HourlyMeasurement, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.windows == nil {
		a.windows = map[time.Time][]history.HourlyMeasurement{}
	}
	a.windows[date] = rows
	return rows, nil
}

type blockingSource struct {
	mu      sync.Mutex
	count   int
	entered chan struct{}
	release chan struct{}
}

func (s *blockingSource) Hourly(ctx context.Context, _ int32, _ time.Time) ([]history.HourlyMeasurement, error) {
	s.mu.Lock()
	s.count++
	s.mu.Unlock()
	select {
	case s.entered <- struct{}{}:
	case <-s.release:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-s.release:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *blockingSource) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

type failingSource struct{}

func (failingSource) Hourly(context.Context, int32, time.Time) ([]history.HourlyMeasurement, error) {
	return nil, errors.New("provider returned 503")
}
