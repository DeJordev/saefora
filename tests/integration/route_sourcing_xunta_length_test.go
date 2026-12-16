//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/routesourcing"
	"github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

// dropSegments renames each segment so that its stage no longer reads it.
func dropSegments(t *testing.T, document string, segments ...string) string {
	t.Helper()
	for _, segment := range segments {
		name := "<name>" + segment
		if strings.Count(document, name) != 1 {
			t.Fatalf("pinned KML lacks a unique %s segment", segment)
		}
		document = strings.Replace(document, name, "<name>dropped-"+segment, 1)
	}
	return document
}

// xuntaPrimitivo is the pinned 0076 distribution under a portal description
// without a recognized inventory. Its e05, the only stage within its official
// length, is cut short, and a stage without an official length is added, so
// no stage reaches elevation.
func xuntaPrimitivo(t *testing.T) xuntaDistribution {
	t.Helper()
	page := string(readSample(t, "../../internal/routesourcing/xunta/testdata/xunta-0049.html"))
	start, end := strings.Index(page, "<p>Ficheiro KMZ"), strings.Index(page, "<p>Tam&eacute;n")
	if start < 0 || end < start {
		t.Fatal("portal sample lacks its description")
	}
	page = page[:start] + "<p>Ficheiro KMZ, achegado por Turismo de Galicia, que contén información xeográfica das etapas nas que se divide a ruta (non oficial) do camiño Primitivo.</p>\n    " + page[end:]
	archive := readSample(t, "../../internal/routesourcing/xunta/testdata/xunta-0076.kmz")
	return xuntaDistribution{page: []byte(page), archive: rewriteKMZ(t, archive, func(document string) string {
		document = dropSegments(t, document, "e05t02-", "e05t03-", "e05t04-")
		unlisted := `<Folder><name>e99- PROBA</name><Placemark><name>e99t01- PROBA</name>` +
			`<LineString><coordinates>-7.9,42.9 -7.91,42.9</coordinates></LineString></Placemark></Folder>`
		end := strings.LastIndex(document, "</Document>")
		if end < 0 {
			t.Fatal("pinned KML lacks its document")
		}
		return document[:end] + unlisted + document[end:]
	})}
}

// TestRouteSourcingXunta_OmitsStagesOutsideTheirOfficialLength syncs 0076
// through the real catalog: the truncated prefixes e02 and e08, the cut-short
// e05 and a stage without an official length are omitted with their reason
// before any elevation request, and nothing is stored. The admission of a
// stage within its band is proven by the 0049 seed.
func TestRouteSourcingXunta_OmitsStagesOutsideTheirOfficialLength(t *testing.T) {
	f := newStagingFixture(t)
	holdSourceLock(t, f, "sync:xunta:0076")
	sources := newXuntaSources(t, f, xuntaPrimitivo(t))

	report := runRouteCapture(t, f.routeSynchronizer(nil), sources.capture.Capture(context.Background(), "0076"))
	if report.Err != nil || report.Complete || sources.wcsRequests.Load() != 0 {
		t.Fatalf("report = %+v, elevation requests = %d", report, sources.wcsRequests.Load())
	}
	want := map[string]error{
		"0076/e02": xunta.ErrLengthOutOfRange,
		"0076/e05": xunta.ErrLengthOutOfRange,
		"0076/e08": xunta.ErrLengthOutOfRange,
		"0076/e99": xunta.ErrUnverifiedLength,
	}
	for _, result := range report.Records {
		assertXuntaOmittedUnstored(t, f, result)
		if reason, listed := want[result.Identity.Key]; listed && !errors.Is(result.Omission, reason) {
			t.Fatalf("omission of %s = %v, want %v", result.Identity, result.Omission, reason)
		}
		delete(want, result.Identity.Key)
	}
	if len(want) != 0 {
		t.Fatalf("report lacks %v", want)
	}
}

func assertXuntaOmittedUnstored(t *testing.T, f stagingFixture, result routesourcing.RecordResult) {
	t.Helper()
	if result.Outcome != routesourcing.Omitted || result.Err != nil {
		t.Fatalf("stage was not omitted: %+v", result)
	}
	if known, err := f.store.FindRoute(context.Background(), result.Identity); err != nil || known != nil {
		t.Fatalf("omitted stage %s stored %+v, %v", result.Identity, known, err)
	}
}
