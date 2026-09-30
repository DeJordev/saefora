//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

func replacement(routeID uuid.UUID, number int, state publication.RouteState) publication.PromoteInput {
	in := promotion(routeID, number, "editora")
	in.Observed = state
	return in
}

// publishFirst stages and publishes revision 1 of routeID.
func (f stagingFixture) publishFirst(t *testing.T, routeID uuid.UUID) publication.Result {
	t.Helper()
	f.stage(t, routeID, 1)
	first, err := f.publisher(time.Now()).Promote(context.Background(), promotion(routeID, 1, "editora"))
	if err != nil {
		t.Fatalf("publish revision 1: %v", err)
	}
	return first
}

// derivePointCorrection edits approved revision 1 of routeID into revision 2
// whose evaluation points select other track vertices, and approves it.
func derivePointCorrection(t *testing.T, f stagingFixture, routeID uuid.UUID) {
	t.Helper()
	points := []drafts.PointSelection{{GPXIndex: 1}, {GPXIndex: 2}, {GPXIndex: 3}}
	if _, err := f.drafts.Edit(context.Background(), drafts.EditInput{RouteID: routeID, RevisionNumber: 1, Points: &points}); err != nil {
		t.Fatalf("derive point correction: %v", err)
	}
	f.approve(t, routeID, 2)
}

// deriveGeometryCorrection imports a slightly shifted track of slot, resolves
// it as a new revision of routeID and approves that revision 2.
func deriveGeometryCorrection(t *testing.T, f stagingFixture, routeID uuid.UUID, slot int) {
	t.Helper()
	ctx := context.Background()
	shifted := strings.Replace(string(reviewInteriorGPX(slot)), `creator="review"`, `creator="review-corrected"`, 1)
	shifted = strings.ReplaceAll(shifted, fmt.Sprintf(`lon="%.6f"`, -7.95), fmt.Sprintf(`lon="%.6f"`, -7.9501))
	imported := f.importReady(t, []byte(shifted))
	uc := duplicates.NewUseCase(f.store, f.store)
	report, err := uc.Detect(ctx, imported.RouteID, imported.RevisionNumber)
	if err != nil {
		t.Fatalf("detect geometry correction: %v", err)
	}
	in := duplicates.ResolutionInput{
		SourceRouteID: imported.RouteID, SourceRevisionNumber: imported.RevisionNumber,
		DecisionKind: duplicates.DecisionKindExistingRoute, Actor: "editora", DecidedAt: reviewTime, TargetRouteID: &routeID,
	}
	for _, c := range report.Candidates {
		in.CandidateRouteIDs = append(in.CandidateRouteIDs, c.RouteID)
		in.CandidateRevisionIDs = append(in.CandidateRevisionIDs, c.MatchedRevisionIDs...)
	}
	res, err := uc.Resolve(ctx, in)
	if err != nil || *res.NewRevisionNumber != 2 {
		t.Fatalf("resolve geometry correction into route: %+v, %v", res, err)
	}
	f.approve(t, routeID, 2)
}

// replacedRevisionOf returns the revision number that routeID's publication
// of revision number replaced, zero for a first publication.
func replacedRevisionOf(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID, number int) int {
	t.Helper()
	var replaced int
	err := pool.QueryRow(context.Background(), `
		SELECT COALESCE(old.revision_number, 0)
		FROM route_publication_decisions d
		JOIN route_revisions r ON r.id = d.route_revision_id
		LEFT JOIN route_revisions old ON old.id = d.replaced_revision_id
		WHERE r.route_id = $1 AND r.revision_number = $2`, routeID, number).Scan(&replaced)
	if err != nil {
		t.Fatalf("read replaced revision of %d: %v", number, err)
	}
	return replaced
}

func TestRouteCatalogReplacement_SwitchesOnlyOnExplicitPublish(t *testing.T) {
	f := newStagingFixture(t)
	for _, tc := range []struct {
		name         string
		slot         int
		derive       func(*testing.T, stagingFixture, uuid.UUID)
		sharedTarget bool
	}{
		{"text-only correction", 46, deriveApprovedRevision2, true},
		{"point correction", 47, derivePointCorrection, false},
		{"geometry correction", 48, func(t *testing.T, f stagingFixture, id uuid.UUID) { deriveGeometryCorrection(t, f, id, 48) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			routeID := f.importApproved(t, tc.slot)
			first := f.publishFirst(t, routeID)
			tc.derive(t, f, routeID)
			staged := f.stage(t, routeID, 2)

			// Preparing the new revision leaves the old public result usable.
			assertPublicRevisionNumber(t, f.pool, routeID, 1)
			assertRegisteredOnce(t, f.pool, first.Targets)

			got, err := f.publisher(time.Now()).Promote(context.Background(), replacement(routeID, 2, publication.RouteState{PublicRevision: 1}))
			if err != nil || !slices.Equal(got.Targets, staged) || got.Replaced == nil || *got.Replaced != (publication.Replaced{RevisionNumber: 1, Retired: true}) {
				t.Fatalf("replace = %+v, %v", got, err)
			}
			assertPublicRevisionNumber(t, f.pool, routeID, 2)
			if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 2 || decisions[1].id != got.Decision.ID || replacedRevisionOf(t, f.pool, routeID, 2) != 1 {
				t.Fatalf("decisions = %+v", decisions)
			}
			assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
			assertKeysInactive(t, f.pool, routeID, 1, 3)
			assertRegisteredOnce(t, f.pool, got.Targets)
			shared := slices.EqualFunc(first.Targets, got.Targets, func(a, b staging.Target) bool { return a.TargetRevision == b.TargetRevision })
			if shared != tc.sharedTarget {
				t.Fatalf("targets shared = %v, want %v: old %+v new %+v", shared, tc.sharedTarget, first.Targets, got.Targets)
			}
		})
	}
}

func TestRouteCatalogReplacement_RetirementFailureKeepsTheNewPublication(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 49)
	first := f.publishFirst(t, routeID)
	deriveApprovedRevision2(t, f, routeID)
	f.stage(t, routeID, 2)
	outage := &faultingRegistry{Registry: f.registry, failKey: first.Targets[1].SourceReference}
	at := time.Now()
	faulted := publication.NewUseCase(f.store, staging.NewUseCase(f.store, outage, func() time.Time { return at }), func() time.Time { return at })

	got, err := faulted.Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1}))
	if !errors.Is(err, publication.ErrRetirementPending) || strings.Contains(err.Error(), "injected") || got.Replaced == nil || got.Replaced.Retired {
		t.Fatalf("replace with a deactivation outage = %+v, %v", got, err)
	}
	assertPublicRevisionNumber(t, f.pool, routeID, 2)
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "pending", attempts: 1, outcomes: []string{"deactivated", "", "deactivated"}})

	// The same command resumes only the pending reference and records no
	// second decision.
	again, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1}))
	if err != nil || again.Decision != got.Decision || !again.Replaced.Retired {
		t.Fatalf("repeat = %+v, %v", again, err)
	}
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 2 {
		t.Fatalf("decisions = %+v, want two", decisions)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 2, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
	assertKeysInactive(t, f.pool, routeID, 1, 3)
	assertRegisteredOnce(t, f.pool, again.Targets)
}

func TestRouteCatalogReplacement_RestoresAWithdrawnRouteWithANewRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 50)
	first := f.publishFirst(t, routeID)
	withdrawn := f.withdrawWithPartialRetirement(t, routeID, first)

	// Replaying the withdrawn revision's decision cannot restore it.
	if _, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 1, withdrawn)); !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("replay withdrawn revision: %v, want ErrWrongState", err)
	}

	deriveApprovedRevision2(t, f, routeID)
	f.stage(t, routeID, 2)
	got, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 2, withdrawn))
	if err != nil || got.RouteID != routeID || got.Replaced == nil || *got.Replaced != (publication.Replaced{RevisionNumber: 1, Retired: true}) {
		t.Fatalf("restore = %+v, %v", got, err)
	}
	f.assertObserved(t, routeID, publication.RouteState{PublicRevision: 2})
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 2 || decisions[0].id != first.Decision.ID || replacedRevisionOf(t, f.pool, routeID, 2) != 1 {
		t.Fatalf("decisions = %+v", decisions)
	}
	// The restoration resumed the withdrawal's retirement instead of resetting it.
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 2, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
	assertRegisteredOnce(t, f.pool, got.Targets)
}

// withdrawWithPartialRetirement seeds the state a withdrawal with a failed
// retirement leaves: routeID hidden, its pointer kept on revision 1, and revision 1's
// retirement pending after an attempt that could not deactivate point 1.
// It returns the observed withdrawn state.
func (f stagingFixture) withdrawWithPartialRetirement(t *testing.T, routeID uuid.UUID, first publication.Result) publication.RouteState {
	t.Helper()
	mustExec(t, f.pool, `UPDATE routes SET withdrawn_at = now() WHERE id = $1`, routeID)
	f.releaseStaging(t, routeID, 1)
	outage := &faultingRegistry{Registry: f.registry, failKey: first.Targets[1].SourceReference}
	key := staging.RevisionKey{RouteID: routeID, RevisionNumber: 1}
	if _, err := staging.NewUseCase(f.store, outage, time.Now).RetireReleased(context.Background(), key); !errors.Is(err, staging.ErrRetirementPending) {
		t.Fatalf("seed partial withdrawal retirement: %v", err)
	}
	withdrawn := publication.RouteState{PublicRevision: 1, Withdrawn: true}
	f.assertObserved(t, routeID, withdrawn)
	return withdrawn
}

func (f stagingFixture) assertObserved(t *testing.T, routeID uuid.UUID, want publication.RouteState) {
	t.Helper()
	if state, err := f.publisher(time.Now()).Observe(context.Background(), routeID); err != nil || state != want {
		t.Fatalf("Observe = %+v, %v; want %+v", state, err, want)
	}
}
