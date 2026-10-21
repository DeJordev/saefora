//go:build integration

package integration_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience/eligibility"
)

// Point-validation budget of the coordinate consultation: missing it calls for
// a new boundary access decision, not a silent change of this one.
const (
	eligibilityBudgetP50 = 100 * time.Millisecond
	eligibilityBudgetP95 = 250 * time.Millisecond
	// eligibilityConcurrency is the per-process evaluation limit.
	eligibilityConcurrency = 16
)

// BenchmarkLocationExperienceEligibilityLatency records point-validation
// p50/p95 through pgx with the pinned 2.3 MB boundary parameter, alone and
// with 16 concurrent validations, and fails over budget. It is evidence for
// the budget, not part of the gate: latency under emulated PostGIS depends on
// host load, so run it on demand on a quiet host with
// go test -tags=integration -run '^$' -bench LocationExperienceEligibilityLatency -benchtime=1x ./tests/integration/
func BenchmarkLocationExperienceEligibilityLatency(b *testing.B) {
	validator := eligibility.New(locationEligibilityPool(b))
	// The warm-up proves validity once and opens every pool connection the
	// concurrent sample uses, so the percentiles measure validation, not
	// connection establishment and first-statement preparation.
	measureValidations(b, validator, eligibilityConcurrency, 2)
	b.ResetTimer()
	for range b.N {
		for _, sample := range []struct {
			name             string
			workers, perEach int
		}{{"alone", 1, 40}, {"concurrent16", eligibilityConcurrency, 8}} {
			latencies := measureValidations(b, validator, sample.workers, sample.perEach)
			p50, p95 := percentile(latencies, 50), percentile(latencies, 95)
			b.ReportMetric(float64(p50.Microseconds())/1000, sample.name+"-p50-ms")
			b.ReportMetric(float64(p95.Microseconds())/1000, sample.name+"-p95-ms")
			if p50 > eligibilityBudgetP50 || p95 > eligibilityBudgetP95 {
				b.Errorf("eligibility %s p50=%s p95=%s exceeds budget p50<=%s p95<=%s",
					sample.name, p50, p95, eligibilityBudgetP50, eligibilityBudgetP95)
			}
		}
	}
}

// measureValidations runs workers goroutines, each validating perWorker
// interior points sequentially, and returns every call's latency.
func measureValidations(b *testing.B, validator *eligibility.Validator, workers, perWorker int) []time.Duration {
	b.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var (
		mu        sync.Mutex
		latencies []time.Duration
		failures  []error
		wg        sync.WaitGroup
	)
	for range workers {
		wg.Go(func() {
			for range perWorker {
				started := time.Now()
				result, err := validator.Validate(ctx, -8.5449, 42.8806)
				elapsed := time.Since(started)
				mu.Lock()
				latencies = append(latencies, elapsed)
				if err == nil && result.Outcome != eligibility.Inside {
					err = errors.New("interior point was not inside")
				}
				if err != nil {
					failures = append(failures, err)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(failures) > 0 {
		b.Fatalf("%d of %d validations failed, first: %v", len(failures), len(latencies), failures[0])
	}
	return latencies
}

func percentile(latencies []time.Duration, p int) time.Duration {
	sorted := slices.Clone(latencies)
	slices.Sort(sorted)
	return sorted[(len(sorted)*p+99)/100-1]
}
