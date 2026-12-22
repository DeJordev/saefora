//go:build integration

package integration_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// syncedSlotsArea covers every syncedRecord slot and no other fixture track.
var syncedSlotsArea = publicroute.Area{West: -8.103, South: 42.61, East: -8.099, North: 42.79}

// publishSynced admits and publishes record and returns its route id.
func (f stagingFixture) publishSynced(t *testing.T, record syncedroute.Record) uuid.UUID {
	t.Helper()
	adm := f.admit(t, record)
	if _, err := f.synced(nil).Publish(context.Background(), adm); err != nil {
		t.Fatalf("publish synced record: %v", err)
	}
	return adm.RouteID
}

// openStreetMapRecord returns a synthetic OSM route in slot with a Galician
// name and description whose only known date is its extraction, at 22:30 UTC
// of 30 June: already 1 July in Galicia.
func openStreetMapRecord(slot int) syncedroute.Record {
	record := syncedRecord(slot)
	description := "Descrición da fonte."
	record.Identity = syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: "relation/999999999001"}
	record.Name = syncedroute.Name{Text: "Ruta sintética", Language: "gl"}
	record.DescriptionGL, record.Character = &description, ""
	record.DurationMinutes, record.DurationKind = 120, syncedroute.DurationDeclared
	record.Source.URL = "https://www.openstreetmap.org/relation/999999999001"
	record.Source.ExtractedAt = time.Date(2026, 6, 30, 22, 30, 0, 0, time.UTC)
	record.Source.UpdatedOn, record.Source.UpdatedOnKind = nil, syncedroute.UpdatedOnExtraction
	record.Source.PortalUpdatedOn = nil
	return record
}

// wantSyncedContent is the public content of record, whose dates are given.
func wantSyncedContent(record syncedroute.Record, extractedOn, updatedOn time.Time) publicroute.SyncedContent {
	source, elevation := record.Source, record.Elevation
	return publicroute.SyncedContent{
		SyncedText: publicroute.NewSyncedText(
			publicroute.SourceName{Text: record.Name.Text, Lang: record.Name.Language},
			string(record.Identity.Provider), record.Identity.Key, record.DescriptionGL,
		),
		Source: publicroute.Source{
			Provider: string(record.Identity.Provider), URL: source.URL,
			License: source.License, LicenseURL: source.LicenseURL,
			Attribution: source.Attribution, AttributionURL: source.AttributionURL, Author: source.Author,
			ExtractedOn: extractedOn, UpdatedOn: updatedOn, UpdatedOnKind: source.UpdatedOnKind,
			DurationKind: record.DurationKind, Character: record.Character,
			Elevation: publicroute.ElevationSource{
				Model: elevation.Model, License: elevation.License,
				LicenseURL: elevation.LicenseURL, Attribution: elevation.Attribution,
			},
		},
	}
}

func TestRouteCatalogSyncedReading_DetailCarriesTheProvenanceOfItsSource(t *testing.T) {
	f := newStagingFixture(t)
	xunta, osm := syncedRecord(1), openStreetMapRecord(2)
	extracted := reviewTime.In(madrid(t))
	extractedDay := time.Date(extracted.Year(), extracted.Month(), extracted.Day(), 0, 0, 0, 0, time.UTC)
	july1 := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		record syncedroute.Record
		want   publicroute.SyncedContent
	}{
		"dated source file without description": {xunta, wantSyncedContent(xunta, extractedDay, *xunta.Source.UpdatedOn)},
		"only an extraction date":               {osm, wantSyncedContent(osm, july1, july1)},
	} {
		t.Run(name, func(t *testing.T) {
			routeID := f.publishSynced(t, tc.record)
			got, err := publicReaderAt(f, time.Now()).Get(context.Background(), routeID)
			if err != nil {
				t.Fatalf("read synced route: %v", err)
			}
			if got.Synced == nil || !reflect.DeepEqual(*got.Synced, tc.want) {
				t.Fatalf("synced content =\n%+v\nwant\n%+v", got.Synced, tc.want)
			}
			if got.Name != (publicroute.Text{}) || got.ShortDescription != (publicroute.Text{}) || !got.AccessReviewedOn.IsZero() {
				t.Fatalf("a synced route carries manual content: %+v", got)
			}
			assertSyncedMeasures(t, got, tc.record)
			assertSyncedEvaluationInput(t, f, got)
		})
	}
}

func assertSyncedMeasures(t *testing.T, got publicroute.Route, record syncedroute.Record) {
	t.Helper()
	if got.DistanceMeters != record.DistanceMeters || got.AscentMeters != record.AscentMeters ||
		got.IntendedDurationMinutes != record.DurationMinutes || !slices.EqualFunc(got.Track, record.Track, sameCoordinate) {
		t.Fatalf("synced measures = %+v, want those of %+v", got, record)
	}
	for i, p := range got.Points {
		want := record.Points[i]
		if !sameCoordinate(p.Coordinate, record.Track[want.TrackIndex]) || p.AltitudeMeters == nil || *p.AltitudeMeters != want.AltitudeMeters {
			t.Fatalf("point %d = %+v, want %+v", i, p, want)
		}
	}
}

// assertSyncedEvaluationInput proves that the same revision can be evaluated
// with one confirmed target per point.
func assertSyncedEvaluationInput(t *testing.T, f stagingFixture, route publicroute.Route) {
	t.Helper()
	input, err := evaluationInputAt(f.store, time.Now()).GetEvaluationInput(context.Background(), route.ID)
	if err != nil {
		t.Fatalf("read synced evaluation input: %v", err)
	}
	if !reflect.DeepEqual(input.Route, route) || len(input.Targets) != len(route.Points) {
		t.Fatalf("evaluation input = %+v, want the public route and its targets", input)
	}
}

func TestRouteCatalogSyncedReading_ListKeepsOriginsApartAndFiltersByDuration(t *testing.T) {
	f := newStagingFixture(t)
	xunta, osm := syncedRecord(1), openStreetMapRecord(2)
	// No real stage of the dataset has this code.
	xunta.Identity.Key, xunta.Name.Text = "0390/e99", "ETAPA_SINTÉTICA-FIN"
	xuntaID, osmID := f.publishSynced(t, xunta), f.publishSynced(t, osm)
	manualID := f.importApprovedPublicDetailTrack(t, 1)
	f.publishFirst(t, manualID)

	everywhere := publicroute.Area{West: -8.36, South: 42.61, East: -8.099, North: 42.79}
	items := f.listSummaries(t, publicroute.ListRequest{Area: &everywhere})
	want := map[uuid.UUID]*publicroute.SyncedText{
		xuntaID: {
			Name:        publicroute.SourceName{Text: "ETAPA_SINTÉTICA-FIN", Lang: "und"},
			DisplayName: "Etapa Sintética – Fin", Camino: "inverno",
		},
		osmID: {
			Name:        publicroute.SourceName{Text: "Ruta sintética", Lang: "gl"},
			DisplayName: "Ruta sintética", DescriptionGL: osm.DescriptionGL,
		},
		manualID: nil,
	}
	if len(items) != len(want) {
		t.Fatalf("listed %d routes, want %d: %+v", len(items), len(want), items)
	}
	for id, text := range want {
		item := items[id]
		if !reflect.DeepEqual(item.Synced, text) || (item.Name.GL == "") != (text != nil) || (item.ShortDescription.GL == "") != (text != nil) {
			t.Fatalf("summary of %s = %+v, want synced %+v", id, item, text)
		}
	}

	maximum := 719
	short := f.listSummaries(t, publicroute.ListRequest{Area: &syncedSlotsArea, MaxDurationMinutes: &maximum})
	if _, found := short[osmID]; !found || len(short) != 1 {
		t.Fatalf("routes up to 719 minutes = %+v, want only the 120-minute one", short)
	}
}

// listSummaries returns the summaries of request's single page by route id.
func (f stagingFixture) listSummaries(t *testing.T, request publicroute.ListRequest) map[uuid.UUID]publicroute.Summary {
	t.Helper()
	page, err := publicroute.NewListUseCase(f.store, time.Now).List(context.Background(), request)
	if err != nil {
		t.Fatalf("list public routes: %v", err)
	}
	items := make(map[uuid.UUID]publicroute.Summary, len(page.Items))
	for _, item := range page.Items {
		items[item.ID] = item
	}
	return items
}

func TestRouteCatalogSyncedReading_RefusesASyncedRevisionWithoutProvenance(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.publishSynced(t, syncedRecord(3))
	if _, err := f.pool.Exec(ctx, `DELETE FROM route_revision_sources WHERE route_id = $1`, routeID); err != nil {
		t.Fatalf("remove provenance: %v", err)
	}

	if _, err := publicReaderAt(f, time.Now()).Get(ctx, routeID); !errors.Is(err, publicroute.ErrCorruptData) {
		t.Fatalf("detail without provenance: %v, want ErrCorruptData", err)
	}
	if _, err := evaluationInputAt(f.store, time.Now()).GetEvaluationInput(ctx, routeID); !errors.Is(err, publicroute.ErrCorruptData) {
		t.Fatalf("evaluation input without provenance: %v, want ErrCorruptData", err)
	}
	_, err := publicroute.NewListUseCase(f.store, time.Now).List(ctx, publicroute.ListRequest{Area: &syncedSlotsArea})
	if !errors.Is(err, publicroute.ErrCorruptData) {
		t.Fatalf("list without provenance: %v, want ErrCorruptData", err)
	}
}
