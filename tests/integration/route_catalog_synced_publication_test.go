//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// syncedRecord returns a synthetic Xunta stage along interior track slot.
func syncedRecord(slot int) syncedroute.Record {
	lat, lon := 42.60+0.02*float64(slot), -8.10
	track := make([]routecatalog.Coordinate, 5)
	for i := range track {
		track[i] = routecatalog.Coordinate{Latitude: lat + 0.0005*float64(i), Longitude: lon - 0.0005*float64(i)}
	}
	day := time.Date(2025, 5, 2, 0, 0, 0, 0, time.UTC)
	return syncedroute.Record{
		Identity: syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "9999/e0" + string(rune('0'+slot))},
		Name:     syncedroute.Name{Text: "Etapa sintética", Language: "und"},
		Track:    track, DistanceMeters: 280, AscentMeters: 12, DurationMinutes: 720, DurationKind: syncedroute.DurationEstimated,
		Points:    []syncedroute.Point{{TrackIndex: 0, AltitudeMeters: 300}, {TrackIndex: 2, AltitudeMeters: 312}, {TrackIndex: 4, AltitudeMeters: 305}},
		Character: syncedroute.CharacterTouristRoute,
		Source: syncedroute.Source{
			URL: "https://abertos.xunta.gal/sintetico", License: "CC BY-SA 4.0",
			LicenseURL:  "https://creativecommons.org/licenses/by-sa/4.0/",
			Attribution: "Fonte dos datos: Xunta de Galicia", AttributionURL: "https://abertos.xunta.gal",
			Author: "Turismo de Galicia", ExtractedAt: reviewTime, UpdatedOn: &day, UpdatedOnKind: syncedroute.UpdatedOnSourceFile,
			PortalUpdatedOn: &day, Version: "1", ContentSHA256: strings.Repeat("ab", 32),
		},
		Elevation: syncedroute.Elevation{
			Model: "IGN MDT25", License: "CC BY 4.0", LicenseURL: "https://creativecommons.org/licenses/by/4.0/",
			Attribution: "scne.es", InputSHA256: strings.Repeat("cd", 32),
		},
	}
}

// synced admits and publishes through the real store, with registry in place
// of the fixture's forecast-core registry when it is not nil.
func (f stagingFixture) synced(registry staging.Registry) *syncedroute.UseCase {
	if registry == nil {
		registry = f.registry
	}
	now := func() time.Time { return reviewTime }
	stager := staging.NewUseCase(f.store, registry, now)
	return syncedroute.NewUseCase(f.store, stager, publication.NewUseCase(f.store, stager, now), now)
}

// admit stores record and schedules cleanup of its route and references.
func (f stagingFixture) admit(t *testing.T, record syncedroute.Record) syncedroute.Admission {
	t.Helper()
	adm, err := f.synced(nil).Admit(context.Background(), record)
	if err != nil {
		t.Fatalf("admit synced record: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, f.pool, adm.RouteID) })
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, adm.RouteID) })
	return adm
}

func (f stagingFixture) countRows(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	return n
}

func TestRouteCatalogSyncedPublication_AdmitsAndPublishesUnderTheSourceActor(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	adm := f.admit(t, syncedRecord(1))
	assertStillPrivate(t, f.pool, adm.RouteID)
	assertStoredSyncedRevision(t, f, adm.RouteID)

	wrongProvider := adm
	wrongProvider.Provider = syncedroute.ProviderOSM
	if _, err := f.synced(nil).Publish(ctx, wrongProvider); !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("publish under another source: %v, want ErrWrongState", err)
	}
	assertStillPrivate(t, f.pool, adm.RouteID)

	got, err := f.synced(nil).Publish(ctx, adm)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	assertPublicRevisionNumber(t, f.pool, adm.RouteID, 1)
	assertRegisteredOnce(t, f.pool, got.Targets)
	want := []publicationDecision{{id: got.Decision.ID, revision: 1, outcome: "published", actor: "sync:xunta", decidedAt: reviewTime}}
	if decisions := publicationDecisions(t, f.pool, adm.RouteID); !equalDecisions(decisions, want) {
		t.Fatalf("decisions = %+v, want %+v", decisions, want)
	}
	if state := f.state(t, adm.RouteID, 1); state != "validated" {
		t.Fatalf("editorial state = %s, want validated without an approval", state)
	}

	repeated, err := f.synced(nil).Publish(ctx, adm)
	if err != nil || repeated.Decision.ID != got.Decision.ID {
		t.Fatalf("repeated publish = %+v, %v, want decision %d", repeated, err, got.Decision.ID)
	}
}

// assertStoredSyncedRevision proves that the committed admission holds every
// stored part of syncedRecord and one automatic validation decision.
func assertStoredSyncedRevision(t *testing.T, f stagingFixture, routeID uuid.UUID) {
	t.Helper()
	stored := f.countRows(t, `
		SELECT count(*)
		FROM route_revisions r
		JOIN route_source_identities i ON i.route_id = r.route_id
		JOIN route_revision_sources s ON s.route_revision_id = r.id
		JOIN route_revision_decisions d ON d.route_revision_id = r.id
		WHERE r.route_id = $1 AND r.revision_number = 1 AND r.origin = 'synced' AND r.editorial_state = 'validated'
		  AND r.source = 'xunta:9999/e01' AND r.raw_gpx IS NULL AND r.short_description_gl IS NULL
		  AND r.distance_m = 280 AND r.calculated_ascent_m = 12 AND r.intended_duration_minutes = 720
		  AND ST_NPoints(r.track) = 5
		  AND i.provider = 'xunta' AND i.source_key = '9999/e01'
		  AND s.name_text = 'Etapa sintética' AND s.name_lang = 'und' AND s.license = 'CC BY-SA 4.0'
		  AND s.source_url = 'https://abertos.xunta.gal/sintetico'
		  AND s.license_url = 'https://creativecommons.org/licenses/by-sa/4.0/'
		  AND s.attribution = 'Fonte dos datos: Xunta de Galicia' AND s.attribution_url = 'https://abertos.xunta.gal'
		  AND s.author = 'Turismo de Galicia' AND s.extracted_at = $2
		  AND s.source_updated_on = '2025-05-02' AND s.updated_on_kind = 'source_file' AND s.portal_updated_on = '2025-05-02'
		  AND s.source_version = '1' AND s.content_sha256 = repeat('ab', 32)
		  AND s.route_character = 'tourist_route' AND s.duration_kind = 'estimated'
		  AND s.elevation_model = 'IGN MDT25' AND s.elevation_license = 'CC BY 4.0'
		  AND s.elevation_license_url = 'https://creativecommons.org/licenses/by/4.0/'
		  AND s.elevation_attribution = 'scne.es' AND s.elevation_input_sha256 = repeat('cd', 32)
		  AND d.decision_kind = 'validate' AND d.actor = 'sync:xunta' AND d.decided_at = $2
		  AND d.content_digest = repeat('ab', 32) AND d.boundary_edition = $3
		  AND d.geographic_status = 'eligible' AND d.geographic_reason = 'inside_galicia'`,
		routeID, reviewTime, geography.BoundaryEdition)
	if stored != 1 {
		t.Fatalf("complete synced revisions = %d, want 1", stored)
	}
	points := f.countRows(t, `
		SELECT count(*) FROM route_revision_points p
		JOIN route_revisions r ON r.id = p.route_revision_id
		WHERE r.route_id = $1 AND p.gpx_elevation_m IS NULL AND p.editorial_altitude_source = 'IGN MDT25'
		  AND (p.ordinal, p.gpx_index, p.editorial_altitude_m) IN ((0, 0, 300), (1, 2, 312), (2, 4, 305))`, routeID)
	if points != 3 {
		t.Fatalf("complete points = %d, want 3", points)
	}
}

func TestRouteCatalogSyncedPublication_StoresNothingForUnsuitableRecords(t *testing.T) {
	f := newStagingFixture(t)
	outside := syncedRecord(2)
	for i := range outside.Track {
		outside.Track[i] = routecatalog.Coordinate{Latitude: 40.4168 + 0.0005*float64(i), Longitude: -3.7038}
	}
	uncertain := syncedRecord(3)
	for i, p := range routeBoundaryOffsetPoints(t, f.pool, [2]float64{-8.5, 42.5}, []float64{40, 39.7, 39.5, 39.2, 39}) {
		uncertain.Track[i] = routecatalog.Coordinate{Latitude: p.Latitude, Longitude: p.Longitude}
	}
	duplicate := syncedRecord(4)
	f.admit(t, duplicate)
	duplicate.Identity.Key = "9999/e05"
	for name, tc := range map[string]struct {
		record syncedroute.Record
		want   syncedroute.Reason
	}{
		"outside Galicia":           {outside, syncedroute.ReasonOutsideGalicia},
		"boundary band":             {uncertain, syncedroute.ReasonBoundaryUncertain},
		"track of another identity": {duplicate, syncedroute.ReasonDuplicate},
	} {
		t.Run(name, func(t *testing.T) {
			adm, err := f.synced(nil).Admit(context.Background(), tc.record)
			if err == nil {
				t.Cleanup(func() { deleteRouteAndRevisions(t, f.pool, adm.RouteID) })
			}
			var omission *syncedroute.OmissionError
			if !errors.As(err, &omission) || omission.Reason != tc.want {
				t.Fatalf("Admit: %v, want omission %q", err, tc.want)
			}
			if n := f.countRows(t, `SELECT count(*) FROM route_source_identities WHERE source_key = $1`, tc.record.Identity.Key); n != 0 {
				t.Fatalf("an omitted record left %d identities", n)
			}
			source := "xunta:" + tc.record.Identity.Key
			if n := f.countRows(t, `SELECT count(*) FROM route_revisions WHERE source = $1`, source); n != 0 {
				t.Fatalf("an omitted record left %d revisions", n)
			}
		})
	}
}

func TestRouteCatalogSyncedPublication_RefusesAKnownIdentity(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	adm := f.admit(t, record)
	if _, err := f.synced(nil).Admit(context.Background(), record); !errors.Is(err, syncedroute.ErrIdentityExists) {
		t.Fatalf("second admission: %v, want ErrIdentityExists", err)
	}
	if n := f.countRows(t, `SELECT count(*) FROM route_revisions WHERE source = 'xunta:9999/e06'`); n != 1 {
		t.Fatalf("revisions of the identity = %d, want only %s", n, adm.RouteID)
	}
}

func TestRouteCatalogSyncedPublication_KeepsOriginsApart(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	adm := f.admit(t, syncedRecord(7))
	manual := f.importApproved(t, 31)
	asManual := staging.StageInput{RouteID: adm.RouteID, RevisionNumber: 1}
	if _, err := f.useCase(reviewTime).Stage(ctx, asManual); !errors.Is(err, staging.ErrWrongState) {
		t.Fatalf("editorial staging of a synced revision: %v", err)
	}
	asSynced := syncedroute.Admission{Provider: syncedroute.ProviderXunta, RouteID: manual, RevisionNumber: 1}
	if _, err := f.synced(nil).Publish(ctx, asSynced); !errors.Is(err, staging.ErrWrongState) {
		t.Fatalf("synced publication of a manual revision: %v", err)
	}
	_, err := f.review.Approve(ctx, review.ApproveInput{RouteID: adm.RouteID, RevisionNumber: 1, Actor: "editora", DecidedAt: reviewTime})
	if !errors.Is(err, review.ErrWrongState) {
		t.Fatalf("editorial approval of a synced revision: %v, want ErrWrongState", err)
	}
	if _, err := f.review.Reject(ctx, review.RejectInput{
		RouteID: adm.RouteID, RevisionNumber: 1, Actor: "editora", DecidedAt: reviewTime, Reasons: []string{"editorial rejection"},
	}); !errors.Is(err, review.ErrWrongState) {
		t.Fatalf("editorial rejection of a synced revision: %v, want ErrWrongState", err)
	}
	for _, routeID := range []uuid.UUID{adm.RouteID, manual} {
		assertStillPrivate(t, f.pool, routeID)
	}
	if n := f.countRows(t, `SELECT count(*) FROM route_target_stagings WHERE route_id = ANY($1)`, []uuid.UUID{adm.RouteID, manual}); n != 0 {
		t.Fatalf("refused publications left %d stagings", n)
	}
	// A ready synced revision is refused by the editorial promotion as well.
	if _, err := f.useCase(reviewTime).Stage(ctx, staging.StageInput{RouteID: adm.RouteID, RevisionNumber: 1, Origin: routecatalog.OriginSynced}); err != nil {
		t.Fatalf("synced staging: %v", err)
	}
	if _, err := f.publisher(reviewTime).Promote(ctx, promotion(adm.RouteID, 1, "editora")); !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("editorial promotion of a synced revision: %v", err)
	}
	assertStillPrivate(t, f.pool, adm.RouteID)
}

func TestRouteCatalogSyncedPublication_BlocksEditorialDuplicateResolutions(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	record := syncedRecord(9)
	record.Track = []routecatalog.Coordinate{
		{Latitude: 42.78, Longitude: -8.10}, {Latitude: 42.781, Longitude: -8.101}, {Latitude: 42.782, Longitude: -8.102},
	}
	record.Points[1].TrackIndex, record.Points[2].TrackIndex = 1, 2
	adm := f.admit(t, record)
	manual, manualRevision := insertDraftWithWKT(t, f.pool,
		"SRID=4326;LINESTRING(-8.10 42.78,-8.101 42.781,-8.102 42.782)", "Manual duplicate", record.DistanceMeters)
	t.Cleanup(func() { deleteRouteAndRevisions(t, f.pool, manual) })

	var syncedRevision int64
	if err := f.pool.QueryRow(ctx, `SELECT id FROM route_revisions WHERE route_id = $1`, adm.RouteID).Scan(&syncedRevision); err != nil {
		t.Fatalf("read synced revision: %v", err)
	}
	uc := duplicates.NewUseCase(f.store, f.store)
	reason := "keep the tracks separate"
	cases := []struct {
		name  string
		input duplicates.ResolutionInput
	}{
		{
			name: "synced target",
			input: duplicates.ResolutionInput{
				SourceRouteID: manual, DecisionKind: duplicates.DecisionKindExistingRoute,
				CandidateRouteIDs: []uuid.UUID{adm.RouteID}, CandidateRevisionIDs: []int64{syncedRevision}, TargetRouteID: &adm.RouteID,
			},
		},
		{
			name: "synced source",
			input: duplicates.ResolutionInput{
				SourceRouteID: adm.RouteID, DecisionKind: duplicates.DecisionKindDistinctIdentity,
				CandidateRouteIDs: []uuid.UUID{manual}, CandidateRevisionIDs: []int64{manualRevision}, Reason: &reason,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.input
			in.SourceRevisionNumber, in.Actor, in.DecidedAt = 1, "editora", reviewTime
			if _, err := uc.Resolve(ctx, in); !errors.Is(err, duplicates.ErrInvalidInput) {
				t.Fatalf("editorial duplicate resolution: %v, want ErrInvalidInput", err)
			}
			if n := f.countRows(t, `SELECT count(*) FROM route_revisions WHERE route_id = $1`, adm.RouteID); n != 1 {
				t.Fatalf("synced route has %d revisions, want 1", n)
			}
			if n := f.countRows(t, `SELECT count(*) FROM route_duplicate_resolutions WHERE source_route_id = ANY($1)`,
				[]uuid.UUID{manual, adm.RouteID}); n != 0 {
				t.Fatalf("editorial duplicate resolution committed %d decisions, want 0", n)
			}
		})
	}
}

// failingRegistry refuses every registration.
type failingRegistry struct{ staging.Registry }

func (failingRegistry) Register(context.Context, string, string, forecast.Point) (forecast.TargetReference, error) {
	return forecast.TargetReference{}, errors.New("registry unavailable")
}

func TestRouteCatalogSyncedPublication_ResumesAfterATargetFailure(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	adm := f.admit(t, syncedRecord(8))
	if _, err := f.synced(failingRegistry{f.registry}).Publish(ctx, adm); !errors.Is(err, staging.ErrRegistryFailure) {
		t.Fatalf("publish without registry: %v, want ErrRegistryFailure", err)
	}
	assertStillPrivate(t, f.pool, adm.RouteID)

	got, err := f.synced(nil).Publish(ctx, adm)
	if err != nil {
		t.Fatalf("resumed publish: %v", err)
	}
	assertPublicRevisionNumber(t, f.pool, adm.RouteID, 1)
	assertRegisteredOnce(t, f.pool, got.Targets)
}
