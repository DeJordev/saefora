package routesourcing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	xuntaapi "github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

var seedXuntaID = syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/e05"}

type xuntaFixture struct {
	dataset xuntaapi.Dataset
	err     error
}

func (f xuntaFixture) Fetch(context.Context, string) (xuntaapi.Dataset, error) {
	return f.dataset, f.err
}

type xuntaFixtureTransport func(*http.Request) (*http.Response, error)

func (f xuntaFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func xuntaSample(t *testing.T) xuntaapi.Dataset {
	t.Helper()
	portal, err := os.ReadFile("xunta/testdata/xunta-0049.html")
	if err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile("xunta/testdata/xunta-0049.kmz")
	if err != nil {
		t.Fatal(err)
	}
	transport := xuntaFixtureTransport(func(req *http.Request) (*http.Response, error) {
		data := portal
		header := make(http.Header)
		if req.URL.String() != xuntaapi.DatasetURL("0049") {
			data = archive
			header.Set("Last-Modified", "Mon, 26 Oct 2020 10:08:06 GMT")
		}
		return &http.Response{StatusCode: http.StatusOK, Header: header,
			ContentLength: int64(len(data)), Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	dataset, err := xuntaapi.NewClient(transport).Fetch(t.Context(), "0049")
	if err != nil {
		t.Fatal(err)
	}
	return dataset
}

func xuntaCoverage(t *testing.T) *coverageFake {
	t.Helper()
	body, err := os.ReadFile("derive/testdata/ign-mdt25-sigueiro-santiago.asc")
	if err != nil {
		t.Fatal(err)
	}
	grid, err := derive.DecodeGrid(bytes.NewReader(body), "multipart/mixed; boundary=wcs")
	if err != nil {
		t.Fatal(err)
	}
	return &coverageFake{coverage: mdt25.Coverage{Grid: grid, SHA256: fmt.Sprintf("%x", sha256.Sum256(body))}}
}

func TestXuntaCaptureKeepsTheVerifiedInventoryAndDerivesVerifiedStages(t *testing.T) {
	sample, elevation := xuntaSample(t), xuntaCoverage(t)
	catalog := newCatalog()
	for _, stage := range sample.Stages {
		catalog.seed(stage.Identity, 3)
	}
	capturer := XuntaCapture{Dataset: xuntaFixture{dataset: sample}, Elevation: elevation, Inventory: catalog, Now: func() time.Time { return extractedAt }}
	capture := capturer.Capture(t.Context(), "0049")
	assertXuntaInventory(t, capture)
	entry := capturedXuntaSeed(t, capture)
	if entry.Err != nil || entry.Omission != nil || !slices.Equal(elevation.track, entry.Record.Track) {
		t.Fatalf("seed was not derived over its track: err=%v, omission=%v", entry.Err, entry.Omission)
	}
	if !slices.Equal(entry.Notes, []string{"joined consecutive segments (1.19 m)"}) {
		t.Fatalf("join notes = %q", entry.Notes)
	}
	checkXuntaMeasurements(t, entry.Record)
	checkXuntaProvenance(t, sample, entry.Record)
	// The other stages are invalid or lie outside the sample MDT25 window.
	for _, entry := range capture.Records {
		if entry.Record.Identity != seedXuntaID && (entry.Omission == nil || len(entry.Record.Track) != 0) {
			t.Fatalf("stage %s without usable track or elevation was not omitted: %+v", entry.Record.Identity, entry)
		}
	}
}

func assertXuntaInventory(t *testing.T, capture Capture) {
	t.Helper()
	if capture.Scope != (Scope{Provider: syncedroute.ProviderXunta, Dataset: "0049"}) ||
		capture.Err != nil || !capture.Complete || len(capture.Withdrawals) != 0 {
		t.Fatalf("scope %v: complete=%t, err=%v, withdrawals=%v", capture.Scope, capture.Complete, capture.Err, capture.Withdrawals)
	}
	var keys []string
	for _, entry := range capture.Records {
		keys = append(keys, entry.Record.Identity.Key)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"0049/e01", "0049/e01v", "0049/e02", "0049/e03", "0049/e04", "0049/e05"}) {
		t.Fatalf("inventory = %v", keys)
	}
}

func capturedXuntaSeed(t *testing.T, capture Capture) CapturedRecord {
	t.Helper()
	for _, entry := range capture.Records {
		if entry.Record.Identity == seedXuntaID {
			return entry
		}
	}
	t.Fatal("capture did not preserve the seed identity")
	return CapturedRecord{}
}

func checkXuntaMeasurements(t *testing.T, record syncedroute.Record) {
	t.Helper()
	name := syncedroute.Name{Text: "SIGÜEIRO-SANTIAGO", Language: "und"}
	if record.Name != name || len(record.Track) != 328 || record.DescriptionGL != nil || record.Character != "tourist_route" {
		t.Fatalf("name=%+v vertices=%d description=%v character=%q", record.Name, len(record.Track), record.DescriptionGL, record.Character)
	}
	if math.Round(record.DistanceMeters) != 16139 || record.AscentMeters != 266 || record.DurationMinutes != 283 ||
		record.DurationKind != syncedroute.DurationEstimated || len(record.Points) != 5 {
		t.Fatalf("distance=%v ascent=%v duration=%d (%s) points=%v", record.DistanceMeters, record.AscentMeters, record.DurationMinutes, record.DurationKind, record.Points)
	}
}

func checkXuntaProvenance(t *testing.T, sample xuntaapi.Dataset, record syncedroute.Record) {
	t.Helper()
	source, elevation := record.Source, record.Elevation
	want := syncedroute.Source{
		URL:     "https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0049/ruta-del-camino-ingles",
		License: "CC BY-SA 4.0", LicenseURL: "https://creativecommons.org/licenses/by-sa/4.0/",
		Attribution: "Fonte dos datos: Xunta de Galicia", AttributionURL: "https://abertos.xunta.gal",
		Author: "Turismo de Galicia", ExtractedAt: extractedAt, UpdatedOnKind: syncedroute.UpdatedOnSourceFile,
	}
	if source.UpdatedOn == nil || !source.UpdatedOn.Equal(sample.LastModified) ||
		source.PortalUpdatedOn == nil || !source.PortalUpdatedOn.Equal(sample.PortalUpdatedOn) ||
		source.Version == "" || !digestPattern.MatchString(source.ContentSHA256) {
		t.Fatalf("source dates or revision identity invalid: %+v", source)
	}
	source.UpdatedOn, source.PortalUpdatedOn, source.Version, source.ContentSHA256 = nil, nil, "", ""
	if source != want {
		t.Fatalf("source = %+v, want %+v", source, want)
	}
	wantElevation := syncedroute.Elevation{
		Model: "IGN MDT25", License: "CC BY 4.0", LicenseURL: "https://creativecommons.org/licenses/by/4.0/",
		Attribution: "scne.es", InputSHA256: "5b41257f5d859c960b69586fa2f2353ea8ce9b8a7b227eb9b62890c437643ef1",
	}
	if elevation != wantElevation {
		t.Fatalf("elevation = %+v, want %+v", elevation, wantElevation)
	}
}

func TestXuntaCaptureUsesExtractionFallbackWithoutChurningRevisions(t *testing.T) {
	sample := xuntaSample(t)
	sample.LastModified = time.Time{}
	elevation := xuntaCoverage(t)
	capturer := XuntaCapture{Dataset: xuntaFixture{dataset: sample}, Elevation: elevation, Now: func() time.Time { return extractedAt }}
	first := capturedXuntaSeed(t, capturer.Capture(t.Context(), "0049")).Record.Source
	capturer.Now = func() time.Time { return extractedAt.Add(24 * time.Hour) }
	elevation.coverage.SHA256 = "different coverage encoding"
	later := capturedXuntaSeed(t, capturer.Capture(t.Context(), "0049")).Record.Source
	if later.UpdatedOn != nil || later.UpdatedOnKind != syncedroute.UpdatedOnExtraction || !later.ExtractedAt.After(first.ExtractedAt) {
		t.Fatalf("expected a later extraction fallback: first=%+v later=%+v", first, later)
	}
	if first.ContentSHA256 == "" || later.ContentSHA256 != first.ContentSHA256 {
		t.Fatalf("unchanged normalized content produced different digests: %q vs %q", first.ContentSHA256, later.ContentSHA256)
	}
	modifiedFile, modifiedPortal := sample, sample
	modifiedFile.LastModified = extractedAt
	capturer.Dataset = xuntaFixture{dataset: modifiedFile}
	if digest := capturedXuntaSeed(t, capturer.Capture(t.Context(), "0049")).Record.Source.ContentSHA256; digest == "" || digest == first.ContentSHA256 {
		t.Fatalf("changed file date did not change revision digest: %q", digest)
	}
	// The portal date advances daily even when the distribution is unchanged.
	modifiedPortal.PortalUpdatedOn = sample.PortalUpdatedOn.AddDate(0, 0, 1)
	capturer.Dataset = xuntaFixture{dataset: modifiedPortal}
	source := capturedXuntaSeed(t, capturer.Capture(t.Context(), "0049")).Record.Source
	if source.ContentSHA256 != first.ContentSHA256 || !source.PortalUpdatedOn.Equal(modifiedPortal.PortalUpdatedOn) {
		t.Fatalf("portal date changed the digest or left the provenance: %q, %v", source.ContentSHA256, source.PortalUpdatedOn)
	}
}

func TestXuntaCaptureKeepsPresentSeedOnFailures(t *testing.T) {
	sample, coverage := xuntaSample(t), xuntaCoverage(t).coverage
	failed := errors.New("provider unavailable")
	for _, tc := range []struct {
		name                            string
		fetchErr, coverageErr, trackErr error
		omission                        bool
	}{
		{name: "unverified capture", fetchErr: failed},
		{name: "invalid geometry stays present", trackErr: xuntaapi.ErrInvalidTrack, omission: true},
		{name: "MDT25 unavailable", coverageErr: mdt25.ErrUnavailable},
		{name: "MDT25 cannot supply reliable elevation", coverageErr: derive.ErrElevationUnavailable, omission: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := sample
			data.Stages = slices.Clone(sample.Stages)
			for i, stage := range data.Stages {
				if stage.Identity == seedXuntaID {
					data.Stages[i].Err = tc.trackErr
				}
			}
			elevation := &coverageFake{coverage: coverage, err: tc.coverageErr}
			capturer := XuntaCapture{Dataset: xuntaFixture{dataset: data, err: tc.fetchErr}, Elevation: elevation, Now: func() time.Time { return extractedAt }}
			got := capturer.Capture(t.Context(), "0049")
			if len(got.Withdrawals) != 0 {
				t.Fatalf("failure issued withdrawal: %v", got.Withdrawals)
			}
			if tc.fetchErr != nil {
				if !errors.Is(got.Err, tc.fetchErr) || got.Complete || len(got.Records) != 0 {
					t.Fatalf("unverified capture treated as complete: %+v", got)
				}
				return
			}
			cause := tc.trackErr
			if cause == nil {
				cause = tc.coverageErr
			}
			assertXuntaFailure(t, got, cause, tc.omission)
		})
	}
}

func assertXuntaFailure(t *testing.T, got Capture, cause error, omission bool) {
	t.Helper()
	entry := capturedXuntaSeed(t, got)
	if !got.Complete || got.Err != nil || len(entry.Record.Track) != 0 {
		t.Fatalf("present invalid seed affected capture completeness or became eligible: %v, %+v", got.Err, entry)
	}
	if (entry.Omission != nil) != omission || (entry.Err != nil) == omission {
		t.Fatalf("seed failure was misclassified: err=%v omission=%v", entry.Err, entry.Omission)
	}
	if !errors.Is(errors.Join(entry.Err, entry.Omission), cause) {
		t.Fatalf("seed failure = %+v, expected %v", entry, cause)
	}
}

func TestXuntaCaptureAccreditsOnlyTheAbsenceOfAVerifiedInventory(t *testing.T) {
	sample := xuntaSample(t)
	sample.Stages = slices.DeleteFunc(sample.Stages, func(stage xuntaapi.Stage) bool { return stage.Identity == seedXuntaID })
	sample.Absent = []syncedroute.Identity{seedXuntaID}
	for _, tc := range []struct {
		name            string
		known           *syncedroute.KnownRoute
		public, pending int
	}{
		{name: "unknown"},
		{name: "pending", known: xuntaKnown(0, 7), pending: 7},
		{name: "public with replacement", known: xuntaKnown(3, 4), public: 3},
		{name: "manual withdrawal", known: &syncedroute.KnownRoute{Withdrawn: true, SyncBlocked: true, Public: syncedroute.StoredRevision{Number: 3}}},
		{name: "retry source withdrawal", known: &syncedroute.KnownRoute{
			Withdrawn: true, SourceWithdrawnThrough: 4, Public: syncedroute.StoredRevision{Number: 3},
		}, public: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := newCatalog()
			catalog.known[seedXuntaID] = tc.known
			catalog.seed(syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/e09"}, 9)
			capturer := XuntaCapture{Dataset: xuntaFixture{dataset: sample}, Elevation: xuntaCoverage(t), Inventory: catalog, Now: func() time.Time { return extractedAt }}
			got := capturer.Capture(t.Context(), "0049")
			if !got.Complete || got.Err != nil || len(got.Records) != 5 {
				t.Fatalf("verified inventory not preserved: %+v", got)
			}
			var want []WithdrawalEvidence
			if tc.public+tc.pending > 0 {
				want = []WithdrawalEvidence{{Identity: seedXuntaID, PublicRevision: tc.public, PendingRevision: tc.pending, Cause: ConfirmedAbsent}}
			}
			if !slices.Equal(got.Withdrawals, want) {
				t.Fatalf("withdrawals = %v, want %v", got.Withdrawals, want)
			}
		})
	}
}

func xuntaKnown(public, latest int) *syncedroute.KnownRoute {
	return &syncedroute.KnownRoute{Public: syncedroute.StoredRevision{Number: public}, Latest: syncedroute.StoredRevision{Number: latest}}
}

func TestXuntaCaptureReportsInventoryLookupFailureWithoutProof(t *testing.T) {
	sample := xuntaSample(t)
	sample.Stages = slices.DeleteFunc(sample.Stages, func(stage xuntaapi.Stage) bool { return stage.Identity == seedXuntaID })
	sample.Absent = []syncedroute.Identity{seedXuntaID}
	catalog := newCatalog()
	catalog.seed(seedXuntaID, 3)
	catalog.findErr = errors.New("catalog unavailable")
	capturer := XuntaCapture{Dataset: xuntaFixture{dataset: sample}, Elevation: xuntaCoverage(t), Inventory: catalog, Now: func() time.Time { return extractedAt }}
	got := capturer.Capture(t.Context(), "0049")
	if !errors.Is(got.Err, catalog.findErr) || len(got.Withdrawals) != 0 {
		t.Fatalf("lookup failure not reported safely: %+v", got)
	}
}

func TestXuntaCaptureWithoutAVerifiedInventoryIsIncompleteAndProvesNoAbsence(t *testing.T) {
	sample := xuntaSample(t)
	sample.InventoryVerified, sample.Absent = false, nil
	sample.Stages = slices.DeleteFunc(sample.Stages, func(stage xuntaapi.Stage) bool { return stage.Identity == seedXuntaID })
	catalog := newCatalog()
	catalog.seed(seedXuntaID, 3)
	capturer := XuntaCapture{Dataset: xuntaFixture{dataset: sample}, Elevation: xuntaCoverage(t), Inventory: catalog, Now: func() time.Time { return extractedAt }}
	got := capturer.Capture(t.Context(), "0004")
	if got.Scope != (Scope{Provider: syncedroute.ProviderXunta, Dataset: "0004"}) || got.Complete || got.Err != nil ||
		len(got.Withdrawals) != 0 || len(got.Records) != 5 {
		t.Fatalf("capture = %+v", got)
	}
}
