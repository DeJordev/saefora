//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

const (
	gpxReadinessInterior = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Sendeiro do Tambre</name>
    <trkseg>
      <trkpt lat="42.8805" lon="-8.5456"><ele>260.0</ele></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>275.0</ele></trkpt>
      <trkpt lat="42.8815" lon="-8.5465"><ele>270.0</ele></trkpt>
      <trkpt lat="42.8820" lon="-8.5470"><ele>280.0</ele></trkpt>
      <trkpt lat="42.8825" lon="-8.5475"><ele>290.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`

	gpxReadinessOutside = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Ruta Fora de Galicia</name>
    <trkseg>
      <trkpt lat="42.7000" lon="-5.0000"><ele>500.0</ele></trkpt>
      <trkpt lat="42.7100" lon="-5.0100"><ele>510.0</ele></trkpt>
      <trkpt lat="42.7200" lon="-5.0200"><ele>520.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`
)

func seedFullEditorialData(t *testing.T, uc *drafts.UseCase, routeID uuid.UUID, revNum int, secretEvidence string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()

	points := []drafts.PointSelection{
		{GPXIndex: 0},
		{GPXIndex: 1},
		{GPXIndex: 2},
	}

	_, err := uc.Edit(ctx, drafts.EditInput{
		RouteID:                     routeID,
		RevisionNumber:              revNum,
		NameGL:                      drafts.Set("Ruta do Tambre"),
		ShortDescriptionGL:          drafts.Set("Fermosa ruta pola beira do río Tambre."),
		Author:                      drafts.Set("Comunidade de Montes"),
		RightsBasis:                 drafts.Set("license"),
		RightsDescription:           drafts.Set("CC-BY-SA 4.0"),
		PublicAttribution:           drafts.Set("Comunidade de Montes (CC-BY-SA 4.0)"),
		PermissionEvidenceReference: drafts.Set(secretEvidence),
		RightsReviewedAt:            drafts.Set(now.Add(-48 * time.Hour)),
		RightsReviewStatus:          drafts.Set("permitted"),
		AccessReviewedAt:            drafts.Set(now.Add(-48 * time.Hour)),
		AccessReviewStatus:          drafts.Set("permitted"),
		IntendedDurationMinutes:     drafts.Set(180), // 3 hours
		Points:                      &points,
	})
	if err != nil {
		t.Fatalf("seedFullEditorialData: %v", err)
	}
}

func TestRouteCatalogReadiness_FullRoundTripAndReadiness(t *testing.T) {
	ctx := context.Background()
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	draftsUC := drafts.NewUseCase(store)

	imported, err := draftsUC.Import(ctx, drafts.ImportInput{
		Source: "Federación Galega",
		RawGPX: []byte(gpxReadinessInterior),
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	secretRef := "confidential-licence-registry-doc-001"
	seedFullEditorialData(t, draftsUC, imported.RouteID, imported.RevisionNumber, secretRef)

	readinessUC := readiness.NewUseCase(store, store)
	report, err := readinessUC.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("validate readiness: %v", err)
	}

	assertReadinessSuccess(t, report, secretRef)
	assertDraftInvariance(t, ctx, pool, draftsUC, imported)
}

func assertReadinessSuccess(t *testing.T, report readiness.Report, secretRef string) {
	t.Helper()
	if !report.Ready {
		t.Fatalf("expected Ready=true, got false (blockers: %+v)", report.Blockers)
	}
	if len(report.Blockers) != 0 {
		t.Fatalf("expected 0 blockers, got %d", len(report.Blockers))
	}
	if report.GeographicStatus != geography.Eligible {
		t.Fatalf("expected geographic status eligible, got %s", report.GeographicStatus)
	}
	if strings.Contains(report.Affected, secretRef) {
		t.Fatalf("secret leaked in report.Affected")
	}
}

func assertDraftInvariance(t *testing.T, ctx context.Context, pool *pgxpool.Pool, draftsUC *drafts.UseCase, imported drafts.ImportResult) {
	t.Helper()
	draft, err := draftsUC.Get(ctx, imported.RouteID, imported.RevisionNumber)
	if err != nil {
		t.Fatalf("get draft: %v", err)
	}
	if draft.NameGL == nil || *draft.NameGL != "Ruta do Tambre" {
		t.Fatalf("expected stored NameGL intact")
	}

	var publicRev *int64
	err = pool.QueryRow(ctx, "SELECT current_public_revision_id FROM routes WHERE id = $1", imported.RouteID).Scan(&publicRev)
	if err != nil {
		t.Fatalf("query public revision: %v", err)
	}
	if publicRev != nil {
		t.Fatalf("expected current_public_revision_id to remain nil")
	}
}

func TestRouteCatalogReadiness_MissingRequiredEvidenceBlocks(t *testing.T) {
	ctx := context.Background()
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	draftsUC := drafts.NewUseCase(store)

	imported, err := draftsUC.Import(ctx, drafts.ImportInput{
		Source: "Federación Galega",
		RawGPX: []byte(gpxReadinessInterior),
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	secretRef := "some-secret"
	seedFullEditorialData(t, draftsUC, imported.RouteID, imported.RevisionNumber, secretRef)

	_, err = draftsUC.Edit(ctx, drafts.EditInput{
		RouteID:                     imported.RouteID,
		RevisionNumber:              imported.RevisionNumber,
		PermissionEvidenceReference: drafts.Clear[string](),
	})
	if err != nil {
		t.Fatalf("clear evidence reference: %v", err)
	}

	readinessUC := readiness.NewUseCase(store, store)
	report, err := readinessUC.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("validate readiness: %v", err)
	}

	if report.Ready {
		t.Fatalf("expected Ready=false when permission evidence reference is missing")
	}
	hasEvidenceBlocker := false
	for _, b := range report.Blockers {
		if b.Field == "permission_evidence_reference" {
			hasEvidenceBlocker = true
			if strings.Contains(b.Message, secretRef) {
				t.Fatalf("secret leaked in blocker message: %s", b.Message)
			}
		}
	}
	if !hasEvidenceBlocker {
		t.Fatalf("expected blocker for permission_evidence_reference, got: %+v", report.Blockers)
	}
}

func TestRouteCatalogReadiness_GeographicExcursionBlocks(t *testing.T) {
	ctx := context.Background()
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	draftsUC := drafts.NewUseCase(store)

	imported, err := draftsUC.Import(ctx, drafts.ImportInput{
		Source: "Fonte Externa",
		RawGPX: []byte(gpxReadinessOutside),
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	seedFullEditorialData(t, draftsUC, imported.RouteID, imported.RevisionNumber, "ref-outside")

	readinessUC := readiness.NewUseCase(store, store)
	report, err := readinessUC.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("validate readiness: %v", err)
	}

	if report.Ready || report.GeographicStatus != geography.Ineligible {
		t.Fatalf("expected Ineligible and not ready, got status=%s ready=%v", report.GeographicStatus, report.Ready)
	}

	manual := &geography.ManualFinding{
		BoundaryEdition:     report.BoundaryEdition,
		TrackIdentity:       "dummy",
		Affected:            report.Affected,
		Reviewer:            "Inspector Oficial",
		ReviewedAt:          time.Now().UTC(),
		Evidence:            "Acta de deslinde",
		Rationale:           "Aprobación errónea",
		WholeRouteInGalicia: true,
	}

	reportWithFinding, err := readinessUC.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    time.Now().UTC(),
		ManualFinding:  manual,
	})
	if err != nil {
		t.Fatalf("validate readiness with finding: %v", err)
	}
	if reportWithFinding.Ready || reportWithFinding.GeographicStatus != geography.Ineligible {
		t.Fatalf("clear excursion must not be overridden by manual finding")
	}
}

func TestRouteCatalogReadiness_BoundaryReviewBandWithManualFinding(t *testing.T) {
	ctx := context.Background()
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	draftsUC := drafts.NewUseCase(store)

	pts := routeBoundaryOffsetPoints(t, pool, [2]float64{-8.5, 42.5}, []float64{40, 39.5, 39})
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><gpx version="1.1" creator="test"><trk><name>Fronteira</name><trkseg>`)
	for _, p := range pts {
		b.WriteString(fmt.Sprintf(`<trkpt lat="%.6f" lon="%.6f"><ele>100.0</ele></trkpt>`, p.Latitude, p.Longitude))
	}
	b.WriteString(`</trkseg></trk></gpx>`)

	imported, err := draftsUC.Import(ctx, drafts.ImportInput{
		Source: "Test Band",
		RawGPX: []byte(b.String()),
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	seedFullEditorialData(t, draftsUC, imported.RouteID, imported.RevisionNumber, "ref-band")

	readinessUC := readiness.NewUseCase(store, store)
	evalTime := time.Now().UTC()

	baseReport := testBandWithoutFinding(t, ctx, readinessUC, imported, evalTime)
	testBandWithAffirmativeFinding(t, ctx, readinessUC, imported, evalTime, baseReport)
	testBandWithNegativeFinding(t, ctx, readinessUC, imported, evalTime, baseReport)
}

func testBandWithoutFinding(t *testing.T, ctx context.Context, uc *readiness.UseCase, imported drafts.ImportResult, evalTime time.Time) readiness.Report {
	t.Helper()
	report, err := uc.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    evalTime,
	})
	if err != nil {
		t.Fatalf("validate readiness: %v", err)
	}
	if report.Ready || report.GeographicStatus != geography.NeedsReview {
		t.Fatalf("expected NeedsReview and not ready, got status=%s ready=%v", report.GeographicStatus, report.Ready)
	}
	return report
}

func testBandWithAffirmativeFinding(t *testing.T, ctx context.Context, uc *readiness.UseCase, imported drafts.ImportResult, evalTime time.Time, baseReport readiness.Report) {
	t.Helper()
	affirmative := positiveManualFinding(geography.Result{
		BoundaryEdition: baseReport.BoundaryEdition,
		TrackIdentity:   baseReport.TrackIdentity,
		Affected:        baseReport.Affected,
	})
	report, err := uc.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    evalTime,
		ManualFinding:  &affirmative,
	})
	if err != nil {
		t.Fatalf("validate readiness with affirmative finding: %v", err)
	}
	if !report.Ready || report.GeographicStatus != geography.Eligible {
		t.Fatalf("expected Ready=true and Eligible, got status=%s ready=%v blockers=%+v", report.GeographicStatus, report.Ready, report.Blockers)
	}
}

func testBandWithNegativeFinding(t *testing.T, ctx context.Context, uc *readiness.UseCase, imported drafts.ImportResult, evalTime time.Time, baseReport readiness.Report) {
	t.Helper()
	negative := positiveManualFinding(geography.Result{
		BoundaryEdition: baseReport.BoundaryEdition,
		TrackIdentity:   baseReport.TrackIdentity,
		Affected:        baseReport.Affected,
	})
	negative.WholeRouteInGalicia = false
	report, err := uc.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    evalTime,
		ManualFinding:  &negative,
	})
	if err != nil {
		t.Fatalf("validate readiness with negative finding: %v", err)
	}
	if report.Ready || report.GeographicStatus != geography.Ineligible {
		t.Fatalf("expected Ready=false and Ineligible, got status=%s ready=%v", report.GeographicStatus, report.Ready)
	}
}

func TestRouteCatalogReadiness_PermissionExpiryAtExactInstant(t *testing.T) {
	ctx := context.Background()
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	draftsUC := drafts.NewUseCase(store)

	imported, err := draftsUC.Import(ctx, drafts.ImportInput{
		Source: "Federación Galega",
		RawGPX: []byte(gpxReadinessInterior),
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, imported.RouteID) })

	seedFullEditorialData(t, draftsUC, imported.RouteID, imported.RevisionNumber, "ref-expiry")

	expiryInstant := time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC)
	_, err = draftsUC.Edit(ctx, drafts.EditInput{
		RouteID:             imported.RouteID,
		RevisionNumber:      imported.RevisionNumber,
		PermissionExpiresAt: drafts.Set(expiryInstant),
	})
	if err != nil {
		t.Fatalf("set expiry: %v", err)
	}

	readinessUC := readiness.NewUseCase(store, store)

	before := expiryInstant.Add(-1 * time.Second)
	reportBefore, err := readinessUC.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    before,
	})
	if err != nil {
		t.Fatalf("validate before expiry: %v", err)
	}
	if !reportBefore.Ready {
		t.Fatalf("expected Ready=true just before expiry, got blockers: %+v", reportBefore.Blockers)
	}

	reportAt, err := readinessUC.ValidateReadiness(ctx, readiness.Input{
		RouteID:        imported.RouteID,
		RevisionNumber: imported.RevisionNumber,
		EvaluatedAt:    expiryInstant,
	})
	if err != nil {
		t.Fatalf("validate at expiry: %v", err)
	}
	if reportAt.Ready {
		t.Fatalf("expected Ready=false at expiry instant")
	}
}
