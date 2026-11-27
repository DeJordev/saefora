package xunta_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

const (
	portalPath = "/catalogo/cultura-ocio-deporte/-/dataset/0049/ruta-del-camino-ingles"
	filePath   = "/catalogo/cultura-ocio-deporte/-/dataset/0049/ruta-camino-ingles/001/descarga-directa-ficheiro.kmz"
	kmzPath    = "/documents/17639/872309/CIN.kmz"
	kmzURL     = "https://www.caminodesantiago.gal" + kmzPath
	fileDate   = "Mon, 26 Oct 2020 10:08:06 GMT"
)

func TestFetch0049ReturnsVerifiedMetadataAndInventory(t *testing.T) {
	page, archive := portalFixture(t), fixture(t, "xunta-0049.kmz")
	got, err := xunta.NewClient(fixtureTransport(t, distribution(page, archive, fileDate))).Fetch0049(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.Author != "Turismo de Galicia" || got.License != "CC BY-SA 4.0" || got.Character != "tourist_route" {
		t.Fatalf("author, license, character = %q, %q, %q", got.Author, got.License, got.Character)
	}
	if got.PortalUpdatedOn.Format(time.DateOnly) != "2026-11-23" ||
		!got.LastModified.Equal(time.Date(2020, 10, 26, 10, 8, 6, 0, time.UTC)) {
		t.Fatalf("portal date, file date = %v, %v", got.PortalUpdatedOn, got.LastModified)
	}
	if want := []string{"xunta:0049/e01", "xunta:0049/e01v", "xunta:0049/e02", "xunta:0049/e03", "xunta:0049/e04", "xunta:0049/e05"}; !slices.Equal(stageIDs(got), want) {
		t.Fatalf("stage identities = %v, want %v", stageIDs(got), want)
	}
}

func TestFetch0049DistinguishesProvenAbsenceFromInvalidGeometry(t *testing.T) {
	page := portalFixture(t)
	withoutSeed := omitSeed(page)
	prefix := fiveStageFolders()
	t.Run("matching five-stage inventory with missing file date", func(t *testing.T) {
		handler := distribution(withoutSeed, kmz(t, kml(prefix)), "")
		got, err := xunta.NewClient(fixtureTransport(t, handler)).Fetch0049(t.Context())
		if err != nil || !got.LastModified.IsZero() || len(got.Stages) != 5 {
			t.Fatalf("capture = %+v, error = %v", got, err)
		}
	})
	t.Run("seed present with invalid geometry", func(t *testing.T) {
		handler := distribution(page, kmz(t, kml(prefix+folder("e05-Sigueiro-Santiago", ""))), fileDate)
		got, err := xunta.NewClient(fixtureTransport(t, handler)).Fetch0049(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Stages) != 6 || got.Stages[5].Identity.Key != "0049/e05" || got.Stages[5].Err == nil {
			t.Fatalf("capture did not retain an identified, invalid seed: %v", stageIDs(got))
		}
	})
}

func fiveStageFolders() string {
	return folder("e01-Ferrol-Neda", "") + folder("e01v-A Coruña-Bruma", "") +
		folder("e02-Neda-Miño", "") + folder("e03-Miño-Bruma", "") + folder("e04-Bruma-Sigueiro", "")
}

func TestFetch0049RejectsUnverifiedEvidence(t *testing.T) {
	page, archive := portalFixture(t), fixture(t, "xunta-0049.kmz")
	for _, test := range []struct {
		name    string
		page    string
		archive []byte
	}{
		{"different inventories", omitSeed(page), archive},
		{"unknown inventory prose", strings.Replace(page, "Sigueiro-Santiago", "Santiago", 1), archive},
		{"extra stage", strings.Replace(page, "Sigueiro-Santiago.", "Sigueiro-Santiago e Santiago-Fisterra.", 1), archive},
		{"archive omits listed seed", page, kmz(t, kml(fiveStageFolders()))},
		{"duplicate description", strings.Replace(page, `<div id="DS001"`, `<div id="DS001"></div><div id="DS001"`, 1), archive},
		{"duplicate description container", strings.Replace(page, `<div class="contedor__ext__texto">`, `<div class="contedor__ext__texto"></div><div class="contedor__ext__texto">`, 1), archive},
		{"contradictory description", strings.Replace(page, "<p>&nbsp;</p>", "<p>A etapa de Santiago foi eliminada.</p>", 1), archive},
		{"unrecognized description markup", strings.Replace(page, "<p>&nbsp;</p>", "<span>A etapa de Santiago foi eliminada.</span>", 1), archive},
		{"missing tourist classification", strings.Replace(page, " (non oficial)", "", 1), archive},
		{"unrecognized license URL", strings.Replace(page, "/by-sa/4.0/", "/by-nc/4.0/", 1), archive},
		{"multiple license links", strings.Replace(page, `Licenza: <a href=`, `Licenza: <a></a><a href=`, 1), archive},
		{"license without link", strings.Replace(page, `<a href="https://creativecommons.org/licenses/by-sa/4.0/deed.gl">Creative Commons BY SA 4.0</a>`, "Creative Commons BY SA 4.0", 1), archive},
		{"ambiguous license", strings.Replace(page, "<ul>", "<ul><li>Licenza: reservada</li>", 1), archive},
		{"unrecognized author", strings.Replace(page, ">Turismo de Galicia</a>", ">Outra fonte</a>", 1), archive},
		{"invalid portal date", strings.Replace(page, "23-11-2026", "31-11-2026", 1), archive},
		{"broken archive", page, []byte("not a KMZ")},
		{"duplicate archive stage at full count", page, kmz(t, kml(fiveStageFolders()+folder("e01-duplicate", "")))},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := distribution(test.page, test.archive, fileDate)
			got, err := xunta.NewClient(fixtureTransport(t, handler)).Fetch0049(t.Context())
			if err == nil || len(got.Stages) != 0 {
				t.Fatalf("unverified capture yields stages %v, error = %v", stageIDs(got), err)
			}
		})
	}
}

func TestFetch0049RejectsUnsafeRedirects(t *testing.T) {
	for _, test := range []struct{ source, destination string }{
		{filePath, "https://www.caminodesantiago.gal.example.com" + kmzPath},
		{filePath, "http://www.caminodesantiago.gal" + kmzPath},
		{filePath, "https://www.caminodesantiago.gal:8443" + kmzPath},
		{filePath, "https://other@www.caminodesantiago.gal" + kmzPath},
		{filePath, "https://www.caminodesantiago.gal/documents/other.kmz"},
		{filePath, "https://www.caminodesantiago.gal" + kmzPath + "?dataset=other"},
		{portalPath, "https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0050/outra-ruta"},
		{portalPath, kmzURL},
	} {
		t.Run(test.source+" to "+test.destination, func(t *testing.T) {
			page := portalFixture(t)
			client := xunta.NewClient(fixtureTransport(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case test.source:
					http.Redirect(w, r, test.destination, http.StatusFound)
				case portalPath:
					_, _ = fmt.Fprint(w, page)
				default:
					t.Errorf("reached unsafe destination %s", r.URL)
					w.WriteHeader(http.StatusForbidden)
				}
			}))
			if _, err := client.Fetch0049(t.Context()); err == nil || !strings.Contains(err.Error(), "redirect") {
				t.Fatalf("expected a refused redirect, got %v", err)
			}
		})
	}
}

// Each failure serves otherwise valid evidence, so only the guard under test
// can reject the capture.
func TestFetch0049BoundsStatusAndBodyFailures(t *testing.T) {
	page, archive := portalFixture(t), fixture(t, "xunta-0049.kmz")
	for _, test := range []struct {
		name   string
		target string
		serve  http.HandlerFunc
		calls  int32
	}{
		{"oversized portal", portalPath, oversized, 1},
		{"oversized archive", kmzPath, oversized, 1},
		{"oversized chunked portal", portalPath, chunkedBody([]byte(page + "<!--" + strings.Repeat("x", 1<<20) + "-->")), 1},
		{"encoded portal", portalPath, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = fmt.Fprint(w, page)
		}, 1},
		{"partial status", kmzPath, status(http.StatusPartialContent), 1},
		{"permanent status", kmzPath, status(http.StatusNotFound), 1},
		{"retry budget", kmzPath, status(http.StatusServiceUnavailable), 2},
		{"missing archive length", kmzPath, chunkedBody(archive), 1},
		{"truncated archive", kmzPath, truncated, 2},
		{"redirect loop", kmzPath, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, kmzURL, http.StatusFound)
		}, 3},
		{"invalid Last-Modified", kmzPath, distribution("", archive, "unknown date"), 1},
		{"repeated Last-Modified", kmzPath, func(w http.ResponseWriter, _ *http.Request) {
			w.Header()["Last-Modified"] = []string{fileDate, fileDate}
			w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
			_, _ = w.Write(archive)
		}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			normal := distribution(page, archive, fileDate)
			var calls atomic.Int32
			handler := func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == test.target {
					calls.Add(1)
					test.serve(w, r)
					return
				}
				normal(w, r)
			}
			got, err := xunta.NewClient(fixtureTransport(t, handler)).Fetch0049(t.Context())
			if err == nil || len(got.Stages) != 0 || calls.Load() != test.calls {
				t.Fatalf("calls = %d, want %d; stages = %v, error = %v", calls.Load(), test.calls, stageIDs(got), err)
			}
		})
	}
}

func TestFetch0049RetriesRateLimit(t *testing.T) {
	normal := distribution(portalFixture(t), fixture(t, "xunta-0049.kmz"), fileDate)
	var calls atomic.Int32
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == kmzPath && calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		normal(w, r)
	}
	got, err := xunta.NewClient(fixtureTransport(t, handler)).Fetch0049(t.Context())
	if err != nil || len(got.Stages) != 6 || calls.Load() != 2 {
		t.Fatalf("calls = %d, stages = %v, error = %v", calls.Load(), stageIDs(got), err)
	}
}

func TestFetch0049HonorsCallerDeadline(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	client := xunta.NewClient(fixtureTransport(t, handler))
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	if _, err := client.Fetch0049(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected caller deadline, got %v", err)
	}
}

func stageIDs(dataset xunta.Dataset) []string {
	ids := make([]string, 0, len(dataset.Stages))
	for _, stage := range dataset.Stages {
		ids = append(ids, stage.Identity.String())
	}
	slices.Sort(ids)
	return ids
}

func omitSeed(page string) string {
	return strings.Replace(page, "nas etapas Bruma-Sigueiro e Sigueiro-Santiago.", "na etapa Bruma-Sigueiro.", 1)
}

func portalFixture(t *testing.T) string {
	t.Helper()
	return string(fixture(t, "xunta-0049.html"))
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func distribution(page string, archive []byte, lastModified string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "abertos.xunta.gal" && r.URL.Path == portalPath:
			_, _ = fmt.Fprint(w, page)
		case r.Host == "abertos.xunta.gal" && r.URL.Path == filePath:
			http.Redirect(w, r, kmzURL, http.StatusFound)
		case r.Host == "www.caminodesantiago.gal" && r.URL.Path == kmzPath:
			w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
			if lastModified != "" {
				w.Header().Set("Last-Modified", lastModified)
			}
			_, _ = w.Write(archive)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func oversized(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Length", "3145728")
	w.WriteHeader(http.StatusOK)
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

func truncated(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Length", "20")
	_, _ = fmt.Fprint(w, "partial")
}

func chunkedBody(body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush()
		_, _ = w.Write(body)
	}
}

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Send allowed requests to httptest without changing the URLs seen by the
// client's redirect policy. No official host is contacted.
func fixtureTransport(t *testing.T, handler http.HandlerFunc) http.RoundTripper {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	destination, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return testTransport(func(r *http.Request) (*http.Response, error) {
		local := r.Clone(r.Context())
		local.Host = r.URL.Host
		local.URL.Scheme, local.URL.Host = destination.Scheme, destination.Host
		return server.Client().Transport.RoundTrip(local)
	})
}
