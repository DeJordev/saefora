//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

const reviewSecret = "confidential-review-evidence-77"

// reviewInteriorGPX returns a five-point track well inside Galicia whose
// location is unique to slot, so review tests never see each other's tracks
// as duplicate candidates.
func reviewInteriorGPX(slot int) []byte {
	lat, lon := 42.60+0.02*float64(slot), -7.95
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="review"><trk><trkseg>`)
	for i := 0; i < 5; i++ {
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>%d</ele></trkpt>`, lat+0.0005*float64(i), lon-0.0005*float64(i), 300+10*i)
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	return []byte(b.String())
}

type reviewFixture struct {
	pool   *pgxpool.Pool
	store  *postgres.Store
	drafts *drafts.UseCase
	review *review.UseCase
}

func newReviewFixture(t *testing.T) reviewFixture {
	t.Helper()
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	return reviewFixture{pool: pool, store: store, drafts: drafts.NewUseCase(store), review: review.NewUseCase(store)}
}

// importReady imports raw GPX with complete editorial data and schedules cleanup.
func (f reviewFixture) importReady(t *testing.T, raw []byte) drafts.ImportResult {
	t.Helper()
	imported, err := f.drafts.Import(context.Background(), drafts.ImportInput{Source: "Federación Galega", RawGPX: raw})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, f.pool, imported.RouteID) })
	seedFullEditorialData(t, f.drafts, imported.RouteID, imported.RevisionNumber, reviewSecret)
	return imported
}

func (f reviewFixture) state(t *testing.T, routeID uuid.UUID, revisionNumber int) string {
	t.Helper()
	var state string
	err := f.pool.QueryRow(context.Background(),
		`SELECT editorial_state FROM route_revisions WHERE route_id = $1 AND revision_number = $2`,
		routeID, revisionNumber).Scan(&state)
	if err != nil {
		t.Fatalf("read editorial state: %v", err)
	}
	return state
}

func (f reviewFixture) decisionCount(t *testing.T, routeID uuid.UUID) int {
	t.Helper()
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM route_revision_decisions WHERE route_id = $1`, routeID).Scan(&count); err != nil {
		t.Fatalf("count decisions: %v", err)
	}
	return count
}

var reviewTime = time.Now().UTC().Truncate(time.Second)

func TestRouteCatalogReview_ValidateAndApproveStayPrivate(t *testing.T) {
	f := newReviewFixture(t)
	imported := f.importReady(t, reviewInteriorGPX(0))
	ctx := context.Background()

	validated, err := f.review.Validate(ctx, review.ValidateInput{
		RouteID: imported.RouteID, RevisionNumber: 1, Actor: "editora", DecidedAt: reviewTime,
	})
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	approved, err := f.review.Approve(ctx, review.ApproveInput{
		RouteID: imported.RouteID, RevisionNumber: 1, Actor: "editora", DecidedAt: reviewTime.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("approve by the same actor: %v", err)
	}
	if validated.State != routecatalog.StateValidated || approved.State != routecatalog.StateApproved || validated.DecisionID == approved.DecisionID {
		t.Fatalf("unexpected results %+v %+v", validated, approved)
	}

	assertValidatedThenApproved(t, decisionTrail(t, f.pool, imported.RouteID))
	assertNoPublicRevision(t, f.pool, imported.RouteID)
}

func assertValidatedThenApproved(t *testing.T, trail []trailEntry) {
	t.Helper()
	if len(trail) != 2 || trail[0].transition != "validate:draft>validated" || trail[1].transition != "approve:validated>approved" {
		t.Fatalf("unexpected decision trail %+v", trail)
	}
	for _, entry := range trail {
		if entry.actor != "editora" || entry.decidedAt.IsZero() || entry.digest == "" {
			t.Fatalf("decision lacks its audit fields: %+v", entry)
		}
	}
	if trail[0].digest != trail[1].digest {
		t.Fatal("approval must record the content digest frozen at validation")
	}
}

type trailEntry struct {
	transition, actor, digest string
	decidedAt                 time.Time
}

func decisionTrail(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) []trailEntry {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT decision_kind || ':' || previous_state || '>' || resulting_state, actor, content_digest, decided_at
		FROM route_revision_decisions WHERE route_id = $1 ORDER BY id`, routeID)
	if err != nil {
		t.Fatalf("query decisions: %v", err)
	}
	defer rows.Close()
	var trail []trailEntry
	for rows.Next() {
		var entry trailEntry
		if err := rows.Scan(&entry.transition, &entry.actor, &entry.digest, &entry.decidedAt); err != nil {
			t.Fatalf("scan decision: %v", err)
		}
		trail = append(trail, entry)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate decisions: %v", err)
	}
	return trail
}

func assertNoPublicRevision(t *testing.T, pool *pgxpool.Pool, routeID uuid.UUID) {
	t.Helper()
	var public *int64
	if err := pool.QueryRow(context.Background(), `SELECT current_public_revision_id FROM routes WHERE id = $1`, routeID).Scan(&public); err != nil {
		t.Fatalf("read public revision: %v", err)
	}
	if public != nil {
		t.Fatalf("review must not publish, got public revision %d", *public)
	}
}

func TestRouteCatalogReview_TransitionsAndBlockers(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(1))
	id := imported.RouteID

	if _, err := f.review.Approve(ctx, review.ApproveInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime}); !errors.Is(err, review.ErrWrongState) {
		t.Fatalf("direct approval of a draft: expected ErrWrongState, got %v", err)
	}
	if _, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: id, RevisionNumber: 1, PublicAttribution: drafts.Clear[string]()}); err != nil {
		t.Fatalf("clear attribution: %v", err)
	}
	_, err := f.review.Validate(ctx, review.ValidateInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime})
	var blocked *review.BlockedError
	if !errors.As(err, &blocked) || !blockedOn(blocked, "public_attribution") || strings.Contains(err.Error(), reviewSecret) {
		t.Fatalf("expected safe attribution blocker, got %v", err)
	}
	if f.state(t, id, 1) != "draft" || f.decisionCount(t, id) != 0 {
		t.Fatal("blocked validation changed state or audit history")
	}

	assertRejectionAudited(t, f, id)
}

func assertRejectionAudited(t *testing.T, f reviewFixture, id uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	rejected, err := f.review.Reject(ctx, review.RejectInput{
		RouteID: id, RevisionNumber: 1, Actor: "revisora", DecidedAt: reviewTime,
		Reasons: []string{"Falta a atribución pública", "Revisar o acceso norte"},
	})
	if err != nil || rejected.State != routecatalog.StateRejected {
		t.Fatalf("reject draft: %+v %v", rejected, err)
	}
	var reasons []string
	var actor string
	if err := f.pool.QueryRow(ctx, `SELECT reasons, actor FROM route_revision_decisions WHERE id = $1`, rejected.DecisionID).Scan(&reasons, &actor); err != nil {
		t.Fatalf("read rejection: %v", err)
	}
	if len(reasons) != 2 || reasons[0] != "Falta a atribución pública" || actor != "revisora" {
		t.Fatalf("rejection audit = %v by %q", reasons, actor)
	}
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime}); !errors.Is(err, review.ErrConflict) {
		t.Fatalf("validating a rejected revision: expected ErrConflict, got %v", err)
	}
}

func TestRouteCatalogReview_RefusesPublishedRevision(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(2))
	if _, err := f.pool.Exec(ctx, `UPDATE routes SET current_public_revision_id = $1 WHERE id = $2`, imported.RevisionID, imported.RouteID); err != nil {
		t.Fatalf("mark revision public: %v", err)
	}
	_, err := f.review.Reject(ctx, review.RejectInput{RouteID: imported.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime, Reasons: []string{"x"}})
	if !errors.Is(err, review.ErrPublished) {
		t.Fatalf("expected ErrPublished, got %v", err)
	}
}

func TestRouteCatalogReview_ApprovalRechecksPermissionExpiry(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(3))
	id := imported.RouteID
	if _, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: id, RevisionNumber: 1, PermissionExpiresAt: drafts.Set(reviewTime.Add(30 * time.Minute))}); err != nil {
		t.Fatalf("set expiry: %v", err)
	}
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("validate before expiry: %v", err)
	}
	_, err := f.review.Approve(ctx, review.ApproveInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime.Add(time.Hour)})
	var blocked *review.BlockedError
	if !errors.As(err, &blocked) || !blockedOn(blocked, "permission_expires_at") {
		t.Fatalf("expected expiry blocker at approval, got %v", err)
	}
	if f.state(t, id, 1) != "validated" || f.decisionCount(t, id) != 1 {
		t.Fatal("blocked approval changed the validated revision")
	}
}

func TestRouteCatalogReview_BoundaryFindingStoredAndRechecked(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, boundaryBandGPX(t, f.pool))
	id := imported.RouteID
	base := bandReport(t, f.store, imported)

	negative := positiveManualFinding(geography.Result{BoundaryEdition: base.BoundaryEdition, TrackIdentity: base.TrackIdentity, Affected: base.Affected})
	negative.WholeRouteInGalicia = false
	mismatched := positiveManualFinding(geography.Result{BoundaryEdition: base.BoundaryEdition, TrackIdentity: "other", Affected: base.Affected})
	for name, finding := range map[string]*geography.ManualFinding{"none": nil, "negative": &negative, "mismatched": &mismatched} {
		_, err := f.review.Validate(ctx, review.ValidateInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime, ManualFinding: finding})
		var blocked *review.BlockedError
		if !errors.As(err, &blocked) || !blockedOn(blocked, "geography") {
			t.Fatalf("%s finding: expected geographic blocker, got %v", name, err)
		}
	}

	affirmative := positiveManualFinding(geography.Result{BoundaryEdition: base.BoundaryEdition, TrackIdentity: base.TrackIdentity, Affected: base.Affected})
	affirmative.Evidence = reviewSecret
	validated, err := f.review.Validate(ctx, review.ValidateInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime, ManualFinding: &affirmative})
	if err != nil {
		t.Fatalf("validate with affirmative finding: %v", err)
	}
	var evidence, reviewer string
	err = f.pool.QueryRow(ctx, `SELECT evidence, reviewer FROM route_boundary_findings WHERE decision_id = $1`, validated.DecisionID).Scan(&evidence, &reviewer)
	if err != nil || evidence != reviewSecret || reviewer != affirmative.Reviewer {
		t.Fatalf("stored finding = %q/%q, %v", evidence, reviewer, err)
	}
	if _, err := f.review.Approve(ctx, review.ApproveInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime.Add(time.Minute)}); err != nil {
		t.Fatalf("approve with rechecked finding: %v", err)
	}
}

func TestRouteCatalogReview_ApprovalRefusesObsoleteFinding(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, boundaryBandGPX(t, f.pool))
	base := bandReport(t, f.store, imported)
	finding := positiveManualFinding(geography.Result{BoundaryEdition: base.BoundaryEdition, TrackIdentity: base.TrackIdentity, Affected: base.Affected})
	validated, err := f.review.Validate(ctx, review.ValidateInput{RouteID: imported.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime, ManualFinding: &finding})
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	// Simulate a finding made against an earlier boundary edition.
	if _, err := f.pool.Exec(ctx, `UPDATE route_boundary_findings SET boundary_edition = 'cnig-2020-01-01' WHERE decision_id = $1`, validated.DecisionID); err != nil {
		t.Fatalf("age finding: %v", err)
	}
	_, err = f.review.Approve(ctx, review.ApproveInput{RouteID: imported.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime.Add(time.Minute)})
	var blocked *review.BlockedError
	if !errors.As(err, &blocked) || !blockedOn(blocked, "geography") || strings.Contains(fmt.Sprint(blocked.Blockers), finding.Evidence) {
		t.Fatalf("expected safe geographic blocker for an obsolete finding, got %v", err)
	}
}

func boundaryBandGPX(t *testing.T, pool *pgxpool.Pool) []byte {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="review"><trk><trkseg>`)
	for _, p := range routeBoundaryOffsetPoints(t, pool, [2]float64{-8.5, 42.5}, []float64{40, 39.5, 39}) {
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>100.0</ele></trkpt>`, p.Latitude, p.Longitude)
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	return []byte(b.String())
}

func bandReport(t *testing.T, store *postgres.Store, imported drafts.ImportResult) readiness.Report {
	t.Helper()
	report, err := readiness.NewUseCase(store, store).ValidateReadiness(context.Background(), readiness.Input{
		RouteID: imported.RouteID, RevisionNumber: imported.RevisionNumber, EvaluatedAt: reviewTime,
	})
	if err != nil || report.GeographicStatus != geography.NeedsReview {
		t.Fatalf("expected a boundary-band fixture, got %+v %v", report, err)
	}
	return report
}

func blockedOn(blocked *review.BlockedError, field string) bool {
	for _, blocker := range blocked.Blockers {
		if blocker.Field == field {
			return true
		}
	}
	return false
}
