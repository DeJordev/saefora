package publicroute_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// syncedContent is the public content of a synced stage with an undetermined
// name language and no description.
func syncedContent() publicroute.SyncedContent {
	return publicroute.SyncedContent{
		SyncedText: publicroute.NewSyncedText(publicroute.SourceName{Text: "Sigüeiro-Santiago", Lang: "und"}, "xunta", "0049/e05", nil),
		Source: publicroute.Source{
			Provider: "xunta", URL: "https://abertos.xunta.gal/0049",
			License: "CC BY-SA 4.0", LicenseURL: "https://creativecommons.org/licenses/by-sa/4.0/",
			Attribution: "Fonte dos datos: Xunta de Galicia", AttributionURL: "https://abertos.xunta.gal",
			Author:      "Turismo de Galicia",
			ExtractedOn: reviewedOn, UpdatedOn: reviewedOn.AddDate(0, -1, 0), UpdatedOnKind: "source_file",
			DurationKind: "estimated", Character: "tourist_route",
			Elevation: publicroute.ElevationSource{
				Model: "IGN MDT25", License: "CC BY 4.0",
				LicenseURL: "https://creativecommons.org/licenses/by/4.0/", Attribution: "scne.es",
			},
		},
	}
}

// syncedRecordOf drops r's manual content in favour of content.
func syncedRecordOf(r publicroute.Record, content publicroute.SyncedContent) publicroute.Record {
	r.NameGL, r.ShortDescriptionGL = "", ""
	r.Author, r.Source, r.RightsBasis, r.PublicAttribution = "", "", "", ""
	r.AccessReviewedOn = time.Time{}
	r.Synced = &content
	return r
}

func TestGetPresentsASyncedRevisionWithItsProvenanceAndNoManualContent(t *testing.T) {
	content := syncedContent()
	manual, err := get(t, publishedRecord())
	if err != nil {
		t.Fatalf("get manual: %v", err)
	}

	got, err := get(t, syncedRecordOf(publishedRecord(), content))
	if err != nil {
		t.Fatalf("get synced: %v", err)
	}

	want := manual
	want.Name, want.ShortDescription, want.AccessReviewedOn = publicroute.Text{}, publicroute.Text{}, time.Time{}
	want.Rights = publicroute.Rights{
		Author: "Turismo de Galicia", Source: "https://abertos.xunta.gal/0049",
		Basis: "open_license", PublicAttribution: "Fonte dos datos: Xunta de Galicia",
	}
	want.Synced = &content
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("route =\n%+v\nwant\n%+v", got, want)
	}
}

func TestListKeepsSyncedAndManualSummariesApart(t *testing.T) {
	text := publicroute.NewSyncedText(
		publicroute.SourceName{Text: "Ruta da Pedra e da Auga", Lang: "gl"}, "osm", "relation/1", ptr("Ruta por muíños."),
	)
	synced := summaryRecord(idNumber(1))
	synced.NameGL, synced.ShortDescriptionGL, synced.Synced = "", "", &text

	page, err := listWith(&fakeLister{records: []publicroute.SummaryRecord{synced, summaryRecord(idNumber(2))}}, publicroute.ListRequest{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	common := func(id uuid.UUID) publicroute.Summary {
		return publicroute.Summary{ID: id, DistanceMeters: 1234.5, AscentMeters: 120, IntendedDurationMinutes: 185, Extent: synced.Extent}
	}
	want := []publicroute.Summary{common(idNumber(1)), common(idNumber(2))}
	want[0].Synced = &text
	want[1].Name = publicroute.Text{GL: "Ruta do Tambre"}
	want[1].ShortDescription = publicroute.Text{GL: "Ruta pola beira do río."}
	if !reflect.DeepEqual(page.Items, want) {
		t.Fatalf("items =\n%+v\nwant\n%+v", page.Items, want)
	}
}
