//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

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
