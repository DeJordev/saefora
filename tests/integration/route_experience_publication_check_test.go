//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

func assertPublicationState(t *testing.T, name string, checker *publicroute.EvaluationUseCase, routeID uuid.UUID, expected publicroute.RevisionID, want publicroute.PublicationState) {
	t.Helper()
	got, err := checker.CheckPublication(context.Background(), routeID, expected)
	if err != nil || got != want {
		t.Errorf("%s: state = %v, %v; want %v", name, got, err, want)
	}
}

// replaceWithPointCorrection publishes revision 2 of routeID, whose points
// and targets differ while its public text stays identical. edit2, when
// given, edits draft revision 2 before its approval.
func (f stagingFixture) replaceWithPointCorrection(t *testing.T, routeID uuid.UUID, edit2 func()) {
	t.Helper()
	points := []drafts.PointSelection{{GPXIndex: 1}, {GPXIndex: 2}, {GPXIndex: 3}}
	if _, err := f.drafts.Edit(context.Background(), drafts.EditInput{RouteID: routeID, RevisionNumber: 1, Points: &points}); err != nil {
		t.Fatalf("derive point correction: %v", err)
	}
	if edit2 != nil {
		edit2()
	}
	f.approve(t, routeID, 2)
	f.stage(t, routeID, 2)
	if _, err := f.publisher(time.Now()).Promote(context.Background(), replacement(routeID, 2, publication.RouteState{PublicRevision: 1})); err != nil {
		t.Fatalf("replace with revision 2: %v", err)
	}
}

func TestRouteExperienceInput_CheckPublicationFollowsReplacementAndWithdrawal(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	checker := publicroute.NewEvaluationUseCase(f.store, time.Now)
	routeID, _ := f.publishEvaluationInputTrack(t, 20, nil)
	first, err := checker.GetEvaluationInput(ctx, routeID)
	if err != nil {
		t.Fatalf("read revision 1 input: %v", err)
	}
	assertPublicationState(t, "stable", checker, routeID, first.RevisionID, publicroute.PublicationUnchanged)

	f.replaceWithPointCorrection(t, routeID, nil)
	assertPublicationState(t, "replaced with identical text", checker, routeID, first.RevisionID, publicroute.PublicationReplaced)
	second, err := checker.GetEvaluationInput(ctx, routeID)
	if err != nil || second.RevisionID == first.RevisionID || second.Route.Name != first.Route.Name {
		t.Fatalf("new input = revision %d name %+v, %v; want another revision with identical text", second.RevisionID, second.Route.Name, err)
	}
	assertEvaluationVertices(t, second.Route, 1, 2, 3)
	assertPublicationState(t, "new revision", checker, routeID, second.RevisionID, publicroute.PublicationUnchanged)

	// A deactivation outage leaves retirement pending; withdrawal wins at once.
	if _, err := f.outageWithdrawer(time.Now(), staging.SourceReference(routeID, 2, 0)).Withdraw(ctx, withdrawal(routeID, 2)); !errors.Is(err, publication.ErrRetirementPending) {
		t.Fatalf("withdraw with a deactivation outage: %v, want retirement pending", err)
	}
	assertPublicationState(t, "withdrawn", checker, routeID, second.RevisionID, publicroute.PublicationUnavailable)
	assertPublicationState(t, "withdrawn after replacement", checker, routeID, first.RevisionID, publicroute.PublicationUnavailable)
}

func TestRouteExperienceInput_CheckPublicationJudgesEachInstant(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	setExpiry := func(routeID uuid.UUID, number int) {
		edit := drafts.EditInput{RouteID: routeID, RevisionNumber: number, PermissionExpiresAt: drafts.Set(expires)}
		if _, err := f.drafts.Edit(ctx, edit); err != nil {
			t.Fatalf("set permission expiry of revision %d: %v", number, err)
		}
	}
	expiring, _ := f.publishEvaluationInputTrack(t, 21, func(routeID uuid.UUID) { setExpiry(routeID, 1) })
	expiringRevision := publicRevisionID(t, f.pool, expiring)
	replaced, _ := f.publishEvaluationInputTrack(t, 22, nil)
	replacedRevision := publicRevisionID(t, f.pool, replaced)
	f.replaceWithPointCorrection(t, replaced, func() { setExpiry(replaced, 2) })
	unpublished := f.importEvaluationInputTrack(t, 23, nil)

	for _, tc := range []struct {
		name     string
		routeID  uuid.UUID
		expected publicroute.RevisionID
		at       time.Time
		want     publicroute.PublicationState
	}{
		{"absent route", uuid.New(), expiringRevision, expires, publicroute.PublicationUnavailable},
		{"approved but unpublished", unpublished, expiringRevision, expires, publicroute.PublicationUnavailable},
		{"just before expiry", expiring, expiringRevision, expires.Add(-time.Microsecond), publicroute.PublicationUnchanged},
		{"at expiry", expiring, expiringRevision, expires, publicroute.PublicationUnavailable},
		{"after expiry", expiring, expiringRevision, expires.Add(time.Hour), publicroute.PublicationUnavailable},
		{"eligible replacement", replaced, replacedRevision, expires.Add(-time.Microsecond), publicroute.PublicationReplaced},
		{"expired replacement", replaced, replacedRevision, expires, publicroute.PublicationUnavailable},
	} {
		assertPublicationState(t, tc.name, publicroute.NewEvaluationUseCase(f.store, func() time.Time { return tc.at }), tc.routeID, tc.expected, tc.want)
	}
}

func TestRouteExperienceInput_CheckPublicationCancelsPoolWaitWithoutState(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store := postgres.NewStore(occupiedPublicDetailPool(t, ctx))
	bounded, stop := context.WithTimeout(ctx, 200*time.Millisecond)
	defer stop()

	got, err := publicroute.NewEvaluationUseCase(store, time.Now).CheckPublication(bounded, uuid.New(), 1)
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, publicroute.ErrStorageFailure) || got != 0 {
		t.Fatalf("state = %v, err = %v; want no state and a storage failure caused by the deadline", got, err)
	}
	if ctx.Err() != nil {
		t.Fatalf("check outlived the caller's deadline: %v", ctx.Err())
	}
}
