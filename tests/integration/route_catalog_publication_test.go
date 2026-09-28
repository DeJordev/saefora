//go:build integration

package integration_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// publicationFixture stages approved revisions through the real registry and
// promotes them through the real PostgreSQL store.
type publicationFixture struct {
	stagingFixture
}

func newPublicationFixture(t *testing.T) publicationFixture {
	t.Helper()
	return publicationFixture{stagingFixture: newStagingFixture(t)}
}

func (f publicationFixture) publisher(now time.Time) *publication.UseCase {
	return publication.NewUseCase(f.store, func() time.Time { return now })
}

// stage stages revision number of routeID and returns its ready targets.
func (f publicationFixture) stage(t *testing.T, routeID uuid.UUID, number int) []staging.Target {
	t.Helper()
	result, err := f.useCase(time.Now()).Stage(context.Background(), staging.StageInput{RouteID: routeID, RevisionNumber: number})
	if err != nil {
		t.Fatalf("stage revision %d: %v", number, err)
	}
	return result.Targets
}

func promotion(routeID uuid.UUID, number int, actor string) publication.PromoteInput {
	return publication.PromoteInput{RouteID: routeID, RevisionNumber: number, Actor: actor}
}

// publicationDecision is one stored publication decision row.
type publicationDecision struct {
	id        int64
	revision  int
	outcome   string
	actor     string
	decidedAt time.Time
}

func publicationDecisions(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) []publicationDecision {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT d.id, r.revision_number, d.outcome, d.actor, d.decided_at
		FROM route_publication_decisions d
		JOIN route_revisions r ON r.id = d.route_revision_id AND r.route_id = d.route_id
		WHERE d.route_id = $1
		ORDER BY d.id`, routeID)
	if err != nil {
		t.Fatalf("query publication decisions: %v", err)
	}
	defer rows.Close()
	var decisions []publicationDecision
	for rows.Next() {
		var d publicationDecision
		if err := rows.Scan(&d.id, &d.revision, &d.outcome, &d.actor, &d.decidedAt); err != nil {
			t.Fatalf("scan publication decision: %v", err)
		}
		decisions = append(decisions, d)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read publication decisions: %v", err)
	}
	return decisions
}

// assertStillPrivate proves that routeID has neither a public revision nor a
// publication decision.
func assertStillPrivate(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) {
	t.Helper()
	assertNoPublicRevision(t, pool, routeID)
	if decisions := publicationDecisions(t, pool, routeID); len(decisions) != 0 {
		t.Fatalf("private route has publication decisions %+v", decisions)
	}
}

func TestRouteCatalogPublication_PromotesFullyStagedRevision(t *testing.T) {
	f := newPublicationFixture(t)
	for _, tc := range []struct {
		slot     int
		vertices []int
	}{{slot: 31, vertices: []int{0, 2, 4}}, {slot: 32, vertices: []int{0, 1, 2, 3, 4}}} {
		routeID := f.importApproved(t, tc.slot, tc.vertices...)
		staged := f.stage(t, routeID, 1)
		at := time.Now().UTC().Truncate(time.Microsecond)

		got, err := f.publisher(at).Promote(context.Background(), promotion(routeID, 1, "editora"))
		if err != nil {
			t.Fatalf("%d points: Promote: %v", len(tc.vertices), err)
		}

		if len(got.Targets) != len(tc.vertices) || !slices.Equal(got.Targets, staged) {
			t.Fatalf("%d points: targets = %+v, want staged %+v", len(tc.vertices), got.Targets, staged)
		}
		if !got.Decision.DecidedAt.Equal(at) || got.Decision.Actor != "editora" || got.Decision.ID <= 0 {
			t.Fatalf("%d points: decision = %+v, want editora at %v", len(tc.vertices), got.Decision, at)
		}
		assertPublicRevisionNumber(t, f.pool, routeID, 1)
		want := []publicationDecision{{id: got.Decision.ID, revision: 1, outcome: "published", actor: "editora", decidedAt: at}}
		if decisions := publicationDecisions(t, f.pool, routeID); !equalDecisions(decisions, want) {
			t.Fatalf("%d points: decisions = %+v, want %+v", len(tc.vertices), decisions, want)
		}
		if state := f.state(t, routeID, 1); state != "approved" {
			t.Fatalf("%d points: editorial state = %s, want approved", len(tc.vertices), state)
		}
		// Promotion never touched the registry: each key keeps its one active association.
		assertRegisteredOnce(t, f.pool, got.Targets)
	}
}

func equalDecisions(got, want []publicationDecision) bool {
	return slices.EqualFunc(got, want, func(a, b publicationDecision) bool {
		return a.id == b.id && a.revision == b.revision && a.outcome == b.outcome && a.actor == b.actor && a.decidedAt.Equal(b.decidedAt)
	})
}

func TestRouteCatalogPublication_KeepsIneligibleRevisionsPrivate(t *testing.T) {
	f := newPublicationFixture(t)
	ctx := context.Background()

	validated := f.importReady(t, reviewInteriorGPX(14)).RouteID
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: validated, RevisionNumber: 1, Actor: "editora", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	unstaged := f.importApproved(t, 15)
	cancelled := f.importApproved(t, 16)
	f.stage(t, cancelled, 1)
	if _, err := f.useCase(time.Now()).Cancel(ctx, cancelRevision(cancelled, 1)); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	corrupt := f.importApproved(t, 17)
	f.stage(t, corrupt, 1)
	mustExec(t, f.pool, `
		UPDATE route_target_references SET latitude = latitude + 0.001
		WHERE ordinal = 1 AND route_revision_id =
			(SELECT id FROM route_revisions WHERE route_id = $1 AND revision_number = 1)`, corrupt)

	for _, tc := range []struct {
		name    string
		routeID uuid.UUID
		want    error
	}{
		{"validated", validated, publication.ErrWrongState},
		{"approved but never staged", unstaged, publication.ErrNotStaged},
		{"cancelled staging", cancelled, publication.ErrStagingClosed},
		{"reference disagrees with its frozen point", corrupt, publication.ErrCorruptData},
	} {
		if _, err := f.publisher(time.Now()).Promote(ctx, promotion(tc.routeID, 1, "editora")); !errors.Is(err, tc.want) {
			t.Errorf("%s: Promote = %v, want %v", tc.name, err, tc.want)
		}
		assertStillPrivate(t, f.pool, tc.routeID)
	}
	if _, err := f.publisher(time.Now()).Promote(ctx, promotion(uuid.New(), 1, "editora")); !errors.Is(err, publication.ErrNotFound) {
		t.Fatalf("missing route: %v, want ErrNotFound", err)
	}
}

func TestRouteCatalogPublication_ChecksPermissionAtTheDecisionInstant(t *testing.T) {
	f := newPublicationFixture(t)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	routeID := f.importExpiringApproved(t, 33, expires)
	f.stage(t, routeID, 1)

	if _, err := f.publisher(expires).Promote(ctx, promotion(routeID, 1, "editora")); !errors.Is(err, publication.ErrPermissionExpired) {
		t.Fatalf("Promote at expiry: %v, want ErrPermissionExpired", err)
	}
	assertStillPrivate(t, f.pool, routeID)

	first, err := f.publisher(expires.Add(-time.Microsecond)).Promote(ctx, promotion(routeID, 1, "editora"))
	if err != nil {
		t.Fatalf("Promote just before expiry: %v", err)
	}
	// After expiry, a repeat by another actor only confirms the original result.
	again, err := f.publisher(expires.Add(time.Hour)).Promote(ctx, promotion(routeID, 1, "revisor"))
	if err != nil || again.Decision != first.Decision || !slices.Equal(again.Targets, first.Targets) {
		t.Fatalf("repeat after expiry = %+v, %v; want %+v", again, err, first)
	}
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 || decisions[0].actor != "editora" {
		t.Fatalf("decisions after repeat = %+v", decisions)
	}
}

func TestRouteCatalogPublication_AnotherRevisionCannotReplaceThePublicOne(t *testing.T) {
	f := newPublicationFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 37)
	deriveApprovedRevision2(t, f, routeID)
	f.stage(t, routeID, 1)
	f.stage(t, routeID, 2)
	first, err := f.publisher(time.Now()).Promote(ctx, promotion(routeID, 1, "editora"))
	if err != nil {
		t.Fatalf("promote revision 1: %v", err)
	}

	if _, err := f.publisher(time.Now()).Promote(ctx, promotion(routeID, 2, "editora")); !errors.Is(err, publication.ErrConflict) {
		t.Fatalf("promote revision 2: %v, want ErrConflict", err)
	}
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 || decisions[0].id != first.Decision.ID {
		t.Fatalf("decisions = %+v, want only %+v", decisions, first.Decision)
	}
}

// deriveApprovedRevision2 edits approved revision 1 of routeID into revision
// 2 with the same track and points, and approves it.
func deriveApprovedRevision2(t *testing.T, f publicationFixture, routeID uuid.UUID) {
	t.Helper()
	edit := drafts.EditInput{RouteID: routeID, RevisionNumber: 1, ShortDescriptionGL: drafts.Set("Texto revisado.")}
	if _, err := f.drafts.Edit(context.Background(), edit); err != nil {
		t.Fatalf("derive revision 2: %v", err)
	}
	f.approve(t, routeID, 2)
}
