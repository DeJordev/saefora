// Package osm fetches an OpenStreetMap hiking relation through a bounded
// Client and normalizes the relation/{id}/full document into its identity,
// admitted reference, name, declared duration and a single continuous track.
//
// Normalize is pure: it neither fetches data nor derives elevation. An
// expected exclusion is an *Omission; any other error is a malformed response.
package osm

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// Reason identifies why a relation is excluded from synchronization.
type Reason string

const (
	// ReasonNotHikingRoute is a relation that is not type=route with route=hiking or foot.
	ReasonNotHikingRoute Reason = "not_hiking_route"
	// ReasonMultiDayParent is a superroute or a relation with relation members.
	ReasonMultiDayParent Reason = "multi_day_parent"
	// ReasonRefNotAdmitted is a missing ref or one that is not a single PR-G, GR or SL-G reference.
	ReasonRefNotAdmitted Reason = "ref_not_admitted"
	// ReasonMissingName is a relation without name:gl, name:es or name.
	ReasonMissingName Reason = "missing_name"
	// ReasonDurationOutOfRange is a readable declared duration over 720 minutes.
	ReasonDurationOutOfRange Reason = "duration_out_of_range"
	// ReasonDiscontinuousTrack is a line that, after pruning, is not one open path or one cycle.
	ReasonDiscontinuousTrack Reason = "discontinuous_track"
	// ReasonInvalidTrack is a missing or repeated member, or orientation roles that contradict each other.
	ReasonInvalidTrack Reason = "invalid_track"
)

// Omission is an expected exclusion of a relation established from its own data.
type Omission struct {
	Reason Reason
	Detail string
}

func (o *Omission) Error() string {
	if o.Detail == "" {
		return "osm relation omitted: " + string(o.Reason)
	}
	return fmt.Sprintf("osm relation omitted: %s: %s", o.Reason, o.Detail)
}

// Spur is a dangling member way of at most 25 m removed from the line.
type Spur struct {
	WayID        int64
	LengthMeters float64
}

// Relation is a normalized hiking relation. DurationMinutes is the declared
// duration, or 0 when the relation declares none that can be read.
// ContentSHA256 digests the normalized content; the version, timestamp,
// pruning report and unused tags do not take part in it.
type Relation struct {
	Identity        syncedroute.Identity
	Version         int
	Timestamp       time.Time
	Ref             string
	Name            syncedroute.Name
	DurationMinutes int
	Track           []routecatalog.Coordinate
	LengthMeters    float64
	Pruned          []Spur
	ContentSHA256   string
}

const maxDurationMinutes = 720

var admittedRef = regexp.MustCompile(`(?i)^(?:PR-G|GR|SL-G)[\s-]*[0-9]+(?:\.[0-9]+)?$`)

// Normalize reads relation id from an OSM API relation/{id}/full document.
func Normalize(data []byte, id int64) (Relation, error) {
	doc, err := decodeDocument(data)
	if err != nil {
		return Relation{}, fmt.Errorf("decode osm document: %w", err)
	}
	rel, err := doc.relation(id)
	if err != nil {
		return Relation{}, err
	}
	out := Relation{
		Identity:  syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: fmt.Sprintf("relation/%d", id)},
		Version:   rel.Version,
		Timestamp: rel.Timestamp,
	}
	tags, err := rel.tags()
	if err != nil {
		return Relation{}, err
	}
	if err := checkKind(rel, tags); err != nil {
		return Relation{}, err
	}
	if out.Ref, out.Name, out.DurationMinutes, err = attributes(tags); err != nil {
		return Relation{}, err
	}
	line, err := doc.assemble(rel.Members)
	if err != nil {
		return Relation{}, err
	}
	out.Track, out.LengthMeters, out.Pruned = line.track, line.length, line.pruned
	out.ContentSHA256 = out.digest()
	return out, nil
}

func decodeDocument(data []byte) (document, error) {
	decoder := xml.NewTokenDecoder(osmTokens{xml.NewDecoder(bytes.NewReader(data))})
	var doc document
	for {
		token, err := decoder.Token()
		if err == io.EOF && doc.XMLName.Local != "" {
			return doc, nil
		}
		if err != nil {
			return document{}, err
		}
		switch token := token.(type) {
		case xml.StartElement:
			if doc.XMLName.Local != "" {
				return document{}, errors.New("multiple root elements")
			}
			if err := decoder.DecodeElement(&doc, &token); err != nil {
				return document{}, err
			}
		case xml.CharData:
			if len(bytes.TrimSpace(token)) != 0 {
				return document{}, errors.New("text outside the osm element")
			}
		}
	}
}

type osmTokens struct{ *xml.Decoder }

// Token checks the unqualified OSM attributes before DecodeElement can match
// a foreign or duplicate attribute to an OSM field.
func (d osmTokens) Token() (xml.Token, error) {
	token, err := d.RawToken()
	start, ok := token.(xml.StartElement)
	if !ok || err != nil {
		return token, err
	}
	if start.Name.Space != "" {
		return nil, fmt.Errorf("unexpected namespace on osm element %s", start.Name.Local)
	}
	seen := make(map[string]bool, len(start.Attr))
	for _, attr := range start.Attr {
		name := attr.Name.Local
		if attr.Name.Space != "" || name == "xmlns" || seen[name] {
			return nil, fmt.Errorf("unexpected or duplicate attribute %s on osm element %s", name, start.Name.Local)
		}
		seen[name] = true
	}
	return token, nil
}

func checkKind(rel xmlRelation, tags map[string]string) error {
	for _, m := range rel.Members {
		if m.Type == "relation" {
			return &Omission{Reason: ReasonMultiDayParent, Detail: "has relation members"}
		}
	}
	switch {
	case tags["type"] == "superroute":
		return &Omission{Reason: ReasonMultiDayParent, Detail: "superroute"}
	case tags["type"] != "route" || tags["route"] != "hiking" && tags["route"] != "foot":
		return &Omission{Reason: ReasonNotHikingRoute}
	}
	return nil
}

func attributes(tags map[string]string) (string, syncedroute.Name, int, error) {
	ref := tags["ref"]
	if !admittedRef.MatchString(ref) {
		return "", syncedroute.Name{}, 0, &Omission{Reason: ReasonRefNotAdmitted, Detail: strconv.Quote(ref)}
	}
	name, ok := sourceName(tags)
	if !ok {
		return "", syncedroute.Name{}, 0, &Omission{Reason: ReasonMissingName}
	}
	minutes := declaredMinutes(tags["duration"])
	if minutes > maxDurationMinutes {
		return "", syncedroute.Name{}, 0, &Omission{Reason: ReasonDurationOutOfRange, Detail: strconv.Quote(tags["duration"])}
	}
	return ref, name, minutes, nil
}

// sourceName prefers an explicit Galician name, then Spanish. A plain name
// has no verifiable language.
func sourceName(tags map[string]string) (syncedroute.Name, bool) {
	for _, candidate := range []struct{ key, lang string }{{"name:gl", "gl"}, {"name:es", "es"}, {"name", "und"}} {
		if text := tags[candidate.key]; text != "" {
			return syncedroute.Name{Text: text, Language: candidate.lang}, true
		}
	}
	return syncedroute.Name{}, false
}

var durationForm = regexp.MustCompile(`^([0-9]+)(?::([0-5][0-9]))?(?::([0-5][0-9]))?$`)

// declaredMinutes reads the OSM duration forms mm, hh:mm and hh:mm:ss,
// rounding seconds up to the next minute. Any other form, or zero, is 0.
func declaredMinutes(value string) int {
	parts := durationForm.FindStringSubmatch(value)
	if parts == nil {
		return 0
	}
	// The grammar guarantees digits, so a conversion error is out of range.
	first, _ := strconv.ParseUint(parts[1], 10, 64)
	first = min(first, maxDurationMinutes+1)
	if parts[2] == "" {
		return int(first)
	}
	minutes, _ := strconv.Atoi(parts[2])
	seconds, _ := strconv.Atoi(parts[3])
	return int(first)*60 + minutes + (seconds+59)/60
}

func (r Relation) digest() string {
	content := struct {
		Identity string
		Ref      string
		Name     syncedroute.Name
		Duration int
		Track    []routecatalog.Coordinate
	}{r.Identity.String(), r.Ref, r.Name, r.DurationMinutes, r.Track}
	encoded, err := json.Marshal(content)
	if err != nil {
		panic(fmt.Sprintf("encode osm content: %v", err)) // Plain strings and finite floats always encode.
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

type document struct {
	XMLName   xml.Name      `xml:"osm"`
	Nodes     []xmlNode     `xml:"node"`
	Ways      []xmlWay      `xml:"way"`
	Relations []xmlRelation `xml:"relation"`
}

type xmlRelation struct {
	ID        int64       `xml:"id,attr"`
	Version   int         `xml:"version,attr"`
	Timestamp time.Time   `xml:"timestamp,attr"`
	Members   []xmlMember `xml:"member"`
	Tags      []struct {
		Key   string  `xml:"k,attr"`
		Value *string `xml:"v,attr"`
	} `xml:"tag"`
}

func (d document) relation(id int64) (xmlRelation, error) {
	var found *xmlRelation
	for _, rel := range d.Relations {
		if rel.ID != id {
			continue
		}
		if found != nil {
			return xmlRelation{}, fmt.Errorf("duplicate osm relation %d", id)
		}
		found = &rel
	}
	if id <= 0 || found == nil {
		return xmlRelation{}, fmt.Errorf("osm document lacks the requested relation %d", id)
	}
	if found.Version < 1 || found.Timestamp.IsZero() {
		return xmlRelation{}, fmt.Errorf("osm relation %d lacks a version or timestamp", id)
	}
	return *found, nil
}

func (r xmlRelation) tags() (map[string]string, error) {
	tags := make(map[string]string, len(r.Tags))
	for _, tag := range r.Tags {
		if tag.Key == "" || tag.Value == nil {
			return nil, fmt.Errorf("osm relation %d has a tag without k or v", r.ID)
		}
		if _, repeated := tags[tag.Key]; repeated {
			return nil, fmt.Errorf("osm relation %d has a duplicate tag %q", r.ID, tag.Key)
		}
		tags[tag.Key] = strings.TrimSpace(*tag.Value)
	}
	return tags, nil
}
