package adminapp

import (
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

func decodeTestPatch(t *testing.T, body string) (drafts.EditInput, error) {
	t.Helper()
	return readEditPatch(writeJSONFile(t, body))
}

func TestEditPatch_OmittedKeysKeepStoredValues(t *testing.T) {
	got, err := decodeTestPatch(t, `{"name_gl":"Camiño"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := drafts.EditInput{NameGL: drafts.Set("Camiño")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestEditPatch_NullClearsOptionalFields(t *testing.T) {
	got, err := decodeTestPatch(t, `{
		"name_gl": null, "short_description_gl": null, "name_es": null,
		"short_description_es": null, "author": null, "rights_basis": null,
		"rights_description": null, "public_attribution": null,
		"permission_evidence_reference": null, "rights_review_status": null,
		"access_review_status": null, "editorial_ascent_source": null,
		"rights_reviewed_at": null, "access_reviewed_at": null,
		"permission_expires_at": null, "intended_duration_minutes": null,
		"editorial_ascent_meters": null
	}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := drafts.EditInput{
		NameGL: drafts.Clear[string](), ShortDescriptionGL: drafts.Clear[string](),
		NameES: drafts.Clear[string](), ShortDescriptionES: drafts.Clear[string](),
		Author: drafts.Clear[string](), RightsBasis: drafts.Clear[string](),
		RightsDescription: drafts.Clear[string](), PublicAttribution: drafts.Clear[string](),
		PermissionEvidenceReference: drafts.Clear[string](), RightsReviewStatus: drafts.Clear[string](),
		AccessReviewStatus: drafts.Clear[string](), EditorialAscentSource: drafts.Clear[string](),
		RightsReviewedAt: drafts.Clear[time.Time](), AccessReviewedAt: drafts.Clear[time.Time](),
		PermissionExpiresAt: drafts.Clear[time.Time](), IntendedDurationMinutes: drafts.Clear[int](),
		EditorialAscentMeters: drafts.Clear[float64](),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestEditPatch_ValuesAreMappedAndTimesNormalizedToUTC(t *testing.T) {
	got, err := decodeTestPatch(t, `{
		"source": "Federación", "rights_basis": "license",
		"rights_reviewed_at": "2026-09-28T12:30:00+02:00",
		"permission_expires_at": "2027-01-01T00:00:00.5Z",
		"intended_duration_minutes": 240, "editorial_ascent_meters": 812.5,
		"editorial_ascent_source": "IGN MDT05", "spanish_reviewed": true
	}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	source, reviewed := "Federación", true
	want := drafts.EditInput{
		Source:                  &source,
		RightsBasis:             drafts.Set("license"),
		RightsReviewedAt:        drafts.Set(time.Date(2026, 9, 28, 10, 30, 0, 0, time.UTC)),
		PermissionExpiresAt:     drafts.Set(time.Date(2027, 1, 1, 0, 0, 0, 500_000_000, time.UTC)),
		IntendedDurationMinutes: drafts.Set(240),
		EditorialAscentMeters:   drafts.Set(812.5),
		EditorialAscentSource:   drafts.Set("IGN MDT05"),
		SpanishReviewed:         &reviewed,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got.RightsReviewedAt.Value.Location() != time.UTC {
		t.Fatalf("expected UTC, got %v", got.RightsReviewedAt.Value.Location())
	}
}

func TestEditPatch_PointsReplaceTheOrderedSelection(t *testing.T) {
	got, err := decodeTestPatch(t, `{"points": [
		{"gpx_index": 0},
		{"gpx_index": 7, "editorial_altitude": {"altitude_meters": 412.5, "source": "IGN"}}
	]}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []drafts.PointSelection{
		{GPXIndex: 0},
		{GPXIndex: 7, EditorialAltitude: &drafts.EditorialAltitude{AltitudeMeters: 412.5, Source: "IGN"}},
	}
	if got.Points == nil || !reflect.DeepEqual(*got.Points, want) {
		t.Fatalf("got %+v, want %+v", got.Points, want)
	}

	cleared, err := decodeTestPatch(t, `{"points": []}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleared.Points == nil || len(*cleared.Points) != 0 {
		t.Fatalf("an empty array must clear the selection, got %+v", cleared.Points)
	}
}

func TestEditPatch_RejectsInvalidPatchesWithFieldSpecificSafeMessages(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"empty patch", `{}`, "edit file contains no editorial field"},
		{"unknown key", `{"name_gl":"a","title":"PRIVATE-VALUE"}`, `unknown field "title"`},
		{"text type", `{"author": 12345}`, `field "author" must be a string or null`},
		{"source null", `{"source": null}`, `field "source" must be a string`},
		{"source type", `{"source": ["PRIVATE-VALUE"]}`, `field "source" must be a string`},
		{"time without offset", `{"rights_reviewed_at": "2026-09-28T10:00:00"}`, `field "rights_reviewed_at" must be an RFC 3339 timestamp with an offset, or null`},
		{"time garbage", `{"access_reviewed_at": "PRIVATE-VALUE"}`, `field "access_reviewed_at" must be an RFC 3339 timestamp with an offset, or null`},
		{"duration fraction", `{"intended_duration_minutes": 1.5}`, `field "intended_duration_minutes" must be an integer or null`},
		{"duration text", `{"intended_duration_minutes": "PRIVATE-VALUE"}`, `field "intended_duration_minutes" must be an integer or null`},
		{"ascent text", `{"editorial_ascent_meters": "PRIVATE-VALUE"}`, `field "editorial_ascent_meters" must be a number or null`},
		{"spanish null", `{"spanish_reviewed": null}`, `field "spanish_reviewed" must be a boolean`},
		{"points null", `{"points": null}`, `field "points" must be an array`},
		{"points object", `{"points": {"gpx_index": 1}}`, `field "points" must be an array`},
		{"point missing index", `{"points": [{"gpx_index": 1}, {}]}`, `points[1]: field "gpx_index" is required`},
		{"point index type", `{"points": [{"gpx_index": "PRIVATE-VALUE"}]}`, `points[0]: field "gpx_index" has the wrong type`},
		{"point unknown key", `{"points": [{"gpx_index": 1, "lat": 42.1}]}`, `points[0]: unknown field "lat"`},
		{"altitude unknown key", `{"points": [{"gpx_index": 1, "editorial_altitude": {"altitude_meters": 1, "source": "a", "x": 1}}]}`, `points[0]: unknown field "x"`},
		{"altitude missing value", `{"points": [{"gpx_index": 1, "editorial_altitude": {"source": "a"}}]}`, `points[0]: field "editorial_altitude.altitude_meters" is required`},
		{"altitude missing source", `{"points": [{"gpx_index": 1, "editorial_altitude": {"altitude_meters": 1}}]}`, `points[0]: field "editorial_altitude.source" is required`},
		{"point not object", `{"points": ["PRIVATE-VALUE"]}`, `points[0]: must be a JSON object`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeTestPatch(t, tc.body)
			if err == nil {
				t.Fatal("expected an error")
			}
			if err.Error() != tc.want {
				t.Fatalf("got %q, want %q", err.Error(), tc.want)
			}
			assertForbiddenSubstrings(t, err.Error(), []string{"PRIVATE-VALUE", "PRIVATE-DIR"})
		})
	}
}
