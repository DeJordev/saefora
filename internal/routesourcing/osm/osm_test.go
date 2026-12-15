package osm

import (
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

func TestNormalize_Seed(t *testing.T) {
	data, err := os.ReadFile("testdata/relation-5434597-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Normalize(data, 5434597)
	if err != nil {
		t.Fatalf("Normalize() error = %v", err)
	}
	want := seedSummary{
		Identity:  syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: "relation/5434597"},
		Version:   15,
		Timestamp: time.Date(2026, 2, 5, 9, 23, 36, 0, time.UTC),
		Ref:       "PR-G 170",
		Name:      syncedroute.Name{Text: "Ruta da Pedra e da Auga", Language: "gl"},
		Pruned:    []prunedSpur{{WayID: 1474358700, Decimetres: 67}},
		Vertices:  355,
		First:     routecatalog.Coordinate{Latitude: 42.4929705, Longitude: -8.7743546},
		Last:      routecatalog.Coordinate{Latitude: 42.4642235, Longitude: -8.7425428},
		// derive.py measures 6620.341 m with the same radius.
		Centimetres:  662034,
		DigestLength: 64,
	}
	if summary := summarize(got); !reflect.DeepEqual(summary, want) {
		t.Fatalf("Normalize() = %+v, want %+v", summary, want)
	}
}

type prunedSpur struct {
	WayID      int64
	Decimetres int
}

type seedSummary struct {
	Identity     syncedroute.Identity
	Version      int
	Timestamp    time.Time
	Ref          string
	Name         syncedroute.Name
	Duration     int
	Pruned       []prunedSpur
	Vertices     int
	First, Last  routecatalog.Coordinate
	Centimetres  int
	DigestLength int
}

func summarize(r Relation) seedSummary {
	s := seedSummary{
		Identity: r.Identity, Version: r.Version, Timestamp: r.Timestamp, Ref: r.Ref, Name: r.Name,
		Duration: r.DurationMinutes, Vertices: len(r.Track), Centimetres: int(math.Round(r.LengthMeters * 100)),
		DigestLength: len(r.ContentSHA256),
	}
	for _, spur := range r.Pruned {
		s.Pruned = append(s.Pruned, prunedSpur{WayID: spur.WayID, Decimetres: int(math.Round(spur.LengthMeters * 10))})
	}
	if len(r.Track) > 0 {
		s.First, s.Last = r.Track[0], r.Track[len(r.Track)-1]
	}
	return s
}

func TestNormalize_ContentDigest(t *testing.T) {
	base := pathFixture()
	digest := func(f fixture) string {
		t.Helper()
		got, err := Normalize(f.xml(), relationID)
		if err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		return got.ContentSHA256
	}
	original := digest(base)
	versioned := base
	versioned.version, versioned.timestamp = 9, "2026-11-01T00:00:00Z"
	versioned.tags = withTags(base.tags, map[string]string{"note": "ignored", "name:en": "Ignored"})
	if digest(versioned) != original {
		t.Fatal("version, timestamp or unused tags changed the content digest")
	}
	for name, tags := range map[string]map[string]string{
		"name":     {"name:gl": "Outra"},
		"ref":      {"ref": "PR-G 2"},
		"duration": {"duration": "01:00"},
	} {
		changed := base
		changed.tags = withTags(base.tags, tags)
		if digest(changed) == original {
			t.Errorf("%s did not change the content digest", name)
		}
	}
	moved := base
	moved.nodes = slices.Clone(base.nodes)
	moved.nodes[0].lat += 0.00001
	if digest(moved) == original {
		t.Error("geometry did not change the content digest")
	}
}

func TestNormalize_Tags(t *testing.T) {
	tests := []struct {
		name     string
		tags     map[string]string
		ref      string
		want     syncedroute.Name
		duration int
		omission Reason
	}{
		{name: "decimal reference", tags: map[string]string{"ref": " PR-G 148.1 "}, ref: "PR-G 148.1"},
		{name: "lower-case GR", tags: map[string]string{"ref": "gr 11"}, ref: "gr 11"},
		{name: "hyphenated SL-G", tags: map[string]string{"ref": "SL-G-12"}, ref: "SL-G-12"},
		{name: "composite reference", tags: map[string]string{"ref": "PR-G 170;GR 11"}, omission: ReasonRefNotAdmitted},
		{name: "unverified suffix", tags: map[string]string{"ref": "PR-G 170a"}, omission: ReasonRefNotAdmitted},
		{name: "other network", tags: map[string]string{"ref": "PR 170"}, omission: ReasonRefNotAdmitted},
		{name: "missing reference", tags: map[string]string{"ref": ""}, omission: ReasonRefNotAdmitted},
		{name: "superroute", tags: map[string]string{"type": "superroute"}, omission: ReasonMultiDayParent},
		{name: "cycling route", tags: map[string]string{"route": "bicycle"}, omission: ReasonNotHikingRoute},
		{name: "foot route", tags: map[string]string{"route": "foot"}, ref: "PR-G 1"},
		{name: "Spanish name", tags: map[string]string{"name:gl": "", "name:es": "Ruta", "name": "Rota"}, want: syncedroute.Name{Text: "Ruta", Language: "es"}},
		{name: "undetermined name", tags: map[string]string{"name:gl": " ", "name": " Rota "}, want: syncedroute.Name{Text: "Rota", Language: "und"}},
		{name: "missing name", tags: map[string]string{"name:gl": ""}, omission: ReasonMissingName},
		{name: "minutes", tags: map[string]string{"duration": "90"}, duration: 90},
		{name: "hours and minutes", tags: map[string]string{"duration": "1:30"}, duration: 90},
		{name: "seconds round up", tags: map[string]string{"duration": "01:30:01"}, duration: 91},
		{name: "longest day", tags: map[string]string{"duration": "12:00"}, duration: 720},
		{name: "over a day", tags: map[string]string{"duration": "12:01"}, omission: ReasonDurationOutOfRange},
		{name: "minutes too large for int", tags: map[string]string{"duration": "999999999999999999999"}, omission: ReasonDurationOutOfRange},
		{name: "hours too large for int", tags: map[string]string{"duration": "999999999999999999999:00"}, omission: ReasonDurationOutOfRange},
		{name: "leading zeros do not make a short duration oversized", tags: map[string]string{"duration": "000000000000000000001:00"}, duration: 60},
		{name: "zero is unusable", tags: map[string]string{"duration": "0:00"}},
		{name: "minutes out of range", tags: map[string]string{"duration": "1:60"}},
		{name: "ISO 8601 is not read", tags: map[string]string{"duration": "PT2H"}},
		{name: "free text", tags: map[string]string{"duration": "2 h"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := pathFixture()
			f.tags = withTags(f.tags, tt.tags)
			got, err := Normalize(f.xml(), relationID)
			if tt.omission != "" {
				assertOmission(t, err, tt.omission)
				return
			}
			if err != nil {
				t.Fatalf("Normalize() error = %v", err)
			}
			if tt.ref != "" && got.Ref != tt.ref {
				t.Errorf("Ref = %q, want %q", got.Ref, tt.ref)
			}
			if tt.want != (syncedroute.Name{}) && got.Name != tt.want {
				t.Errorf("Name = %+v, want %+v", got.Name, tt.want)
			}
			if got.DurationMinutes != tt.duration {
				t.Errorf("DurationMinutes = %d, want %d", got.DurationMinutes, tt.duration)
			}
		})
	}
}

func TestNormalize_MemberRelationIsAMultiDayParent(t *testing.T) {
	f := pathFixture()
	f.members = append(f.members, member{kind: "relation", ref: 77})
	_, err := Normalize(f.xml(), relationID)
	assertOmission(t, err, ReasonMultiDayParent)
}

func TestNormalize_Line(t *testing.T) {
	tests := []struct {
		name     string
		fixture  func() fixture
		track    []int64
		pruned   []int64
		omission Reason
	}{
		{name: "path starts at the lowest end node", fixture: pathFixture, track: []int64{1, 2, 3, 4}},
		{name: "nearest OSM coordinate below 25 m is pruned", fixture: spurFixture(0.0002248 * metresPerDegree), track: []int64{1, 2, 3, 4}, pruned: []int64{20}},
		{name: "nearest OSM coordinate above 25 m is kept", fixture: spurFixture(0.0002249 * metresPerDegree), omission: ReasonDiscontinuousTrack},
		{name: "25.1 m spur is kept", fixture: spurFixture(25.1), omission: ReasonDiscontinuousTrack},
		{name: "forked end keeps one tip", fixture: forkedEndFixture, track: []int64{1, 2, 3, 4, 31}, pruned: []int64{30}},
		{name: "separate components", fixture: componentsFixture, omission: ReasonDiscontinuousTrack},
		{name: "three ways between two nodes", fixture: thetaFixture, omission: ReasonDiscontinuousTrack},
		{name: "loop with a long tail", fixture: lollipopFixture, omission: ReasonDiscontinuousTrack},
		{name: "loop within one through way", fixture: embeddedLoopFixture, omission: ReasonDiscontinuousTrack},
		{name: "loop starts at the lowest junction by the lowest way", fixture: loopFixture, track: []int64{2, 3, 4, 2}},
		{name: "single closed way", fixture: closedWayFixture, track: []int64{3, 4, 5, 3}},
		{name: "forward role keeps the default", fixture: roleFixture("forward", ""), track: []int64{1, 2, 3, 4}},
		{name: "backward role reverses the default", fixture: roleFixture("backward", ""), track: []int64{4, 3, 2, 1}},
		{name: "incoherent roles", fixture: roleFixture("forward", "forward", "backward"), omission: ReasonInvalidTrack},
		{name: "other roles are ignored", fixture: alternativeFixture, track: []int64{1, 2, 3, 4}},
		{name: "missing way", fixture: missingWayFixture, omission: ReasonInvalidTrack},
		{name: "missing node", fixture: missingNodeFixture, omission: ReasonInvalidTrack},
		{name: "way with one node", fixture: degenerateWayFixture, omission: ReasonInvalidTrack},
		{name: "repeated way", fixture: repeatedWayFixture, omission: ReasonInvalidTrack},
		{name: "no way members", fixture: noWaysFixture, omission: ReasonInvalidTrack},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.fixture()
			got, err := Normalize(f.xml(), relationID)
			if tt.omission != "" {
				assertOmission(t, err, tt.omission)
				return
			}
			if err != nil {
				t.Fatalf("Normalize() error = %v", err)
			}
			if want := f.coordinates(tt.track); !slices.Equal(got.Track, want) {
				t.Errorf("Track = %v, want %v", got.Track, want)
			}
			var pruned []int64
			for _, spur := range got.Pruned {
				pruned = append(pruned, spur.WayID)
			}
			if !slices.Equal(pruned, tt.pruned) {
				t.Errorf("Pruned = %v, want %v", pruned, tt.pruned)
			}
		})
	}
}

func TestNormalize_MalformedResponses(t *testing.T) {
	valid := string(pathFixture().xml())
	noRef := strings.Replace(valid, `<tag k="ref" v="PR-G 1"/>`, "", 1)
	for name, data := range map[string][]byte{
		"not XML":                            []byte("<osm><relation"),
		"missing relation":                   pathFixture().xmlFor(relationID + 1),
		"bad timestamp":                      func() []byte { f := pathFixture(); f.timestamp = "yesterday"; return f.xml() }(),
		"missing version":                    func() []byte { f := pathFixture(); f.version = 0; return f.xml() }(),
		"missing timestamp":                  []byte(strings.Replace(string(pathFixture().xml()), ` timestamp="2026-01-02T03:04:05Z"`, "", 1)),
		"wrong root with no ref":             []byte(strings.NewReplacer("<osm ", "<other ", "</osm>", "</other>").Replace(noRef)),
		"trailing truncated XML with no ref": []byte(noRef + "<osm"),
		"leading text with no ref":           []byte("unexpected\n" + noRef),
		"duplicate relation":                 []byte(strings.Replace(noRef, "</osm>", `<relation id="900" version="4" timestamp="2026-01-03T00:00:00Z"><tag k="ref" v="PR-G 1"/></relation></osm>`, 1)),
		"duplicate ref tag":                  []byte(strings.Replace(valid, "</relation>", `<tag k="ref" v="other"/></relation>`, 1)),
		"duplicate ref attribute":            []byte(strings.Replace(valid, `v="PR-G 1"`, `v="PR-G 1" v="other"`, 1)),
		"namespaced attribute overrides ref": []byte(strings.Replace(valid, `v="PR-G 1"`, `v="PR-G 1" x:v="other" xmlns:x="urn:other"`, 1)),
		"missing tag value":                  []byte(strings.Replace(noRef, "</relation>", `<tag k="ref"/></relation>`, 1)),
		"missing latitude":                   []byte(strings.Replace(valid, ` lat="42.5"`, "", 1)),
		"out of bounds longitude":            []byte(strings.Replace(valid, ` lon="-8"`, ` lon="181"`, 1)),
		"non-finite latitude":                []byte(strings.Replace(valid, ` lat="42.5"`, ` lat="NaN"`, 1)),
		"empty longitude":                    []byte(strings.Replace(valid, ` lon="-8"`, ` lon=""`, 1)),
		"duplicate node":                     []byte(strings.Replace(valid, "</osm>", `<node id="1" lat="42.6" lon="-8"/></osm>`, 1)),
		"duplicate way":                      []byte(strings.Replace(valid, "</osm>", `<way id="10"><nd ref="2"/><nd ref="1"/></way></osm>`, 1)),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Normalize(data, relationID)
			var omission *Omission
			if err == nil || errors.As(err, &omission) {
				t.Fatalf("Normalize() error = %v, want a malformed response error", err)
			}
		})
	}
}

func TestNormalize_ZeroLengthTrack(t *testing.T) {
	f := pathFixture()
	for i := range f.nodes {
		f.nodes[i].lon = f.nodes[0].lon
	}
	_, err := Normalize(f.xml(), relationID)
	assertOmission(t, err, ReasonInvalidTrack)
}

func assertOmission(t *testing.T, err error, reason Reason) {
	t.Helper()
	var omission *Omission
	if !errors.As(err, &omission) || omission.Reason != reason {
		t.Fatalf("Normalize() error = %v, want omission %q", err, reason)
	}
}

const relationID = 900

// metresPerDegree converts a meridian distance into latitude degrees with the
// mean Earth radius the normalizer measures with.
const metresPerDegree = 6371008.8 * math.Pi / 180

type node struct {
	id       int64
	lat, lon float64
}

type way struct {
	id    int64
	nodes []int64
}

type member struct {
	kind string
	ref  int64
	role string
}

type fixture struct {
	nodes     []node
	ways      []way
	members   []member
	tags      map[string]string
	version   int
	timestamp string
}

// pathFixture is nodes 1–4 eastwards, about 82 m apart, joined by ways 10–12
// listed out of order.
func pathFixture() fixture {
	return fixture{
		nodes:     []node{east(1, 0), east(2, 1), east(3, 2), east(4, 3)},
		ways:      []way{{10, []int64{1, 2}}, {11, []int64{3, 2}}, {12, []int64{3, 4}}},
		members:   wayMembers(12, 10, 11),
		tags:      map[string]string{"type": "route", "route": "hiking", "ref": "PR-G 1", "name:gl": "Proba"},
		version:   3,
		timestamp: "2026-01-02T03:04:05Z",
	}
}

func spurFixture(metres float64) func() fixture {
	return func() fixture {
		f := pathFixture()
		// The equator makes the cutoff fixtures expressible as one latitude.
		for i := range f.nodes {
			f.nodes[i].lat = 0
		}
		f.nodes = append(f.nodes, north(f.nodes[1], 9, metres))
		f.ways = append(f.ways, way{20, []int64{2, 9}})
		f.members = append(f.members, wayMembers(20)...)
		return f
	}
}

func forkedEndFixture() fixture {
	f := pathFixture()
	f.nodes = append(f.nodes, north(east(30, 3), 30, 10), north(east(31, 3), 31, -10))
	f.ways = append(f.ways, way{30, []int64{4, 30}}, way{31, []int64{4, 31}})
	f.members = append(f.members, wayMembers(31, 30)...)
	return f
}

func componentsFixture() fixture {
	f := pathFixture()
	f.nodes = append(f.nodes, east(7, 6), east(8, 7))
	f.ways = append(f.ways, way{13, []int64{7, 8}})
	f.members = append(f.members, wayMembers(13)...)
	return f
}

// loopFixture is the triangle 2–3–4 entered from node 1.
func loopFixture() fixture {
	f := pathFixture()
	f.nodes = append(f.nodes[1:3], north(east(4, 1), 4, 80))
	f.ways = []way{{12, []int64{3, 4}}, {11, []int64{2, 3}}, {13, []int64{4, 2}}}
	f.members = wayMembers(13, 12, 11)
	return f
}

func lollipopFixture() fixture {
	f := loopFixture()
	f.nodes = append(f.nodes, east(1, 0))
	f.ways = append(f.ways, way{10, []int64{1, 2}})
	f.members = append(f.members, wayMembers(10)...)
	return f
}

func closedWayFixture() fixture {
	f := pathFixture()
	f.nodes = []node{east(3, 0), east(4, 1), north(east(5, 1), 5, 80)}
	f.ways = []way{{40, []int64{3, 4, 5, 3}}}
	f.members = wayMembers(40)
	return f
}

func embeddedLoopFixture() fixture {
	f := pathFixture()
	f.nodes = append(f.nodes, north(east(5, 1), 5, 80))
	f.ways = []way{{40, []int64{1, 2, 5, 3, 2, 4}}}
	f.members = wayMembers(40)
	return f
}

// roleFixture gives ways 10, 11 and 12 the listed roles in that order.
func roleFixture(roles ...string) func() fixture {
	return func() fixture {
		f := pathFixture()
		f.ways[1].nodes = []int64{2, 3}
		f.members = nil
		for i, role := range roles {
			f.members = append(f.members, member{kind: "way", ref: int64(10 + i), role: role})
		}
		for i := len(roles); i < 3; i++ {
			f.members = append(f.members, wayMembers(int64(10+i))...)
		}
		return f
	}
}

func alternativeFixture() fixture {
	f := spurFixture(100)()
	f.members[len(f.members)-1].role = "alternative"
	f.members = append(f.members, member{kind: "node", ref: 2, role: "guidepost"})
	return f
}

// thetaFixture joins nodes 1 and 2 by three ways, so neither end is open.
func thetaFixture() fixture {
	f := pathFixture()
	f.nodes = []node{east(1, 0), east(2, 1), north(east(5, 0), 5, 80), north(east(6, 0), 6, -80)}
	f.ways = []way{{10, []int64{1, 2}}, {11, []int64{1, 5, 2}}, {12, []int64{1, 6, 2}}}
	return f
}

func degenerateWayFixture() fixture {
	f := pathFixture()
	f.ways = append(f.ways, way{13, []int64{4}})
	f.members = append(f.members, wayMembers(13)...)
	return f
}

func missingWayFixture() fixture {
	f := pathFixture()
	f.ways = f.ways[:2]
	return f
}

func missingNodeFixture() fixture {
	f := pathFixture()
	f.nodes = f.nodes[:3]
	return f
}

func repeatedWayFixture() fixture {
	f := pathFixture()
	f.members = append(f.members, wayMembers(10)...)
	return f
}

func noWaysFixture() fixture {
	f := pathFixture()
	f.members = []member{{kind: "node", ref: 1}}
	return f
}

func east(id int64, step int) node {
	return node{id: id, lat: 42.5, lon: -8 + 0.001*float64(step)}
}

func north(n node, id int64, metres float64) node {
	return node{id: id, lat: n.lat + metres/metresPerDegree, lon: n.lon}
}

func wayMembers(ids ...int64) []member {
	members := make([]member, 0, len(ids))
	for _, id := range ids {
		members = append(members, member{kind: "way", ref: id})
	}
	return members
}

func withTags(base, changes map[string]string) map[string]string {
	tags := make(map[string]string, len(base)+len(changes))
	for k, v := range base {
		tags[k] = v
	}
	for k, v := range changes {
		tags[k] = v
	}
	return tags
}

func (f fixture) coordinates(ids []int64) []routecatalog.Coordinate {
	var track []routecatalog.Coordinate
	for _, id := range ids {
		i := slices.IndexFunc(f.nodes, func(n node) bool { return n.id == id })
		track = append(track, routecatalog.Coordinate{Latitude: f.nodes[i].lat, Longitude: f.nodes[i].lon})
	}
	return track
}

func (f fixture) xml() []byte { return f.xmlFor(relationID) }

func (f fixture) xmlFor(id int64) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<osm version=\"0.6\">\n")
	for _, n := range f.nodes {
		fmt.Fprintf(&b, " <node id=\"%d\" lat=\"%v\" lon=\"%v\"/>\n", n.id, n.lat, n.lon)
	}
	for _, w := range f.ways {
		fmt.Fprintf(&b, " <way id=\"%d\">", w.id)
		for _, ref := range w.nodes {
			fmt.Fprintf(&b, "<nd ref=\"%d\"/>", ref)
		}
		b.WriteString("</way>\n")
	}
	fmt.Fprintf(&b, " <relation id=\"%d\" version=\"%d\" timestamp=\"%s\">\n", id, f.version, f.timestamp)
	for _, m := range f.members {
		fmt.Fprintf(&b, "  <member type=\"%s\" ref=\"%d\" role=\"%s\"/>\n", m.kind, m.ref, m.role)
	}
	for k, v := range f.tags {
		fmt.Fprintf(&b, "  <tag k=%q v=%q/>\n", k, v)
	}
	b.WriteString(" </relation>\n</osm>\n")
	return []byte(b.String())
}

func TestEligible(t *testing.T) {
	current := func(tags string) []byte {
		return []byte(`<osm version="0.6"><relation id="7" version="3" timestamp="2026-12-01T10:00:00Z">` + tags + `</relation></osm>`)
	}
	for _, tc := range []struct {
		name string
		tags string
		want bool
	}{
		{"admitted", `<tag k="type" v="route"/><tag k="route" v="foot"/><tag k="ref" v=" SL-G 4 "/>`, true},
		{"lost reference", `<tag k="type" v="route"/><tag k="route" v="hiking"/>`, false},
		{"composite reference", `<tag k="type" v="route"/><tag k="route" v="hiking"/><tag k="ref" v="PR-G 1;GR 2"/>`, false},
		{"no longer hiking", `<tag k="type" v="route"/><tag k="route" v="bicycle"/><tag k="ref" v="PR-G 1"/>`, false},
		{"superroute", `<tag k="type" v="superroute"/><tag k="route" v="hiking"/><tag k="ref" v="GR 1"/>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Eligible(current(tc.tags), 7)
			if err != nil || got != tc.want {
				t.Fatalf("Eligible() = %t, %v, want %t", got, err, tc.want)
			}
		})
	}
	if _, err := Eligible(current(""), 8); err == nil {
		t.Fatal("Eligible() for another relation: error = nil")
	}
	if _, err := Eligible([]byte("<html/>"), 7); err == nil {
		t.Fatal("Eligible() for a non-OSM document: error = nil")
	}
}
