package syncedroute_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

var admitTime = time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)

// validRecord returns an OSM record whose four-vertex track and three points
// satisfy every rule of the synced path.
func validRecord() syncedroute.Record {
	return syncedroute.Record{
		Identity: syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: "relation/5434597"},
		Name:     syncedroute.Name{Text: "Ruta da Pedra e da Auga", Language: "und"},
		Track: []routecatalog.Coordinate{
			{Latitude: 42.880, Longitude: -8.545}, {Latitude: 42.881, Longitude: -8.546},
			{Latitude: 42.882, Longitude: -8.547}, {Latitude: 42.883, Longitude: -8.548},
		},
		DistanceMeters: 420, AscentMeters: 12, DurationMinutes: 126, DurationKind: syncedroute.DurationEstimated,
		Points: []syncedroute.Point{{TrackIndex: 0, AltitudeMeters: 250}, {TrackIndex: 2, AltitudeMeters: 262}, {TrackIndex: 3, AltitudeMeters: 260}},
		Source: syncedroute.Source{
			URL: "https://www.openstreetmap.org/relation/5434597", License: "ODbL 1.0",
			LicenseURL:  "https://opendatacommons.org/licenses/odbl/1-0/",
			Attribution: "© Contribuidores de OpenStreetMap", AttributionURL: "https://www.openstreetmap.org/copyright",
			Author: "Contribuidores de OpenStreetMap", ExtractedAt: admitTime.Add(-time.Hour),
			UpdatedOnKind: syncedroute.UpdatedOnExtraction, Version: "15", ContentSHA256: strings.Repeat("ab", 32),
		},
		Elevation: syncedroute.Elevation{
			Model: "IGN MDT25", License: "CC BY 4.0", LicenseURL: "https://creativecommons.org/licenses/by/4.0/",
			Attribution: "scne.es", InputSHA256: strings.Repeat("cd", 32),
		},
	}
}

// fakeStore stores a revision only when the assessment is accepted. known is
// the route that already holds every identity asked for, if any.
type fakeStore struct {
	assessment syncedroute.Assessment
	known      *syncedroute.KnownRoute
	findErr    error
	err        error
	stored     []syncedroute.NewRevision
}

func (s *fakeStore) FindRoute(context.Context, syncedroute.Identity) (*syncedroute.KnownRoute, error) {
	return s.known, s.findErr
}

func (s *fakeStore) AdmitRevision(_ context.Context, rev syncedroute.NewRevision, accept func(syncedroute.Assessment) error) error {
	if s.err != nil {
		return s.err
	}
	if err := accept(s.assessment); err != nil {
		return err
	}
	s.stored = append(s.stored, rev)
	return nil
}

func eligible() syncedroute.Assessment {
	return syncedroute.Assessment{Geography: geography.Result{Status: geography.Eligible, Reason: geography.ReasonInsideGalicia}}
}

// fakePublisher records the staging and promotion the use case requested.
type fakePublisher struct {
	observed   publication.RouteState
	retireErr  error
	reconciled []staging.RevisionKey
	stageErr   error
	promoteErr error
	staged     []staging.StageInput
	promoted   []publication.PromoteInput
}

func (p *fakePublisher) Stage(_ context.Context, in staging.StageInput) (staging.Result, error) {
	p.staged = append(p.staged, in)
	return staging.Result{}, p.stageErr
}

func (p *fakePublisher) Observe(context.Context, uuid.UUID) (publication.RouteState, error) {
	return p.observed, nil
}

func (p *fakePublisher) Promote(_ context.Context, in publication.PromoteInput) (publication.Result, error) {
	p.promoted = append(p.promoted, in)
	return publication.Result{RouteID: in.RouteID, RevisionNumber: in.RevisionNumber}, p.promoteErr
}

func newUseCase(store *fakeStore, publisher *fakePublisher) *syncedroute.UseCase {
	return syncedroute.NewUseCase(store, publisher, publisher, func() time.Time { return admitTime })
}

func TestAdmitReportsTheDuplicateConflictWithoutStoringTheRecord(t *testing.T) {
	assessment := eligible()
	routeID := uuid.MustParse("2cbec132-0d3e-4d0f-9262-a1105932f18d")
	assessment.Duplicates = []duplicates.Candidate{{
		RouteID: routeID, MatchKind: duplicates.MatchKindLikely, MatchedRevisionNumbers: []int{2}, IsPublished: true,
	}}
	store := &fakeStore{assessment: assessment}

	_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), validRecord())
	assertOmitted(t, store, err, syncedroute.ReasonDuplicate)
	if !strings.Contains(err.Error(), routeID.String()) {
		t.Fatalf("omission %q does not identify the conflicting route %s", err, routeID)
	}
	var omission *syncedroute.OmissionError
	if !errors.As(err, &omission) || omission.Conflict == nil {
		t.Fatalf("omission lacks a structured conflict: %v", err)
	}
	conflict := omission.Conflict
	if conflict.RouteID != routeID || conflict.MatchKind != duplicates.MatchKindLikely || !conflict.IsPublished {
		t.Fatalf("conflict = %+v, want likely public match with route %s", conflict, routeID)
	}
}

func TestAdmitStoresAnEligibleRecordUnderTheSourceActor(t *testing.T) {
	store := &fakeStore{assessment: eligible()}

	got, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), validRecord())
	if err != nil {
		t.Fatalf("Admit: %v", err)
	}

	if len(store.stored) != 1 {
		t.Fatalf("stored %d revisions, want one", len(store.stored))
	}
	stored := store.stored[0]
	if stored.Actor != "sync:osm" || !stored.DecidedAt.Equal(admitTime) || stored.Number != 1 || stored.RouteID == uuid.Nil {
		t.Errorf("stored = %+v", stored)
	}
	if got.RouteID != stored.RouteID || got.RevisionNumber != 1 || got.Provider != syncedroute.ProviderOSM {
		t.Errorf("admission = %+v, stored route %s", got, stored.RouteID)
	}
}

func TestAdmitOmitsUnsuitableAssessments(t *testing.T) {
	cases := []struct {
		name       string
		assessment syncedroute.Assessment
		want       syncedroute.Reason
	}{
		{"outside Galicia", syncedroute.Assessment{Geography: geography.Result{Status: geography.Ineligible, Reason: geography.ReasonOutsideGalicia}}, syncedroute.ReasonOutsideGalicia},
		{"boundary band", syncedroute.Assessment{Geography: geography.Result{Status: geography.NeedsReview, Reason: geography.ReasonBoundaryUncertain}}, syncedroute.ReasonBoundaryUncertain},
		{"no geographic outcome", syncedroute.Assessment{}, syncedroute.ReasonBoundaryUncertain},
		{"likely duplicate of a private route", syncedroute.Assessment{
			Geography:  eligible().Geography,
			Duplicates: []duplicates.Candidate{{MatchKind: duplicates.MatchKindLikely}},
		}, syncedroute.ReasonDuplicate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{assessment: tc.assessment}
			_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), validRecord())
			assertOmitted(t, store, err, tc.want)
		})
	}
}

func assertOmitted(t *testing.T, store *fakeStore, err error, want syncedroute.Reason) {
	t.Helper()
	var omission *syncedroute.OmissionError
	if !errors.As(err, &omission) || omission.Reason != want {
		t.Fatalf("err = %v, want omission %q", err, want)
	}
	if len(store.stored) != 0 {
		t.Fatalf("an omitted record was stored: %+v", store.stored)
	}
}

func TestAdmitDurationBounds(t *testing.T) {
	for minutes, admitted := range map[int]bool{0: false, 1: true, 720: true, 721: false} {
		store := &fakeStore{assessment: eligible()}
		rec := validRecord()
		rec.DurationMinutes = minutes
		_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), rec)
		if admitted {
			if err != nil {
				t.Errorf("%d min: %v", minutes, err)
			}
			continue
		}
		assertOmitted(t, store, err, syncedroute.ReasonDuration)
	}
}

func TestAdmitAcceptsEveryAllowedProvenanceForm(t *testing.T) {
	day := time.Date(2025, 5, 2, 0, 0, 0, 0, time.UTC)
	cases := map[string]func(*syncedroute.Record){
		"dated OSM record": func(r *syncedroute.Record) {
			r.Source.UpdatedOn, r.Source.UpdatedOnKind = &day, syncedroute.UpdatedOnSourceRecord
		},
		"tourist Xunta stage with file date": func(r *syncedroute.Record) {
			r.Identity = syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/e05"}
			r.Source.UpdatedOn, r.Source.UpdatedOnKind = &day, syncedroute.UpdatedOnSourceFile
			r.Source.PortalUpdatedOn, r.Character = &day, syncedroute.CharacterTouristRoute
		},
		"Galician source description": func(r *syncedroute.Record) {
			text := "Descrición da fonte"
			r.DescriptionGL, r.Name.Language = &text, "gl"
		},
		"declared duration": func(r *syncedroute.Record) { r.DurationKind = syncedroute.DurationDeclared },
		"loop with equal ends": func(r *syncedroute.Record) {
			r.Track[3] = r.Track[0]
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			rec := validRecord()
			mutate(&rec)
			if _, err := newUseCase(&fakeStore{assessment: eligible()}, &fakePublisher{}).Admit(context.Background(), rec); err != nil {
				t.Fatalf("Admit: %v", err)
			}
		})
	}
}

func TestAdmitOmitsInvalidPoints(t *testing.T) {
	cases := map[string][]int{
		"two points": {0, 3}, "six points": {0, 1, 2, 3, 4, 5}, "start missing": {1, 2, 3}, "end missing": {0, 1, 2},
		"repeated vertex": {0, 0, 3}, "decreasing order": {0, 2, 1, 3}, "off the track": {0, 2, 4}, "negative": {-1, 0, 3},
	}
	for name, indices := range cases {
		t.Run(name, func(t *testing.T) {
			rec := validRecord()
			rec.Points = nil
			for _, index := range indices {
				rec.Points = append(rec.Points, syncedroute.Point{TrackIndex: index, AltitudeMeters: 250})
			}
			store := &fakeStore{assessment: eligible()}
			_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), rec)
			assertOmitted(t, store, err, syncedroute.ReasonPoints)
		})
	}
}

func TestAdmitRequiresThreeDistinctTrackPositions(t *testing.T) {
	rec := validRecord()
	rec.Track[2], rec.Track[3] = rec.Track[0], rec.Track[1]
	store := &fakeStore{assessment: eligible()}
	_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), rec)
	assertOmitted(t, store, err, syncedroute.ReasonPoints)
}

func TestAdmitAcceptsLoopWithThreeDistinctTrackPositions(t *testing.T) {
	rec := validRecord()
	rec.Track[3] = rec.Track[0]
	store := &fakeStore{assessment: eligible()}
	if _, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), rec); err != nil {
		t.Fatalf("Admit closed loop: %v", err)
	}
}

func TestAdmitOmitsIncompleteOrMalformedRecords(t *testing.T) {
	day := time.Date(2025, 5, 2, 0, 0, 0, 0, time.UTC)
	blank := " "
	cases := map[string]func(*syncedroute.Record){
		"unknown provider":            func(r *syncedroute.Record) { r.Identity.Provider = "ign" },
		"key of another provider":     func(r *syncedroute.Record) { r.Identity.Key = "0049/e05" },
		"zero relation":               func(r *syncedroute.Record) { r.Identity.Key = "relation/0" },
		"key with a trailing newline": func(r *syncedroute.Record) { r.Identity.Key += "\n" },
		"blank name":                  func(r *syncedroute.Record) { r.Name.Text = blank },
		"unknown name language":       func(r *syncedroute.Record) { r.Name.Language = "pt" },
		"blank description":           func(r *syncedroute.Record) { r.DescriptionGL = &blank },
		"one-vertex track":            func(r *syncedroute.Record) { r.Track = r.Track[:1] },
		"coordinate out of range":     func(r *syncedroute.Record) { r.Track[1].Latitude = 91 },
		"NaN coordinate":              func(r *syncedroute.Record) { r.Track[1].Longitude = math.NaN() },
		"zero distance":               func(r *syncedroute.Record) { r.DistanceMeters = 0 },
		"infinite distance":           func(r *syncedroute.Record) { r.DistanceMeters = math.Inf(1) },
		"negative ascent":             func(r *syncedroute.Record) { r.AscentMeters = -1 },
		"NaN ascent":                  func(r *syncedroute.Record) { r.AscentMeters = math.NaN() },
		"negative altitude":           func(r *syncedroute.Record) { r.Points[1].AltitudeMeters = -1 },
		"unknown duration kind":       func(r *syncedroute.Record) { r.DurationKind = "curated" },
		"unknown character":           func(r *syncedroute.Record) { r.Character = "official" },
		"plain HTTP source":           func(r *syncedroute.Record) { r.Source.URL = "http://www.openstreetmap.org/relation/1" },
		"source URL without a host":   func(r *syncedroute.Record) { r.Source.URL = "https:///relation/1" },
		"missing license":             func(r *syncedroute.Record) { r.Source.License = "" },
		"missing license URL":         func(r *syncedroute.Record) { r.Source.LicenseURL = "" },
		"missing attribution":         func(r *syncedroute.Record) { r.Source.Attribution = blank },
		"missing attribution URL":     func(r *syncedroute.Record) { r.Source.AttributionURL = "" },
		"missing author":              func(r *syncedroute.Record) { r.Source.Author = "" },
		"missing extraction instant":  func(r *syncedroute.Record) { r.Source.ExtractedAt = time.Time{} },
		"missing source version":      func(r *syncedroute.Record) { r.Source.Version = "" },
		"malformed content digest":    func(r *syncedroute.Record) { r.Source.ContentSHA256 = "ABC" },
		"unknown update kind":         func(r *syncedroute.Record) { r.Source.UpdatedOnKind = "portal" },
		"extraction kind with a date": func(r *syncedroute.Record) { r.Source.UpdatedOn = &day },
		"source kind without a date":  func(r *syncedroute.Record) { r.Source.UpdatedOnKind = syncedroute.UpdatedOnSourceFile },
		"missing elevation model":     func(r *syncedroute.Record) { r.Elevation.Model = "" },
		"missing elevation license":   func(r *syncedroute.Record) { r.Elevation.License = "" },
		"bad elevation license URL":   func(r *syncedroute.Record) { r.Elevation.LicenseURL = "creativecommons.org" },
		"missing elevation credit":    func(r *syncedroute.Record) { r.Elevation.Attribution = "" },
		"malformed elevation digest":  func(r *syncedroute.Record) { r.Elevation.InputSHA256 = "xyz" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			rec := validRecord()
			mutate(&rec)
			store := &fakeStore{assessment: eligible()}
			_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), rec)
			assertOmitted(t, store, err, syncedroute.ReasonInvalidRecord)
		})
	}
}

func TestAdmitKeepsStorageFailuresApartFromOmissions(t *testing.T) {
	cause := errors.New("connection reset at 42.880,-8.545")
	for name, tc := range map[string]struct{ err, want error }{
		"known identity":  {syncedroute.ErrIdentityExists, syncedroute.ErrIdentityExists},
		"storage failure": {cause, syncedroute.ErrStorageFailure},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newUseCase(&fakeStore{err: tc.err}, &fakePublisher{}).Admit(context.Background(), validRecord())
			var omission *syncedroute.OmissionError
			if !errors.Is(err, tc.want) || errors.As(err, &omission) {
				t.Fatalf("err = %v, want %v and no omission", err, tc.want)
			}
			if strings.Contains(err.Error(), "42.880") {
				t.Fatalf("error leaks its cause: %v", err)
			}
		})
	}
}

func admission() syncedroute.Admission {
	return syncedroute.Admission{Provider: syncedroute.ProviderXunta, RouteID: uuid.New(), RevisionNumber: 1}
}

func TestPublishStagesAndPromotesThroughTheSyncedPath(t *testing.T) {
	for name, stageErr := range map[string]error{"first attempt": nil, "already published": staging.ErrPublished} {
		t.Run(name, func(t *testing.T) {
			publisher := &fakePublisher{stageErr: stageErr, observed: publication.RouteState{PublicRevision: 1}}
			adm := admission()

			if _, err := newUseCase(&fakeStore{}, publisher).Publish(context.Background(), adm); err != nil {
				t.Fatalf("Publish: %v", err)
			}

			wantStage := staging.StageInput{RouteID: adm.RouteID, RevisionNumber: 1, Origin: routecatalog.OriginSynced}
			wantPromote := publication.PromoteInput{
				RouteID: adm.RouteID, RevisionNumber: 1, Actor: "sync:xunta",
				Origin: routecatalog.OriginSynced, Observed: publisher.observed,
			}
			if len(publisher.staged) != 1 || publisher.staged[0] != wantStage || len(publisher.promoted) != 1 || publisher.promoted[0] != wantPromote {
				t.Fatalf("staged %+v, promoted %+v", publisher.staged, publisher.promoted)
			}
		})
	}
}

func TestPublishNeverPromotesAfterAFailedStaging(t *testing.T) {
	publisher := &fakePublisher{stageErr: staging.ErrRegistryFailure}
	if _, err := newUseCase(&fakeStore{}, publisher).Publish(context.Background(), admission()); !errors.Is(err, staging.ErrRegistryFailure) {
		t.Fatalf("Publish: %v, want ErrRegistryFailure", err)
	}
	if len(publisher.promoted) != 0 {
		t.Fatalf("promoted %+v after a failed staging", publisher.promoted)
	}
}

func TestPublishKeepsTheCommittedResultWhileRetirementIsPending(t *testing.T) {
	adm := admission()
	got, err := newUseCase(&fakeStore{}, &fakePublisher{promoteErr: publication.ErrRetirementPending}).Publish(context.Background(), adm)
	if !errors.Is(err, publication.ErrRetirementPending) || got.RouteID != adm.RouteID {
		t.Fatalf("Publish = %+v, %v", got, err)
	}
}

func TestPublishRejectsAnUnknownProvider(t *testing.T) {
	publisher := &fakePublisher{}
	adm := admission()
	adm.Provider = "ign"
	if _, err := newUseCase(&fakeStore{}, publisher).Publish(context.Background(), adm); !errors.Is(err, syncedroute.ErrInvalidAdmission) {
		t.Fatalf("Publish: %v, want ErrInvalidAdmission", err)
	}
	if len(publisher.staged)+len(publisher.promoted) != 0 {
		t.Fatal("published under an unknown provider")
	}
}

func (p *fakePublisher) ReconcileOneAt(_ context.Context, key staging.RevisionKey, _ time.Time) staging.ReconcileOutcome {
	p.reconciled = append(p.reconciled, key)
	return staging.ReconcileOutcome{Err: p.retireErr}
}
