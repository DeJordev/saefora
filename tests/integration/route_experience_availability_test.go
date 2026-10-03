//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/platform/database"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience/availability"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

// Track slots owned by the availability proofs, apart from every other
// integration test's tracks.
const (
	availabilitySlotStable = 40 + iota
	availabilitySlotExpiring
	availabilitySlotReplaced
	availabilitySlotWithdrawn
	availabilitySlotDraft
	availabilitySlotCaddyCurrent
	availabilitySlotCaddyReplaced
	availabilitySlotCaddyWithdrawn
	availabilitySlotCaddyExpiring
	availabilitySlotCaddyNew
)

// availabilityEvaluatedSlot is the evaluated-route track slot of the
// token-parity proof.
const availabilityEvaluatedSlot = 30

// availabilityCheck answers availability checks over the real store at the
// instant *at, as the production composition does with the wall clock.
func availabilityCheck(store availability.Reader, key [publicationtoken.KeySize]byte, at *time.Time, logs *bytes.Buffer) availability.Handler {
	return availability.NewHandler(store, publicationtoken.NewSigner(key), func() time.Time { return *at }, slog.New(slog.NewJSONHandler(logs, nil)))
}

// checkAvailability asks check about routeID from a loopback peer and
// returns the status and token.
func checkAvailability(t *testing.T, check http.Handler, routeID uuid.UUID) (int, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, availability.Path+"?route="+routeID.String(), nil)
	request.RemoteAddr = "127.0.0.1:41000"
	recorder := httptest.NewRecorder()
	check.ServeHTTP(recorder, request)
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	token := recorder.Header().Get(availability.TokenHeader)
	if recorder.Code != http.StatusNoContent && token != "" {
		t.Fatalf("status %d carries a token", recorder.Code)
	}
	return recorder.Code, token
}

func expectedToken(t *testing.T, key [publicationtoken.KeySize]byte, routeID uuid.UUID, revision publicroute.RevisionID) string {
	t.Helper()
	token, err := publicationtoken.NewSigner(key).Token(routeID, revision)
	if err != nil {
		t.Fatalf("sign expected token: %v", err)
	}
	return token
}

func TestRouteExperienceAvailability_FollowsPublicationAtOnce(t *testing.T) {
	f := newStagingFixture(t)
	key := signingKey(t)
	now := time.Now()
	var logs bytes.Buffer
	check := availabilityCheck(f.store, key, &now, &logs)
	stable, _ := f.publishEvaluationInputTrack(t, availabilitySlotStable, nil)
	replaced, _ := f.publishEvaluationInputTrack(t, availabilitySlotReplaced, nil)
	withdrawn, _ := f.publishEvaluationInputTrack(t, availabilitySlotWithdrawn, nil)
	draft := f.importEvaluationInputTrack(t, availabilitySlotDraft, nil)
	firstReplaced := publicRevisionID(t, f.pool, replaced)

	assertAvailable(t, "published", check, stable, expectedToken(t, key, stable, publicRevisionID(t, f.pool, stable)))
	assertAvailable(t, "before replacement", check, replaced, expectedToken(t, key, replaced, firstReplaced))
	assertUnavailableRoute(t, "absent", check, uuid.New())
	assertUnavailableRoute(t, "approved draft", check, draft)

	f.replaceWithPointCorrection(t, replaced, nil)
	secondReplaced := publicRevisionID(t, f.pool, replaced)
	if secondReplaced == firstReplaced {
		t.Fatal("replacement kept the public revision")
	}
	assertAvailable(t, "after replacement", check, replaced, expectedToken(t, key, replaced, secondReplaced))

	assertAvailable(t, "before withdrawal", check, withdrawn, expectedToken(t, key, withdrawn, publicRevisionID(t, f.pool, withdrawn)))
	if _, err := f.publisher(time.Now()).Withdraw(context.Background(), withdrawal(withdrawn, 1)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	assertUnavailableRoute(t, "after withdrawal", check, withdrawn)
	if logs.Len() != 0 {
		t.Errorf("routine availability logged %q", logs.String())
	}
}

func TestRouteExperienceAvailability_JudgesExactPermissionExpiry(t *testing.T) {
	f := newStagingFixture(t)
	key := signingKey(t)
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	expiring, _ := f.publishEvaluationInputTrack(t, availabilitySlotExpiring, func(routeID uuid.UUID) {
		f.editDraft(t, routeID, 1, drafts.EditInput{PermissionExpiresAt: drafts.Set(expires)})
	})
	want := expectedToken(t, key, expiring, publicRevisionID(t, f.pool, expiring))
	var at time.Time
	var logs bytes.Buffer
	check := availabilityCheck(f.store, key, &at, &logs)

	at = expires.Add(-time.Microsecond)
	assertAvailable(t, "just before expiry", check, expiring, want)
	at = expires
	assertUnavailableRoute(t, "at expiry", check, expiring)
	at = expires.Add(time.Hour)
	assertUnavailableRoute(t, "after expiry", check, expiring)
}

// TestRouteExperienceAvailability_SignsLikeTheJointOperation proves the
// check and the public evaluation name a publication with the same token
// when both sign with the shared key over the same store.
func TestRouteExperienceAvailability_SignsLikeTheJointOperation(t *testing.T) {
	f := newStagingFixture(t)
	key := signingKey(t)
	routeID, targets := f.publishEvaluatedRoute(t, availabilityEvaluatedSlot, 180)
	first := promoteEvaluationRun(t, f.pool, 5, targets...)
	var logs bytes.Buffer
	api := evaluationAPI(t, f, &first, key, &logs)
	now := time.Now()
	check := availabilityCheck(f.store, key, &now, &logs)

	code, body, raw := getEvaluation(t, api, routeID)
	if code != http.StatusOK {
		t.Fatalf("evaluation: %d %s, want 200", code, raw)
	}
	status, token := checkAvailability(t, check, routeID)
	if status != http.StatusNoContent || token != body["publicationToken"] {
		t.Fatalf("check %d token %q, want 204 with the evaluation's %v", status, token, body["publicationToken"])
	}
}

func TestRouteExperienceAvailability_FailsVerificationWhenTheDatabaseFails(t *testing.T) {
	pool, err := database.NewPool(context.Background(), unreachableDatabaseURL(t))
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(pool.Close)
	now := time.Now()
	var logs bytes.Buffer
	check := availabilityCheck(postgres.NewStore(pool), signingKey(t), &now, &logs)

	if status, _ := checkAvailability(t, check, uuid.New()); status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 rather than absence", status)
	}
	if !bytes.Contains(logs.Bytes(), []byte("route availability verification failed")) {
		t.Fatalf("expected one verification log, got %q", logs.String())
	}
}

func TestRouteExperienceAvailability_FailsVerificationAtItsOwnDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	now := time.Now()
	var logs bytes.Buffer
	check := availabilityCheck(postgres.NewStore(occupiedPublicDetailPool(t, ctx)), signingKey(t), &now, &logs)

	started := time.Now()
	status, _ := checkAvailability(t, check, uuid.New())

	if status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 at the owned deadline", status)
	}
	if elapsed := time.Since(started); elapsed < 5*time.Second || elapsed > 7*time.Second {
		t.Fatalf("answered after %s, want the five-second budget", elapsed)
	}
}

func assertAvailable(t *testing.T, name string, check http.Handler, routeID uuid.UUID, want string) {
	t.Helper()
	status, token := checkAvailability(t, check, routeID)
	if status != http.StatusNoContent || token != want {
		t.Errorf("%s: %d token %q, want 204 with %q", name, status, token, want)
	}
}

func assertUnavailableRoute(t *testing.T, name string, check http.Handler, routeID uuid.UUID) {
	t.Helper()
	if status, _ := checkAvailability(t, check, routeID); status != http.StatusNotFound {
		t.Errorf("%s: %d, want 404", name, status)
	}
}
