//go:build integration

package integration_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	"github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

var xuntaSeedIdentity = syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/e05"}

// xuntaDistribution is one consistent portal page and KMZ of dataset 0049.
type xuntaDistribution struct {
	page, archive []byte
}

// xuntaSources serves one Xunta dataset and the Sigüeiro–Santiago MDT25
// window from one httptest server. The Xunta client keeps its official URLs;
// its transport redirects every request to the server. distribution and the
// status fields switch what the next request receives; wcsRequests counts
// the elevation requests.
type xuntaSources struct {
	distribution atomic.Pointer[xuntaDistribution]
	portalStatus atomic.Int32
	wcsStatus    atomic.Int32
	wcsRequests  atomic.Int32
	capture      routesourcing.XuntaCapture
}

func newXuntaSources(t *testing.T, f stagingFixture, initial xuntaDistribution) *xuntaSources {
	t.Helper()
	window := readSample(t, "../../internal/routesourcing/derive/testdata/ign-mdt25-sigueiro-santiago.asc")
	s := &xuntaSources{}
	s.distribution.Store(&initial)
	s.portalStatus.Store(http.StatusOK)
	s.wcsStatus.Store(http.StatusOK)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := s.distribution.Load()
		switch {
		case strings.HasSuffix(r.URL.Path, ".kmz"):
			w.Header().Set("Last-Modified", "Mon, 26 Oct 2020 10:08:06 GMT")
			w.Header().Set("Content-Length", strconv.Itoa(len(current.archive)))
			_, _ = w.Write(current.archive)
		case strings.Contains(r.URL.Path, "/-/dataset/"):
			w.WriteHeader(int(s.portalStatus.Load()))
			_, _ = w.Write(current.page)
		default:
			s.wcsRequests.Add(1)
			w.Header().Set("Content-Type", "multipart/mixed; boundary=wcs")
			w.WriteHeader(int(s.wcsStatus.Load()))
			_, _ = w.Write(window)
		}
	}))
	t.Cleanup(server.Close)
	elevation, err := mdt25.NewClient(server.URL+"/wcs-inspire/mdt", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.capture = routesourcing.XuntaCapture{Dataset: xunta.NewClient(redirectTo(t, server)), Elevation: elevation,
		Inventory: f.store, Now: time.Now}
	return s
}

func redirectTo(t *testing.T, server *httptest.Server) http.RoundTripper {
	t.Helper()
	destination, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return roundTripFunc(func(r *http.Request) (*http.Response, error) {
		local := r.Clone(r.Context())
		local.URL.Scheme, local.URL.Host = destination.Scheme, destination.Host
		return server.Client().Transport.RoundTrip(local)
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// xuntaSixStages is the pinned distribution with every stage but the seed
// cut short, so that only the seed, inside the sample MDT25 window, reaches
// derivation: e01 loses its first segment (an invalid track), and e01v, e03
// and e04 keep only their first one (below 85 % of their official length).
// xuntaFiveStages is the same evidence with the seed omitted from both the
// portal inventory and the KMZ.
func xuntaSixStages(t *testing.T) xuntaDistribution {
	t.Helper()
	archive := readSample(t, "../../internal/routesourcing/xunta/testdata/xunta-0049.kmz")
	return xuntaDistribution{
		page: readSample(t, "../../internal/routesourcing/xunta/testdata/xunta-0049.html"),
		archive: rewriteKMZ(t, archive, func(document string) string {
			return dropSegments(t, document, "e01t01-", "e01Vt02-", "e01Vt03-", "e01Vt04-", "e01Vt05-", "e03t02-", "e03t03-", "e04t02-")
		}),
	}
}

func xuntaFiveStages(t *testing.T) xuntaDistribution {
	t.Helper()
	six := xuntaSixStages(t)
	page := bytes.Replace(six.page, []byte("nas etapas Bruma-Sigueiro e Sigueiro-Santiago."), []byte("na etapa Bruma-Sigueiro."), 1)
	if bytes.Equal(page, six.page) {
		t.Fatal("portal sample lacks the six-stage inventory sentence")
	}
	return xuntaDistribution{page: page, archive: withoutSeedFolder(t, six.archive)}
}

// withoutSeedFolder rewrites the KMZ without the e05 stage folder, whose
// segments are direct placemarks.
func withoutSeedFolder(t *testing.T, archive []byte) []byte {
	t.Helper()
	return rewriteKMZ(t, archive, func(document string) string {
		seed := strings.Index(document, "<name>e05- SIGÜEIRO-SANTIAGO</name>")
		start := strings.LastIndex(document[:max(seed, 0)], "<Folder")
		end := strings.Index(document[max(seed, 0):], "</Folder>")
		if seed < 0 || start < 0 || end < 0 || strings.Contains(document[seed:seed+end], "<Folder") {
			t.Fatal("pinned KML lacks a flat e05 stage folder")
		}
		return document[:start] + document[seed+end+len("</Folder>"):]
	})
}

// rewriteKMZ returns a KMZ whose only KML document is edit applied to the
// archive's.
func rewriteKMZ(t *testing.T, archive []byte, edit func(string) string) []byte {
	t.Helper()
	name, document := readKMZDocument(t, archive)
	document = edit(document)
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	entry, err := writer.Create(name)
	if err == nil {
		_, err = entry.Write([]byte(document))
	}
	if err = errors.Join(err, writer.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func readKMZDocument(t *testing.T, archive []byte) (string, string) {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil || len(reader.File) != 1 {
		t.Fatalf("open pinned KMZ: %v", err)
	}
	file, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	kml, err := io.ReadAll(file)
	if err = errors.Join(err, file.Close()); err != nil {
		t.Fatal(err)
	}
	return reader.File[0].Name, string(kml)
}

// sync applies one capture and returns the seed's result, after checking
// that every other stage is omitted: the cut-short ones because they fall
// below their official length, the others because they have no valid track.
func (s *xuntaSources) sync(t *testing.T, f stagingFixture) (routesourcing.ScopeReport, routesourcing.RecordResult) {
	t.Helper()
	report := runRouteCapture(t, f.routeSynchronizer(nil), s.capture.Capture(context.Background(), "0049"))
	cutShort := []string{"0049/e01v", "0049/e03", "0049/e04"}
	var seed []routesourcing.RecordResult
	for _, result := range report.Records {
		switch {
		case result.Identity == xuntaSeedIdentity:
			seed = append(seed, result)
		case result.Outcome != routesourcing.Omitted:
			t.Fatalf("stage outside its official length was applied: %+v", result)
		case slices.Contains(cutShort, result.Identity.Key) != errors.Is(result.Omission, xunta.ErrLengthOutOfRange):
			t.Fatalf("omission of %s = %v", result.Identity, result.Omission)
		}
	}
	if len(seed) != 1 {
		t.Fatalf("report = %+v, want one seed result", report)
	}
	return report, seed[0]
}

// TestRouteSourcingXunta_PublishesWithdrawsAndRestoresTheSeed walks
// xunta:0049/e05 through the real catalog: an MDT25 failure stores nothing,
// the first success publishes it with its provenance and forecast targets, a
// repeat is unchanged, a failed portal keeps it, a verified absence withdraws
// it once (a replay confirms the same decision) and its reappearance
// publishes revision 2 of the same id.
func TestRouteSourcingXunta_PublishesWithdrawsAndRestoresTheSeed(t *testing.T) {
	f := newStagingFixture(t)
	holdSourceLock(t, f, "sync:xunta:0049")
	if known, err := f.store.FindRoute(context.Background(), xuntaSeedIdentity); err != nil || known != nil {
		t.Fatalf("seed %s already exists (%v); use a test database without this route", xuntaSeedIdentity, err)
	}
	f.cleanCapturedRoute(t, xuntaSeedIdentity)
	sources := newXuntaSources(t, f, xuntaSixStages(t))

	assertXuntaElevationFailureStoresNothing(t, f, sources)
	id := assertXuntaPublishesOnce(t, f, sources)
	assertXuntaPortalFailureKeepsTheSeed(t, f, sources, id)
	assertXuntaVerifiedAbsenceWithdraws(t, f, sources, id)

	six := xuntaSixStages(t)
	sources.distribution.Store(&six)
	_, restored := sources.sync(t, f)
	assertCaptureOutcome(t, restored, xuntaSeedIdentity, routesourcing.Changed, nil)
	assertCaptureRevision(t, restored, id, 2)
	assertXuntaPublicSeed(t, f, id)
}

func assertXuntaElevationFailureStoresNothing(t *testing.T, f stagingFixture, sources *xuntaSources) {
	t.Helper()
	sources.wcsStatus.Store(http.StatusServiceUnavailable)
	defer sources.wcsStatus.Store(http.StatusOK)
	report, failed := sources.sync(t, f)
	assertCaptureOutcome(t, failed, xuntaSeedIdentity, routesourcing.Failed, mdt25.ErrUnavailable)
	if !report.Complete || len(report.Records) != 6 {
		t.Fatalf("verified inventory report = %+v", report)
	}
	if known, err := f.store.FindRoute(context.Background(), xuntaSeedIdentity); err != nil || known != nil {
		t.Fatalf("a failed capture stored %+v, %v", known, err)
	}
}

func assertXuntaPublishesOnce(t *testing.T, f stagingFixture, sources *xuntaSources) uuid.UUID {
	t.Helper()
	_, added := sources.sync(t, f)
	assertCaptureOutcome(t, added, xuntaSeedIdentity, routesourcing.Added, nil)
	assertCaptureRevision(t, added, added.RouteID, 1)
	assertXuntaPublicSeed(t, f, added.RouteID)
	_, unchanged := sources.sync(t, f)
	assertCaptureOutcome(t, unchanged, xuntaSeedIdentity, routesourcing.Unchanged, nil)
	assertCaptureRevision(t, unchanged, added.RouteID, 1)
	return added.RouteID
}

func assertXuntaPortalFailureKeepsTheSeed(t *testing.T, f stagingFixture, sources *xuntaSources, id uuid.UUID) {
	t.Helper()
	sources.portalStatus.Store(http.StatusNotFound)
	defer sources.portalStatus.Store(http.StatusOK)
	report := runRouteCapture(t, f.routeSynchronizer(nil), sources.capture.Capture(context.Background(), "0049"))
	if report.Err == nil || report.Complete || len(report.Records) != 0 {
		t.Fatalf("failed portal report = %+v", report)
	}
	assertCaptureVisible(t, f, id, 1)
}

func assertXuntaVerifiedAbsenceWithdraws(t *testing.T, f stagingFixture, sources *xuntaSources, id uuid.UUID) {
	t.Helper()
	five := xuntaFiveStages(t)
	sources.distribution.Store(&five)
	for range 2 {
		report, withdrawn := sources.sync(t, f)
		assertCaptureOutcome(t, withdrawn, xuntaSeedIdentity, routesourcing.Withdrawn, nil)
		assertCaptureRevision(t, withdrawn, id, 1)
		if !report.Complete || len(report.Records) != 6 {
			t.Fatalf("absence report = %+v, want five omitted stages and the withdrawal", report)
		}
	}
	assertCaptureHidden(t, f, id)
	if active := activeRouteReferences(t, f, id); active != 0 {
		t.Fatalf("withdrawn route keeps %d active forecast targets", active)
	}
	rows := withdrawalRows(t, f.pool, id)
	if len(rows) != 1 || rows[0].actor != "sync:xunta" || rows[0].reason != string(routesourcing.ConfirmedAbsent) {
		t.Fatalf("withdrawals = %+v, want one source decision for confirmed absence", rows)
	}
}

// xuntaPublicSeed is what the public detail of the seed must show.
type xuntaPublicSeed struct {
	Distance, Ascent                                  float64
	Duration, Points, Active                          int
	Name                                              publicroute.SourceName
	Provider, License, Author, Attribution, Character string
	UpdatedOnKind, DurationKind, Elevation            string
	UpdatedOn                                         time.Time
}

func assertXuntaPublicSeed(t *testing.T, f stagingFixture, id uuid.UUID) {
	t.Helper()
	route, err := publicReaderAt(f, reviewTime).Get(context.Background(), id)
	if err != nil || route.Synced == nil {
		t.Fatalf("read public seed %s: %+v, %v", id, route, err)
	}
	source := route.Synced.Source
	got := xuntaPublicSeed{
		Distance: math.Round(route.DistanceMeters), Ascent: route.AscentMeters,
		Duration: route.IntendedDurationMinutes, Points: len(route.Points), Active: activeRouteReferences(t, f, id),
		Name: route.Synced.Name, Provider: source.Provider, License: source.License,
		Author: source.Author, Attribution: source.Attribution, Character: source.Character,
		UpdatedOnKind: source.UpdatedOnKind, UpdatedOn: source.UpdatedOn.UTC(),
		DurationKind: source.DurationKind, Elevation: source.Elevation.Attribution,
	}
	want := xuntaPublicSeed{
		Distance: 16139, Ascent: 266, Duration: 283, Points: 5, Active: 5,
		Name: publicroute.SourceName{Text: "SIGÜEIRO-SANTIAGO", Lang: "und"}, Provider: "xunta", License: "CC BY-SA 4.0",
		Author: "Turismo de Galicia", Attribution: "Fonte dos datos: Xunta de Galicia", Character: "tourist_route",
		UpdatedOnKind: syncedroute.UpdatedOnSourceFile, UpdatedOn: time.Date(2020, time.October, 26, 0, 0, 0, 0, time.UTC),
		DurationKind: syncedroute.DurationEstimated, Elevation: "scne.es",
	}
	if got != want {
		t.Fatalf("public seed = %+v, want %+v", got, want)
	}
}
