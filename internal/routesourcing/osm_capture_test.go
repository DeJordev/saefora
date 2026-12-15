package routesourcing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
)

var extractedAt = time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)

type relationFake struct {
	body      []byte
	err       error
	requested []int64
	onFetch   func()
	// current answers Current; confirmed lists its requests.
	current   func(id int64) ([]byte, error)
	confirmed []int64
}

func (f *relationFake) Current(_ context.Context, id int64) ([]byte, error) {
	f.confirmed = append(f.confirmed, id)
	if f.current == nil {
		return nil, errUnavailable
	}
	return f.current(id)
}

func (f *relationFake) Relation(_ context.Context, id int64) ([]byte, error) {
	f.requested = append(f.requested, id)
	if f.onFetch != nil {
		f.onFetch()
	}
	return f.body, f.err
}

type coverageFake struct {
	coverage mdt25.Coverage
	err      error
	track    []routecatalog.Coordinate
}

func (f *coverageFake) Coverage(_ context.Context, track []routecatalog.Coordinate) (mdt25.Coverage, error) {
	f.track = track
	return f.coverage, f.err
}

func sampleRelation(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("osm/testdata/relation-5434597-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// sampleCoverage decodes the pinned window, optionally edited, under digest.
func sampleCoverage(t *testing.T, digest string, edit func([]byte) []byte) mdt25.Coverage {
	t.Helper()
	body, err := os.ReadFile("derive/testdata/ign-mdt25-prg170.asc")
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		body = edit(body)
	}
	grid, err := derive.DecodeGrid(bytes.NewReader(body), "multipart/mixed; boundary=wcs")
	if err != nil {
		t.Fatal(err)
	}
	return mdt25.Coverage{Grid: grid, SHA256: digest}
}

func replace(old, replacement string) func([]byte) []byte {
	return func(body []byte) []byte { return bytes.Replace(body, []byte(old), []byte(replacement), 1) }
}

// osmCapturer captures an inventory that admits only the seed relation.
func osmCapturer(relations *relationFake, coverage *coverageFake, catalog *fixtureCatalog, at time.Time) OSMCapture {
	return OSMCapture{Overpass: &overpassFake{body: overpassInventory(at, map[int64]string{5434597: "PR-G 170"})},
		Relations: relations, Elevation: coverage, Inventory: catalog, Identities: catalog, Archive: &archiveFake{},
		Now: func() time.Time { return at }}
}

func captureOne(t *testing.T, relations *relationFake, coverage *coverageFake, catalog *fixtureCatalog, at time.Time) (CapturedRecord, Capture) {
	t.Helper()
	capture := osmCapturer(relations, coverage, catalog, at).Capture(context.Background(), ConfirmAbsences)
	if capture.Scope != osmScope() || !capture.Complete || len(capture.Records) != 1 {
		t.Fatalf("capture = %+v, want one record of a complete OSM scope", capture)
	}
	return capture.Records[0], capture
}

var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func TestOSMCaptureAssemblesTheInventoryWithProvenance(t *testing.T) {
	relations := &relationFake{body: sampleRelation(t)}
	coverage := &coverageFake{coverage: sampleCoverage(t, "elevation-digest", nil)}
	capture := osmCapturer(relations, coverage, newCatalog(), extractedAt).Capture(context.Background(), ConfirmAbsences)
	if !slices.Equal(relations.requested, []int64{5434597}) || capture.Err != nil || len(capture.Withdrawals) != 0 || len(capture.Records) != 1 {
		t.Fatalf("requested %v, capture = %+v", relations.requested, capture)
	}
	entry := capture.Records[0]
	if entry.Err != nil || entry.Omission != nil || !slices.Equal(coverage.track, entry.Record.Track) {
		t.Fatalf("seed not captured over its own track: err %v, omission %v", entry.Err, entry.Omission)
	}
	if want := []string{"pruned dangling way 1474358700 (6.7 m)"}; !slices.Equal(entry.Notes, want) {
		t.Fatalf("notes = %q, want %q", entry.Notes, want)
	}
	assertSeedMeasures(t, entry.Record)
	assertOSMProvenance(t, entry.Record)
}

// seedMeasures summarizes a record with rounded measurements.
type seedMeasures struct {
	Identity                syncedroute.Identity
	Name                    syncedroute.Name
	Vertices                int
	Distance, Ascent        float64
	Duration                int
	DurationKind, Character string
	Points                  string
	Described               bool
}

func assertSeedMeasures(t *testing.T, got syncedroute.Record) {
	t.Helper()
	points := ""
	for _, p := range got.Points {
		points += fmt.Sprintf("%d:%.1f ", p.TrackIndex, p.AltitudeMeters)
	}
	summary := seedMeasures{got.Identity, got.Name, len(got.Track), math.Round(got.DistanceMeters), got.AscentMeters,
		got.DurationMinutes, got.DurationKind, got.Character, points, got.DescriptionGL != nil}
	want := seedMeasures{osm("relation/5434597"), syncedroute.Name{Text: "Ruta da Pedra e da Auga", Language: "gl"}, 355, 6620, 254,
		126, syncedroute.DurationEstimated, "", "0:11.0 169:76.4 354:261.7 ", false}
	if summary != want {
		t.Fatalf("record = %+v\nwant     %+v", summary, want)
	}
}

func assertOSMProvenance(t *testing.T, got syncedroute.Record) {
	t.Helper()
	source := got.Source
	if updated := time.Date(2026, 2, 5, 9, 23, 36, 0, time.UTC); source.UpdatedOn == nil || !source.UpdatedOn.Equal(updated) {
		t.Fatalf("updatedOn = %v, want the relation version date", source.UpdatedOn)
	}
	if !digestPattern.MatchString(source.ContentSHA256) {
		t.Fatalf("content digest = %q", source.ContentSHA256)
	}
	want := syncedroute.Source{
		URL: "https://www.openstreetmap.org/relation/5434597", License: "ODbL 1.0",
		LicenseURL: "https://opendatacommons.org/licenses/odbl/1-0/", Attribution: "© Contribuidores de OpenStreetMap",
		AttributionURL: "https://www.openstreetmap.org/copyright", Author: "Contribuidores de OpenStreetMap",
		ExtractedAt: extractedAt, UpdatedOn: source.UpdatedOn, UpdatedOnKind: syncedroute.UpdatedOnSourceRecord,
		Version: "15", ContentSHA256: source.ContentSHA256,
	}
	if source != want {
		t.Fatalf("source = %+v\nwant     %+v", source, want)
	}
	if got.Elevation != (syncedroute.Elevation{Model: "IGN MDT25", License: "CC BY 4.0",
		LicenseURL: "https://creativecommons.org/licenses/by/4.0/", Attribution: "scne.es", InputSHA256: "elevation-digest"}) {
		t.Fatalf("elevation = %+v", got.Elevation)
	}
}

func TestOSMCaptureDigestCoversContentAndVersionButNotExtractionOrTransport(t *testing.T) {
	seed := sampleRelation(t)
	digest := func(relation []byte, coverage mdt25.Coverage, at time.Time) string {
		entry, _ := captureOne(t, &relationFake{body: relation}, &coverageFake{coverage: coverage}, newCatalog(), at)
		if entry.Err != nil || entry.Omission != nil {
			t.Fatalf("capture failed: %v %v", entry.Err, entry.Omission)
		}
		return entry.Record.Source.ContentSHA256
	}
	base := digest(seed, sampleCoverage(t, "a", nil), extractedAt)
	for name, same := range map[string]string{
		"later extraction":     digest(seed, sampleCoverage(t, "a", nil), extractedAt.Add(time.Hour)),
		"other response bytes": digest(seed, sampleCoverage(t, "b", nil), extractedAt),
	} {
		if same != base {
			t.Errorf("%s changed the content digest", name)
		}
	}
	for name, other := range map[string]string{
		"new relation version": digest(replace(`version="15" changeset="178129808"`, `version="16" changeset="178129808"`)(seed),
			sampleCoverage(t, "a", nil), extractedAt),
		"new version date": digest(replace(`version="15" changeset="178129808" timestamp="2026-02-05T09:23:36Z"`,
			`version="15" changeset="178129808" timestamp="2026-03-01T08:00:00Z"`)(seed), sampleCoverage(t, "a", nil), extractedAt),
		"renamed relation": digest(replace(`k="name:gl" v="Ruta da Pedra e da Auga"`, `k="name:gl" v="Ruta da Auga"`)(seed), sampleCoverage(t, "a", nil), extractedAt),
		"other elevation":  digest(seed, sampleCoverage(t, "a", replace("yllcorner    42.460000000000", "yllcorner    42.460100000000")), extractedAt),
	} {
		if other == base {
			t.Errorf("%s kept the content digest", name)
		}
	}
}

func TestOSMCaptureClassifiesEachRelation(t *testing.T) {
	seed, lostRef := sampleRelation(t), replace(`k="ref" v="PR-G 170"`, `k="ref" v="PR-G 170; GR 58"`)(sampleRelation(t))
	id := osm("relation/5434597")
	farAway := func(body []byte) []byte {
		return bytes.Replace(body, []byte("xllcorner    -8.778"), []byte("xllcorner    -7.778"), 1)
	}
	for _, tc := range []struct {
		name      string
		relations relationFake
		coverage  coverageFake
		known     func(*fixtureCatalog)
		err       error
		omission  string
		evidence  *WithdrawalEvidence
	}{
		{name: "deleted relation", relations: relationFake{err: osmapi.ErrRelationGone}, err: osmapi.ErrRelationGone},
		{name: "unavailable relation", relations: relationFake{err: osmapi.ErrUnavailable}, err: osmapi.ErrUnavailable},
		{name: "malformed relation", relations: relationFake{body: []byte("<osm>")}, err: errAny},
		{name: "lost reference of a public route", relations: relationFake{body: lostRef}, known: func(c *fixtureCatalog) { c.seed(id, 3) },
			omission: "ref_not_admitted", evidence: &WithdrawalEvidence{Identity: id, PublicRevision: 3, Cause: ConfirmedIneligible}},
		{name: "lost reference of a pending route", relations: relationFake{body: lostRef}, known: func(c *fixtureCatalog) { c.seed(id, 0).Latest.Number = 2 },
			omission: "ref_not_admitted", evidence: &WithdrawalEvidence{Identity: id, PendingRevision: 2, Cause: ConfirmedIneligible}},
		{name: "lost reference of an unknown route", relations: relationFake{body: lostRef}, omission: "ref_not_admitted"},
		{name: "lost reference of a withdrawn route", relations: relationFake{body: lostRef},
			known: func(c *fixtureCatalog) { c.seed(id, 3).Withdrawn = true }, omission: "ref_not_admitted"},
		{name: "lost reference without catalog state", relations: relationFake{body: lostRef},
			known: func(c *fixtureCatalog) { c.findErr = errUnavailable }, err: errUnavailable, omission: "ref_not_admitted"},
		{name: "unnamed relation", relations: relationFake{body: replace(`k="name:gl" v=`, `k="note:gl" v=`)(replace(`k="name:es" v="Ruta de`, `k="note:es" v="Ruta de`)(replace("v=\"6.6\"/>\n  <tag k=\"name\"", "v=\"6.6\"/>\n  <tag k=\"note\"")(seed)))},
			known: func(c *fixtureCatalog) { c.seed(id, 3) }, omission: "missing_name"},
		{name: "unavailable coverage", relations: relationFake{body: seed}, coverage: coverageFake{err: mdt25.ErrUnavailable}, err: mdt25.ErrUnavailable},
		{name: "unreadable coverage", relations: relationFake{body: seed}, coverage: coverageFake{err: derive.ErrElevationUnavailable}, omission: "elevation_unavailable"},
		{name: "coverage outside the track", relations: relationFake{body: seed}, coverage: coverageFake{coverage: sampleCoverage(t, "a", farAway)}, omission: "elevation_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := newCatalog()
			if tc.known != nil {
				tc.known(catalog)
			}
			entry, capture := captureOne(t, &tc.relations, &tc.coverage, catalog, extractedAt)
			assertCaptured(t, entry, capture, tc.err, tc.omission, tc.evidence)
		})
	}
}

// errAny accepts any operational error.
var errAny = errors.New("any error")

func assertCaptured(t *testing.T, entry CapturedRecord, capture Capture, wantErr error, omission string, evidence *WithdrawalEvidence) {
	t.Helper()
	if entry.Record.Identity != osm("relation/5434597") || capture.Err != nil {
		t.Fatalf("identity %v, capture error %v", entry.Record.Identity, capture.Err)
	}
	if (wantErr == nil) != (entry.Err == nil) || wantErr != nil && wantErr != errAny && !errors.Is(entry.Err, wantErr) {
		t.Fatalf("error = %v, want %v", entry.Err, wantErr)
	}
	if got := omissionReason(entry.Omission); got != omission {
		t.Fatalf("omission = %v, want %q", entry.Omission, omission)
	}
	want := []WithdrawalEvidence{}
	if evidence != nil {
		want = append(want, *evidence)
	}
	if !slices.Equal(capture.Withdrawals, want) {
		t.Fatalf("withdrawals = %+v, want %+v", capture.Withdrawals, want)
	}
}

func omissionReason(err error) string {
	var omission *osmapi.Omission
	switch {
	case err == nil:
		return ""
	case errors.As(err, &omission):
		return string(omission.Reason)
	case errors.Is(err, derive.ErrElevationUnavailable):
		return derive.ErrElevationUnavailable.Error()
	}
	return err.Error()
}

func TestOSMCaptureWithdrawsARouteThatLostItsReference(t *testing.T) {
	id := osm("relation/5434597")
	catalog := newCatalog()
	catalog.seed(id, 1)
	lostRef := replace(`k="ref" v="PR-G 170"`, `k="ref" v="Ruta local"`)(sampleRelation(t))
	_, capture := captureOne(t, &relationFake{body: lostRef}, &coverageFake{}, catalog, extractedAt)

	report := catalog.syncer().Run(context.Background(), []Capture{capture})[0]
	assertOutcomes(t, report, Withdrawn)
	if !catalog.known[id].Withdrawn {
		t.Fatal("route that lost its admitted reference stays public")
	}
}

func TestOSMCaptureStopsAtTheCallersCancellation(t *testing.T) {
	for _, tc := range []struct {
		name           string
		cancelOnFetch  bool
		requests, kept int
	}{
		{"before the first relation", false, 0, 0},
		{"while fetching the first relation", true, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			relations := &relationFake{err: context.Canceled}
			if tc.cancelOnFetch {
				relations.onFetch = cancel
			}
			capturer := osmCapturer(relations, &coverageFake{}, newCatalog(), extractedAt)
			capturer.Overpass = &overpassFake{body: overpassInventory(extractedAt, map[int64]string{1: "GR 1", 2: "GR 2"}),
				onFetch: func() {
					if !tc.cancelOnFetch {
						cancel()
					}
				}}
			capture := capturer.Capture(ctx, ConfirmAbsences)
			if !errors.Is(capture.Err, context.Canceled) || len(relations.requested) != tc.requests || len(capture.Records) != tc.kept {
				t.Fatalf("capture = %+v after %v requests", capture, relations.requested)
			}
		})
	}
}

func TestOSMCaptureKeepsADeclaredDuration(t *testing.T) {
	declared := replace(`<tag k="distance" v="6.6"/>`, `<tag k="distance" v="6.6"/><tag k="duration" v="02:00"/>`)(sampleRelation(t))
	coverage := sampleCoverage(t, "a", nil)

	entry, _ := captureOne(t, &relationFake{body: declared}, &coverageFake{coverage: coverage}, newCatalog(), extractedAt)
	if got := entry.Record; got.DurationMinutes != 120 || got.DurationKind != syncedroute.DurationDeclared {
		t.Fatalf("duration = %d %s, want the declared 120 min", got.DurationMinutes, got.DurationKind)
	}
}

func TestExpectedDerivationOmissions(t *testing.T) {
	for _, err := range []error{derive.ErrElevationUnavailable, derive.ErrInsufficientEvaluationPoints, derive.ErrDurationOutOfRange} {
		if !expectedDerivationOmission(fmt.Errorf("derive: %w", err)) {
			t.Errorf("%v is not an omission", err)
		}
	}
	if expectedDerivationOmission(errUnavailable) || expectedDerivationOmission(nil) {
		t.Fatal("an operational error or success is an omission")
	}
}
