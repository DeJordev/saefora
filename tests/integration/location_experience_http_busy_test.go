//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// TestLocationExperienceHTTPRefusesSaturatedNumericMissesAsBusy holds four
// numeric misses in the provider: a fifth distinct miss is busy while a
// cached point is still served, and a cancelled miss frees its slot.
func TestLocationExperienceHTTPRefusesSaturatedNumericMissesAsBusy(t *testing.T) {
	api := startLocationAPI(t)
	api.assertReady(t, api.mustConsult(t, santiago, 2), santiago, 2)
	misses := []lonLat{{-7.70, 42.70}, {-7.70, 42.72}, {-7.70, 42.74}, {-7.70, 42.76}, {-7.70, 42.78}, {-7.70, 42.80}}
	api.fixture.answer(numericBlocking, solarReady)
	held := api.holdMisses(t, misses[:4])

	busy := api.mustConsult(t, misses[4], 2)
	if busy.status != http.StatusServiceUnavailable || locationCode(t, busy) != "busy" || api.fixture.numericCalls.Load() != 5 {
		t.Fatalf("fifth miss = %d %s with %d numeric calls, want 503 busy without a fetch", busy.status, busy.body, api.fixture.numericCalls.Load())
	}
	api.assertReady(t, api.mustConsult(t, santiago, 4), santiago, 4)

	held[0].cancel()
	waitFor(t, api.fixture.ended, "the cancelled miss to end upstream")
	admitted := api.consultWhenAdmitted(t, misses[4])
	api.fixture.releaseBlocked()
	if result := <-held[0].result; !errors.Is(result.err, context.Canceled) {
		t.Fatalf("cancelled miss = %+v, want the caller's cancellation", result)
	}
	for i, miss := range held[1:] {
		api.assertReady(t, awaitConsult(t, miss.result), misses[i+1], 2)
	}
	api.assertReady(t, awaitConsult(t, admitted), misses[4], 2)
	api.fixture.answer(numericReady, solarReady)
	api.assertReady(t, api.mustConsult(t, misses[5], 2), misses[5], 2)
	if numeric, solar := api.fixture.numericCalls.Load(), api.fixture.solarCalls.Load(); numeric != 7 || solar != 6 {
		t.Fatalf("numeric=%d solar=%d, want 7 fetches and a solar call for each answered miss", numeric, solar)
	}
}

type consultResult struct {
	response locationResponse
	err      error
}

type heldMiss struct {
	cancel context.CancelFunc
	result chan consultResult
}

// awaitConsult returns the response a released consultation answers.
func awaitConsult(t *testing.T, result <-chan consultResult) locationResponse {
	t.Helper()
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("released consultation: %v", got.err)
		}
		return got.response
	case <-time.After(20 * time.Second):
		t.Fatal("consultation did not answer after release")
		return locationResponse{}
	}
}

// holdMisses starts one consultation per point and returns once the
// provider holds each numeric fetch.
func (a *locationAPI) holdMisses(t *testing.T, points []lonLat) []heldMiss {
	t.Helper()
	held := make([]heldMiss, len(points))
	for i, point := range points {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		t.Cleanup(cancel)
		held[i] = heldMiss{cancel: cancel, result: a.consultAsync(ctx, point)}
	}
	for range points {
		waitFor(t, a.fixture.arrived, "a held numeric fetch")
	}
	return held
}

func (a *locationAPI) consultAsync(ctx context.Context, point lonLat) chan consultResult {
	result := make(chan consultResult, 1)
	go func() {
		response, err := a.consult(ctx, point, 2)
		result <- consultResult{response, err}
	}()
	return result
}

// consultWhenAdmitted repeats the consultation while it is refused as busy,
// because the released slot returns only after the cancelled fetch unwinds,
// and returns the attempt the provider received. Each refusal is a real
// request; the deadline bounds the wait.
func (a *locationAPI) consultWhenAdmitted(t *testing.T, point lonLat) chan consultResult {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		result := a.consultAsync(context.Background(), point)
		select {
		case <-a.fixture.arrived:
			return result
		case got := <-result:
			if got.err != nil || got.response.status != http.StatusServiceUnavailable {
				t.Fatalf("waiting for admission: %+v", got)
			}
		case <-deadline:
			t.Fatal("a cancelled miss never released its numeric slot")
		}
	}
}

func waitFor(t *testing.T, signal <-chan string, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}
