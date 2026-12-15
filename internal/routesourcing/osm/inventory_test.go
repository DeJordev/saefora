package osm

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseInventory_Reference(t *testing.T) {
	data, err := os.ReadFile("testdata/overpass-galicia-inventory.json")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC)
	got, err := ParseInventory(data, now)
	if err != nil {
		t.Fatalf("ParseInventory() error = %v", err)
	}
	if got.Incomplete != nil {
		t.Fatalf("Incomplete = %v, want nil", got.Incomplete)
	}
	if want := time.Date(2026, 12, 10, 14, 55, 2, 0, time.UTC); !got.SourceTimestamp.Equal(want) {
		t.Fatalf("SourceTimestamp = %v, want %v", got.SourceTimestamp, want)
	}
	// RS-07 counted 130 admitted references (121 PR-G, 9 GR) out of 347.
	if len(got.Relations) != 130 || !slices.IsSorted(got.Relations) || !slices.Contains(got.Relations, 5434597) {
		t.Fatalf("Relations = %d sorted=%t, want 130 sorted with 5434597", len(got.Relations), slices.IsSorted(got.Relations))
	}
}

const (
	areaElement  = `{"type":"area","id":3600349036}`
	prgElement   = `{"type":"relation","id":20,"tags":{"type":"route","route":"hiking","ref":" PR-G 170 "}}`
	grElement    = `{"type":"relation","id":10,"tags":{"type":"route","route":"foot","ref":"GR 58"}}`
	otherElement = `{"type":"relation","id":30,"tags":{"type":"route","route":"hiking","ref":"E-9"}}`
	countThree   = `{"type":"count","id":0,"tags":{"nodes":"0","ways":"0","relations":"3","areas":"0","total":"3"}}`
	freshBase    = "2026-12-10T12:00:00Z"
)

var inventoryNow = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func inventoryDocument(base string, extra string, elements ...string) []byte {
	return []byte(`{"version":0.6,"osm3s":{"timestamp_osm_base":"` + base + `"},` + extra +
		`"elements":[` + strings.Join(elements, ",") + `]}`)
}

func TestParseInventory_AdmitsReferencesInIDOrder(t *testing.T) {
	data := inventoryDocument(freshBase, "", areaElement, prgElement, grElement, otherElement, countThree)
	got, err := ParseInventory(data, inventoryNow)
	if err != nil || got.Incomplete != nil {
		t.Fatalf("ParseInventory() = %+v, %v", got, err)
	}
	if !slices.Equal(got.Relations, []int64{10, 20}) {
		t.Fatalf("Relations = %v, want [10 20]", got.Relations)
	}
}

func TestParseInventory_Incomplete(t *testing.T) {
	countTwo := strings.ReplaceAll(countThree, `"3"`, `"2"`)
	cases := []struct {
		name string
		data []byte
	}{
		{"remark", inventoryDocument(freshBase, `"remark":"runtime error: Query timed out",`, areaElement, prgElement, grElement, otherElement, countThree)},
		{"empty remark", inventoryDocument(freshBase, `"remark":"",`, areaElement, prgElement, grElement, otherElement, countThree)},
		{"no area", inventoryDocument(freshBase, "", prgElement, grElement, otherElement, countThree)},
		{"area not first", inventoryDocument(freshBase, "", prgElement, areaElement, grElement, otherElement, countThree)},
		{"other area", inventoryDocument(freshBase, "", `{"type":"area","id":3600000001}`, prgElement, grElement, otherElement, countThree)},
		{"second area", inventoryDocument(freshBase, "", areaElement, areaElement, prgElement, grElement, otherElement, countThree)},
		{"no count", inventoryDocument(freshBase, "", areaElement, prgElement, grElement, otherElement)},
		{"count not last", inventoryDocument(freshBase, "", areaElement, prgElement, grElement, countThree, otherElement)},
		{"count mismatch", inventoryDocument(freshBase, "", areaElement, prgElement, grElement, otherElement, countTwo)},
		{"total mismatch", inventoryDocument(freshBase, "", areaElement, prgElement, grElement, otherElement,
			strings.Replace(countThree, `"total":"3"`, `"total":"4"`, 1))},
		{"counted ways", inventoryDocument(freshBase, "", areaElement, prgElement, grElement, otherElement,
			strings.Replace(countThree, `"ways":"0"`, `"ways":"1"`, 1))},
		{"repeated id", inventoryDocument(freshBase, "", areaElement, prgElement, prgElement, otherElement, countThree)},
		{"unexpected element", inventoryDocument(freshBase, "", areaElement, prgElement, grElement, `{"type":"way","id":7}`, countThree)},
		{"invalid base", inventoryDocument("yesterday", "", areaElement, prgElement, grElement, otherElement, countThree)},
		{"future base", inventoryDocument("2026-12-11T12:00:01Z", "", areaElement, prgElement, grElement, otherElement, countThree)},
		{"stale base", inventoryDocument("2026-12-09T11:59:59Z", "", areaElement, prgElement, grElement, otherElement, countThree)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseInventory(tc.data, inventoryNow)
			if err != nil {
				t.Fatalf("ParseInventory() error = %v, want an incomplete inventory", err)
			}
			if !errors.Is(got.Incomplete, ErrIncompleteInventory) {
				t.Fatalf("Incomplete = %v, want ErrIncompleteInventory", got.Incomplete)
			}
		})
	}
}

func TestParseInventory_BoundaryFreshness(t *testing.T) {
	data := inventoryDocument("2026-12-09T12:00:00Z", "", areaElement, prgElement, grElement, otherElement, countThree)
	got, err := ParseInventory(data, inventoryNow)
	if err != nil || got.Incomplete != nil {
		t.Fatalf("ParseInventory() at exactly 48 h = %+v, %v, want complete", got, err)
	}
}

func TestParseInventory_Malformed(t *testing.T) {
	for name, data := range map[string]string{
		"not json":        "<html>busy</html>",
		"trailing data":   string(inventoryDocument(freshBase, "", areaElement, countThree)) + "{}",
		"trailing brace":  string(inventoryDocument(freshBase, "", areaElement, countThree)) + "}",
		"relation no id":  string(inventoryDocument(freshBase, "", areaElement, `{"type":"relation","tags":{}}`, countThree)),
		"no elements key": `{"osm3s":{"timestamp_osm_base":"` + freshBase + `"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseInventory([]byte(data), inventoryNow); err == nil {
				t.Fatal("ParseInventory() error = nil, want a malformed response")
			}
		})
	}
}
