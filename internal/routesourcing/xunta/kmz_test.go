package xunta_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

func TestReadKMZRecognizesAllPinnedStages(t *testing.T) {
	stages := readPinnedStages(t)
	keys := make([]string, 0, len(stages))
	for _, stage := range stages {
		keys = append(keys, stage.Identity.String())
	}
	slices.Sort(keys)
	want := []string{"xunta:0049/e01", "xunta:0049/e01v", "xunta:0049/e02", "xunta:0049/e03", "xunta:0049/e04", "xunta:0049/e05"}
	if !slices.Equal(keys, want) {
		t.Fatalf("identities = %v, want %v", keys, want)
	}
}

func TestReadKMZOrientsThePinnedSeed(t *testing.T) {
	stages := readPinnedStages(t)
	index := slices.IndexFunc(stages, func(s xunta.Stage) bool { return s.Identity.Key == "0049/e05" })
	if index < 0 {
		t.Fatal("seed is absent from the pinned inventory")
	}
	seed := stages[index]
	if seed.Err != nil || seed.Name.Text != "SIGÜEIRO-SANTIAGO" || seed.Name.Language != "und" || len(seed.Track) != 328 {
		t.Fatalf("seed name = %+v, vertices = %d, error = %v", seed.Name, len(seed.Track), seed.Err)
	}
	assertEndpoints(t, seed.Track,
		routecatalog.Coordinate{Latitude: 42.96960635400006, Longitude: -8.442228343999943},
		routecatalog.Coordinate{Latitude: 42.88090739400008, Longitude: -8.544470436999973})
	if len(seed.JoinsMeters) != 1 || math.Round(seed.JoinsMeters[0]*100) != 119 {
		t.Fatalf("joins = %v, want 1.19 m when rounded", seed.JoinsMeters)
	}
}

func readPinnedStages(t *testing.T) []xunta.Stage {
	t.Helper()
	body, err := os.ReadFile("testdata/xunta-0049.kmz")
	if err != nil {
		t.Fatal(err)
	}
	stages, err := xunta.ReadKMZ(body, "0049")
	if err != nil {
		t.Fatal(err)
	}
	return stages
}

func TestReadKMZUsesOnlyDirectOrdinalSegments(t *testing.T) {
	first := placemark("e01Vt01- First", "0,0,0 0.001,0,0")
	second := placemark("CPO-E01vt02 Second", "0.002,0,0 0.00101,0,0")
	variant := placemark("e01vt01c- Variant", "incorrect")
	annotation := `<Placemark><Point><coordinates>0,0</coordinates></Point></Placemark>`
	parent := folder("Whole itinerary", placemark("Whole itinerary", "incorrect"))
	child := folder("e01vt03- Section", placemark("e01vt03- Nested segment", "incorrect"))
	stages, err := xunta.ReadKMZ(kmz(t, kml(parent+folder("  E01V-   Example  ", second+variant+annotation+first+child))), "0049")
	if err != nil || len(stages) != 1 {
		t.Fatalf("inventoried %d stages: %v", len(stages), err)
	}
	stage := stages[0]
	if stage.Identity.Key != "0049/e01v" || stage.Name.Text != "Example" || stage.Err != nil {
		t.Fatalf("stage identity = %s, name = %+v, error = %v", stage.Identity, stage.Name, stage.Err)
	}
	assertEndpoints(t, stage.Track, routecatalog.Coordinate{}, routecatalog.Coordinate{Longitude: 0.002})
	if len(stage.Track) != 3 || stage.Track[1].Longitude != 0.001 || len(stage.JoinsMeters) != 1 {
		t.Fatalf("track = %v, joins = %v; want the preceding endpoint retained", stage.Track, stage.JoinsMeters)
	}
}

func TestReadKMZKeepsInvalidStagesInTheInventory(t *testing.T) {
	first := placemark("e01t01", "0,0 0.001,0")
	for _, tc := range []struct {
		name, content string
		want          error
	}{
		{"no segments", "", xunta.ErrInvalidTrack},
		{"missing ordinal", first + placemark("e01t03", "0.001,0 0.002,0"), xunta.ErrInvalidTrack},
		{"duplicate ordinal", first + first, xunta.ErrInvalidTrack},
		{"ambiguous segment name", `<Placemark><name>e01t01</name><name>e01t02</name><LineString><coordinates>0,0 0.001,0</coordinates></LineString></Placemark>`, xunta.ErrInvalidTrack},
		{"multiple lines", `<Placemark><name>e01t01</name><MultiGeometry><LineString><coordinates>0,0 1,0</coordinates></LineString><LineString><coordinates>1,0 2,0</coordinates></LineString></MultiGeometry></Placemark>`, xunta.ErrInvalidTrack},
		{"duplicate coordinate elements", `<Placemark><name>e01t01</name><LineString><coordinates>0,0 1,0</coordinates><coordinates>1,0 2,0</coordinates></LineString></Placemark>`, xunta.ErrInvalidTrack},
		{"invalid coordinate", placemark("e01t01", "0,0 181,0"), xunta.ErrInvalidTrack},
		{"invalid tuple", placemark("e01t01", "0,0 0.001,0,0,42"), xunta.ErrInvalidTrack},
		{"nonfinite latitude", placemark("e01t01", "0,0 0.001,NaN"), xunta.ErrInvalidTrack},
		{"zero-length segment", placemark("e01t01", "0,0 0,0"), xunta.ErrInvalidTrack},
		{"gap over five metres", first + placemark("e01t02", "0.001046,0 0.002,0"), xunta.ErrDiscontinuousTrack},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := kmz(t, kml(folder("e01- Example", tc.content)+folder("e02- Other", placemark("e02t01", "0,0 0.002,0"))))
			stages, err := xunta.ReadKMZ(body, "0049")
			if err != nil || len(stages) != 2 {
				t.Fatalf("inventoried %d stages: %v", len(stages), err)
			}
			if got := stages[0]; got.Identity.Key != "0049/e01" || len(got.Track) != 0 || !errors.Is(got.Err, tc.want) {
				t.Fatalf("invalid stage = %+v, want %v", got, tc.want)
			}
			if stages[1].Err != nil || len(stages[1].Track) != 2 {
				t.Fatalf("independent stage = %+v", stages[1])
			}
		})
	}
}

func TestReadKMZAcceptsFiveMetresBetweenSegments(t *testing.T) {
	// A latitude delta of 5 / radius radians at the equator.
	delta := 5.0 / 6371008.8 * 180 / math.Pi
	first := placemark("e01t01", "-0.001,0 0,0")
	second := placemark("e01t02", fmt.Sprintf("0,%.17g 0,0.001", delta))
	stages, err := xunta.ReadKMZ(kmz(t, kml(folder("e01- Example", first+second))), "0049")
	if err != nil || len(stages) != 1 || stages[0].Err != nil || len(stages[0].JoinsMeters) != 1 {
		t.Fatalf("five-metre join: %+v, %v", stages, err)
	}
}

func TestReadKMZCannotUseATruncatedSeedEvenIfItStartsInSigueiro(t *testing.T) {
	first := placemark("e05t01", "-8.442228,42.969606 -8.446383,42.965614")
	stages, err := xunta.ReadKMZ(kmz(t, kml(folder("e05- SIGÜEIRO-SANTIAGO", first))), "0049")
	if err != nil || len(stages) != 1 || stages[0].Identity.Key != "0049/e05" || !errors.Is(stages[0].Err, xunta.ErrUnverifiedEndpoints) || len(stages[0].Track) != 0 {
		t.Fatalf("truncated seed = %+v, %v", stages, err)
	}
}

func TestReadKMZKeepsDuplicateIdentitiesVisibleAsAmbiguous(t *testing.T) {
	stages, err := xunta.ReadKMZ(kmz(t, kml(folder("E01- first", placemark("e01t01", "0,0 0.01,0"))+folder("e01- second", ""))), "0049")
	if err != nil || len(stages) != 2 || stages[0].Identity.Key != "0049/e01" || stages[0].Identity != stages[1].Identity {
		t.Fatalf("duplicate inventory = %+v, %v", stages, err)
	}
}

func TestReadKMZRejectsUntrustworthyDocuments(t *testing.T) {
	valid := kml(folder("e01- Example", ""))
	for name, body := range map[string][]byte{
		"invalid archive":       []byte("not a zip"),
		"oversized archive":     make([]byte, 2<<20+1),
		"oversized KML":         kmz(t, kml(strings.Repeat(" ", 8<<20))),
		"multiple KML":          kmz(t, valid, valid),
		"missing KML":           kmz(t),
		"trailing document":     kmz(t, valid+valid),
		"trailing text":         kmz(t, valid+"unexpected"),
		"incorrect root":        kmz(t, `<Folder xmlns="http://www.opengis.net/kml/2.2"/>`),
		"incorrect dialect":     kmz(t, `<kml xmlns="urn:foreign"><Document/></kml>`),
		"unsupported structure": kmz(t, `<kml xmlns="http://www.opengis.net/kml/2.2"><NotDocument/></kml>`),
		"broken markup":         kmz(t, valid[:len(valid)-1]),
		"XML directive":         kmz(t, `<!DOCTYPE kml>`+valid),
		"ambiguous folder name": kmz(t, kml(`<Folder><name>e01- First</name><name>e02- Second</name></Folder>`)),
		"excessive nesting":     kmz(t, kml(strings.Repeat("<Folder>", 80)+strings.Repeat("</Folder>", 80))),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := xunta.ReadKMZ(body, "0049"); err == nil || len(got) != 0 {
				t.Fatalf("untrustworthy archive yielded %d stages, %v", len(got), err)
			}
		})
	}
	if got, err := xunta.ReadKMZ(kmz(t, valid), "049"); err == nil || len(got) != 0 {
		t.Fatalf("invalid dataset yielded %d stages, %v", len(got), err)
	}
}

func kml(content string) string {
	return `<kml xmlns="http://www.opengis.net/kml/2.2"><Document>` + content + `</Document></kml>`
}

func folder(name, contents string) string {
	return `<Folder><name>` + name + `</name>` + contents + `</Folder>`
}

func placemark(name, coords string) string {
	return `<Placemark><name>` + name + `</name><LineString><coordinates>` + coords + `</coordinates></LineString></Placemark>`
}

func kmz(t *testing.T, documents ...string) []byte {
	t.Helper()
	var body bytes.Buffer
	zw := zip.NewWriter(&body)
	for i, document := range documents {
		file, err := zw.Create(fmt.Sprintf("doc%d.kml", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(document)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

func assertEndpoints(t *testing.T, track []routecatalog.Coordinate, start, end routecatalog.Coordinate) {
	t.Helper()
	if len(track) < 2 {
		t.Fatalf("track = %v, want at least two vertices", track)
	}
	if track[0] != start || track[len(track)-1] != end {
		t.Fatalf("endpoints = %v → %v, want %v → %v", track[0], track[len(track)-1], start, end)
	}
}
