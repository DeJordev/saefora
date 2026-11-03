package resolve

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
)

// expiringBudget replaces the three-second budget with one the test expires
// at a chosen point, so no wall-clock timing decides the outcome.
func expiringBudget(resolver *Resolver) (expire func()) {
	var cancel context.CancelFunc
	resolver.withBudget = func(ctx context.Context) (context.Context, context.CancelFunc) {
		var budget context.Context
		budget, cancel = context.WithCancel(ctx)
		return budget, cancel
	}
	return func() { cancel() }
}

var usablePopulation = locationexperience.Population{ID: "1", Name: "Noia", Point: galicianPoint}

func TestResolveReturnsAnAlreadyCancelledCallerWithoutRequests(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got, err := New(unusedPopulations(t), unusedItems(t)).Resolve(ctx, populationSelection("1"))

	if !errors.Is(err, context.Canceled) || got != (locationexperience.GeographicNameResolution{}) {
		t.Fatalf("Resolve() = %+v, %v; want zero, context.Canceled", got, err)
	}
}

func TestResolveReturnsAnExpiredCallerDeadlineWithoutRequests(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	got, err := New(unusedPopulations(t), unusedItems(t)).Resolve(ctx, ngbeSelection("7"))

	if !errors.Is(err, context.DeadlineExceeded) || got != (locationexperience.GeographicNameResolution{}) {
		t.Fatalf("Resolve() = %+v, %v; want zero, context.DeadlineExceeded", got, err)
	}
}

func TestResolveRefusesAnInvalidSelectionBeforeTheCallerContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := New(unusedPopulations(t), unusedItems(t)).Resolve(ctx, ngbeSelection("x"))

	if !errors.Is(err, locationexperience.ErrInvalidResolution) {
		t.Fatalf("Resolve() error = %v; want ErrInvalidResolution", err)
	}
}

func TestResolveCallerCancellationDiscardsALateSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	populations := populationsFunc(func(context.Context, string) (locationexperience.Population, error) {
		cancel()
		return usablePopulation, nil
	})

	got, err := New(populations, unusedItems(t)).Resolve(ctx, populationSelection("1"))

	if !errors.Is(err, context.Canceled) || errors.Is(err, locationexperience.ErrResolutionUnavailable) || got != (locationexperience.GeographicNameResolution{}) {
		t.Fatalf("Resolve() = %+v, %v; want zero, the caller's context.Canceled", got, err)
	}
}

func TestResolveCallerCancellationDominatesASourceFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	items := itemsFunc(func(ctx context.Context, _ string) (locationexperience.NGBEItem, error) {
		cancel()
		<-ctx.Done()
		return locationexperience.NGBEItem{}, errors.New("ngbe item unavailable: request")
	})

	got, err := New(unusedPopulations(t), items).Resolve(ctx, ngbeSelection("7"))

	if !errors.Is(err, context.Canceled) || errors.Is(err, locationexperience.ErrResolutionUnavailable) || got != (locationexperience.GeographicNameResolution{}) {
		t.Fatalf("Resolve() = %+v, %v; want zero, the caller's context.Canceled", got, err)
	}
}

func TestResolveInternalExpiryDiscardsALateSuccess(t *testing.T) {
	var expire func()
	populations := populationsFunc(func(context.Context, string) (locationexperience.Population, error) {
		expire()
		return usablePopulation, nil
	})
	resolver := New(populations, unusedItems(t))
	expire = expiringBudget(resolver)

	got, err := resolver.Resolve(context.Background(), populationSelection("1"))

	assertExpired(t, got, err)
}

func TestResolveInternalExpiryIsUnavailableNotACallerError(t *testing.T) {
	var expire func()
	items := itemsFunc(func(ctx context.Context, _ string) (locationexperience.NGBEItem, error) {
		expire()
		<-ctx.Done()
		return locationexperience.NGBEItem{}, ctx.Err()
	})
	resolver := New(unusedPopulations(t), items)
	expire = expiringBudget(resolver)

	got, err := resolver.Resolve(context.Background(), ngbeSelection("7"))

	assertExpired(t, got, err)
}

func TestResolveKeepsAnEarlierCallerDeadline(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	var requestDeadline time.Time
	populations := populationsFunc(func(ctx context.Context, _ string) (locationexperience.Population, error) {
		requestDeadline, _ = ctx.Deadline()
		return usablePopulation, nil
	})

	if _, err := New(populations, unusedItems(t)).Resolve(ctx, populationSelection("1")); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if !requestDeadline.Equal(deadline) {
		t.Fatalf("request deadline = %v, want the caller's %v", requestDeadline, deadline)
	}
}

func TestResolveOwnsAThreeSecondBudget(t *testing.T) {
	var requestDeadline time.Time
	var hasDeadline bool
	populations := populationsFunc(func(ctx context.Context, _ string) (locationexperience.Population, error) {
		requestDeadline, hasDeadline = ctx.Deadline()
		return usablePopulation, nil
	})

	before := time.Now()
	_, err := New(populations, unusedItems(t)).Resolve(context.Background(), populationSelection("1"))
	after := time.Now()

	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if !hasDeadline || requestDeadline.Before(before.Add(3*time.Second)) || requestDeadline.After(after.Add(3*time.Second)) {
		t.Fatalf("request deadline = %v (set %v), want three seconds after the resolution started", requestDeadline, hasDeadline)
	}
}

// assertExpired checks an internally expired resolution: unavailable, never
// mistaken for the caller's cancellation or deadline, and without a result.
func assertExpired(t *testing.T, got locationexperience.GeographicNameResolution, err error) {
	t.Helper()
	if !errors.Is(err, locationexperience.ErrResolutionUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Resolve() error = %v; want ErrResolutionUnavailable, not a caller context error", err)
	}
	if got != (locationexperience.GeographicNameResolution{}) {
		t.Fatalf("Resolve() result = %+v; want zero", got)
	}
}
