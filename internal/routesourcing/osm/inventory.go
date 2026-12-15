package osm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// GaliciaAreaID is the Overpass area of the Galicia administrative relation
// 349036. It pins the inventory scope even if the area's name changes.
const GaliciaAreaID = 3600349036

// maxInventoryAge is the oldest Overpass database that can prove an absence.
const maxInventoryAge = 48 * time.Hour

// ErrIncompleteInventory marks an Overpass response that cannot prove an
// absence: it carries a remark, another scope, an incoherent final count or
// a database timestamp that is invalid, in the future or older than 48 h.
var ErrIncompleteInventory = errors.New("incomplete osm inventory")

// Inventory is the Overpass inventory of hiking relations in Galicia.
// Relations lists, in ascending order, the distinct relations whose ref is a
// single admitted PR-G, GR or SL-G reference. Incomplete is nil only when the
// response passed every completeness check; an incomplete inventory still
// names relations to fetch, but no absence follows from it.
type Inventory struct {
	SourceTimestamp time.Time
	Relations       []int64
	Incomplete      error
}

type overpassDocument struct {
	OSM3S struct {
		Base string `json:"timestamp_osm_base"`
	} `json:"osm3s"`
	Remark   *string           `json:"remark"`
	Elements []overpassElement `json:"elements"`
}

type overpassElement struct {
	Type string            `json:"type"`
	ID   *int64            `json:"id"`
	Tags map[string]string `json:"tags"`
}

// ParseInventory reads the response of the pinned Galicia inventory query.
// now is the clock against which the database timestamp is checked. An error
// means the response is not an Overpass JSON document at all.
func ParseInventory(data []byte, now time.Time) (Inventory, error) {
	doc, err := decodeOverpass(data)
	if err != nil {
		return Inventory{}, fmt.Errorf("decode overpass inventory: %w", err)
	}
	var inventory Inventory
	relations := make([]int64, 0, len(doc.Elements))
	for _, element := range doc.Elements {
		if element.Type != "relation" {
			continue
		}
		relations = append(relations, *element.ID)
		if admittedRef.MatchString(strings.TrimSpace(element.Tags["ref"])) {
			inventory.Relations = append(inventory.Relations, *element.ID)
		}
	}
	slices.Sort(inventory.Relations)
	inventory.Relations = slices.Compact(inventory.Relations)
	inventory.SourceTimestamp, inventory.Incomplete = doc.checkTimestamp(now)
	inventory.Incomplete = errors.Join(doc.checkCompleteness(relations), inventory.Incomplete)
	if inventory.Incomplete != nil {
		inventory.Incomplete = fmt.Errorf("%w: %w", ErrIncompleteInventory, inventory.Incomplete)
	}
	return inventory, nil
}

func decodeOverpass(data []byte) (overpassDocument, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var doc overpassDocument
	if err := decoder.Decode(&doc); err != nil {
		return overpassDocument{}, err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return overpassDocument{}, errors.New("data after the document")
	}
	if doc.Elements == nil {
		return overpassDocument{}, errors.New("missing elements")
	}
	for _, element := range doc.Elements {
		if element.ID == nil {
			return overpassDocument{}, fmt.Errorf("%s element without id", element.Type)
		}
	}
	return doc, nil
}

// checkCompleteness verifies the remark, the scope and the final count
// against the relation ids in the order the response listed them.
func (d overpassDocument) checkCompleteness(relations []int64) error {
	elements := d.Elements
	switch {
	case d.Remark != nil:
		return errors.New("response carries a remark")
	case len(elements) < 2 || elements[0].Type != "area" || *elements[0].ID != GaliciaAreaID:
		return errors.New("first element is not the Galicia area")
	case elements[len(elements)-1].Type != "count":
		return errors.New("last element is not the final count")
	case len(relations) != len(elements)-2:
		return errors.New("unexpected elements between the area and the count")
	}
	return checkCount(elements[len(elements)-1].Tags, relations)
}

// checkCount requires a final count of only relations, as many as received,
// with distinct ids.
func checkCount(count map[string]string, relations []int64) error {
	for key, want := range map[string]int{"nodes": 0, "ways": 0, "areas": 0, "relations": len(relations), "total": len(relations)} {
		if got, err := strconv.Atoi(count[key]); err != nil || got != want {
			return fmt.Errorf("final count %s=%q, want %d", key, count[key], want)
		}
	}
	if len(slices.Compact(slices.Sorted(slices.Values(relations)))) != len(relations) {
		return errors.New("repeated relation ids")
	}
	return nil
}

func (d overpassDocument) checkTimestamp(now time.Time) (time.Time, error) {
	base, err := time.Parse(time.RFC3339, d.OSM3S.Base)
	switch {
	case err != nil:
		return time.Time{}, errors.New("invalid timestamp_osm_base")
	case base.After(now):
		return base, errors.New("timestamp_osm_base is in the future")
	case now.Sub(base) > maxInventoryAge:
		return base, errors.New("timestamp_osm_base is older than 48 h")
	}
	return base, nil
}

// Eligible reports whether the relation/{id} document still describes a
// type=route, route=hiking or foot relation with an admitted reference. It
// confirms or refutes an absence from the inventory; an error means the
// document cannot do either.
func Eligible(data []byte, id int64) (bool, error) {
	doc, err := decodeDocument(data)
	if err != nil {
		return false, fmt.Errorf("decode osm document: %w", err)
	}
	rel, err := doc.relation(id)
	if err != nil {
		return false, err
	}
	tags, err := rel.tags()
	if err != nil {
		return false, err
	}
	hiking := tags["route"] == "hiking" || tags["route"] == "foot"
	return tags["type"] == "route" && hiking && admittedRef.MatchString(tags["ref"]), nil
}
