package gpx

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func document(body string) []byte {
	return []byte(`<gpx version="1.1" xmlns="http://www.topografix.com/GPX/1/1">` + body + `</gpx>`)
}

func track(points string) []byte {
	return document(`<trk><trkseg>` + points + `</trkseg></trk>`)
}

func point(lat, lon, elevation string) string {
	if elevation != "" {
		elevation = "<ele>" + elevation + "</ele>"
	}
	return `<trkpt lat="` + lat + `" lon="` + lon + `">` + elevation + `</trkpt>`
}

func reasonOf(t *testing.T, input []byte, want Reason) {
	t.Helper()
	got, err := Parse(input)
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Reason != want {
		t.Fatalf("Parse error = %v, want reason %q", err, want)
	}
	if len(got.Points) != 0 || got.DistanceMeters != 0 || got.CalculatedAscentMeters != nil {
		t.Fatalf("Parse returned partial track: %+v", got)
	}
}

func TestParseContinuousTrack(t *testing.T) {
	input := document(`<metadata><name>ignored</name></metadata><wpt lat="0" lon="0"/>` +
		`<trk><trkseg>` + point("0", "0", "10") + point("0", "1", "15") + point("0", "2", "12") + `</trkseg></trk>`)
	before := string(input)
	got, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Points) != 3 || got.Points[0].Longitude != 0 || got.Points[1].Longitude != 1 || got.Points[2].Longitude != 2 {
		t.Fatalf("points not preserved in order: %+v", got.Points)
	}
	// Two equatorial degrees on the WGS 84 authalic sphere.
	if math.Abs(got.DistanceMeters-222390.1) > 2 {
		t.Fatalf("distance = %f m, want 222390.1 ± 2 m", got.DistanceMeters)
	}
	if got.CalculatedAscentMeters == nil || *got.CalculatedAscentMeters != 5 {
		t.Fatalf("ascent = %v, want present 5", got.CalculatedAscentMeters)
	}
	if string(input) != before {
		t.Fatal("input bytes changed")
	}
}

func TestParseLoopAndElevation(t *testing.T) {
	tests := []struct {
		name   string
		points string
		ascent *float64
	}{
		{name: "loop", points: point("42", "-8", "4") + point("42.1", "-8", "4") + point("42", "-8", "4"), ascent: floatPtr(0)},
		{name: "climb and descend", points: point("42", "-8", "4") + point("42.1", "-8", "9") + point("42.2", "-8", "3"), ascent: floatPtr(5)},
		{name: "missing elevation", points: point("42", "-8", "4") + point("42.1", "-8", ""), ascent: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Parse(track(test.points))
			if err != nil {
				t.Fatal(err)
			}
			if got.DistanceMeters <= 0 || (got.CalculatedAscentMeters == nil) != (test.ascent == nil) {
				t.Fatalf("distance/ascent = %f/%v", got.DistanceMeters, got.CalculatedAscentMeters)
			}
			if test.ascent != nil && *got.CalculatedAscentMeters != *test.ascent {
				t.Fatalf("ascent = %f, want %f", *got.CalculatedAscentMeters, *test.ascent)
			}
		})
	}
}

func floatPtr(value float64) *float64 { return &value }

func TestParseValidationReasons(t *testing.T) {
	valid := point("42", "-8", "") + point("42.1", "-8", "")
	tests := []struct {
		name   string
		input  []byte
		reason Reason
	}{
		{"empty input", nil, MalformedXML},
		{"malformed XML", []byte(`<gpx><trk>`), MalformedXML},
		{"wrong root", []byte(`<other/>`), MalformedXML},
		{"second root", append(track(valid), document("")...), MalformedXML},
		{"wrong namespace", []byte(`<gpx xmlns="https://example.test/wrong"/>`), MalformedXML},
		{"foreign track namespace", document(`<trk xmlns="https://example.test/wrong"><trkseg>` + valid + `</trkseg></trk>`), MissingTrack},
		{"missing track", document(`<rte><rtept lat="42" lon="-8"/></rte>`), MissingTrack},
		{"route segment beside empty track", document(`<rte><trkseg>` + valid + `</trkseg></rte><trk><trkseg/></trk>`), EmptyTrack},
		{"foreign segment in track", document(`<trk><trkseg/><x:trkseg xmlns:x="https://example.test/x">` + valid + `</x:trkseg></trk>`), EmptyTrack},
		{"segment in foreign track", document(`<x:trk xmlns:x="https://example.test/x"><trkseg>` + valid + `</trkseg></x:trk><trk><trkseg/></trk>`), EmptyTrack},
		{"no segment", document(`<trk/>`), EmptyTrack},
		{"empty segment", track(""), EmptyTrack},
		{"one point", track(point("42", "-8", "")), DegenerateTrack},
		{"stationary", track(point("42", "-8", "") + point("42", "-8", "")), DegenerateTrack},
		{"two segments", document(`<trk><trkseg>` + valid + `</trkseg><trkseg>` + valid + `</trkseg></trk>`), DisconnectedSegments},
		{"two tracks", document(`<trk><trkseg>` + valid + `</trkseg></trk><trk><trkseg>` + valid + `</trkseg></trk>`), MultipleTracks},
		{"missing latitude", track(`<trkpt lon="-8"/>` + point("42", "-8", "")), InvalidCoordinate},
		{"malformed latitude", track(point("oops", "-8", "") + valid), InvalidCoordinate},
		{"NaN longitude", track(point("42", "NaN", "") + valid), InvalidCoordinate},
		{"infinite latitude", track(point("+Inf", "-8", "") + valid), InvalidCoordinate},
		{"latitude below range", track(point("-90.01", "-8", "") + valid), InvalidCoordinate},
		{"latitude above range", track(point("90.01", "-8", "") + valid), InvalidCoordinate},
		{"longitude below range", track(point("42", "-180.01", "") + valid), InvalidCoordinate},
		{"longitude above range", track(point("42", "180.01", "") + valid), InvalidCoordinate},
		{"missing longitude", track(`<trkpt lat="42"/>` + valid), InvalidCoordinate},
		{"malformed elevation", track(point("42", "-8", "bad") + valid), InvalidElevation},
		{"NaN elevation", track(point("42", "-8", "NaN") + valid), InvalidElevation},
		{"infinite elevation", track(point("42", "-8", "+Inf") + valid), InvalidElevation},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) { reasonOf(t, test.input, test.reason) })
	}
}

func TestParseCoordinateBoundariesAndExtensions(t *testing.T) {
	input := track(point("-90", "-180", "") + point("90", "180", ""))
	got, err := Parse(input)
	if err != nil || len(got.Points) != 2 || got.DistanceMeters <= 0 {
		t.Fatalf("boundary coordinates: track = %+v, error = %v", got, err)
	}
	input = document(`<extensions><trk><trkseg>` + point("0", "0", "") + `</trkseg></trk></extensions>` +
		`<trk><trkseg>` + point("42", "-8", "") + point("43", "-8", "") + `<extensions><trkpt lat="bad" lon="bad"/></extensions></trkseg></trk>`)
	got, err = Parse(input)
	if err != nil || len(got.Points) != 2 {
		t.Fatalf("extension content affected track: %+v, %v", got, err)
	}
	want, err := Parse(track(point("42", "-8", "") + point("43", "-8", "")))
	if err != nil {
		t.Fatal(err)
	}
	input = document(`<trk><trkseg>` + point("42", "-8", "") + point("43", "-8", "") + `</trkseg></trk>` +
		`<extensions><trkseg>` + point("0", "0", "") + `</trkseg></extensions>`)
	got, err = Parse(input)
	if err != nil || len(got.Points) != 2 || got.DistanceMeters != want.DistanceMeters {
		t.Fatalf("segment outside the track affected geometry: %+v, %v", got, err)
	}
}

func TestParseBoundsAndSafeErrors(t *testing.T) {
	valid := track(point("42", "-8", "") + point("43", "-8", ""))
	padding := strings.Repeat(" ", MaxInputBytes-len(valid))
	if _, err := Parse(append(valid, padding...)); err != nil {
		t.Fatalf("exact byte limit: %v", err)
	}
	reasonOf(t, append(valid, padding+" "...), InputTooLarge)

	points := strings.Repeat(`<trkpt lat="42" lon="-8"/>`, MaxPoints-1) + `<trkpt lat="43" lon="-8"/>`
	input := track(points)
	if _, err := Parse(input); err != nil {
		t.Fatalf("exact point limit: %v", err)
	}
	reasonOf(t, track(points+`<trkpt lat="44" lon="-8"/>`), TooManyPoints)

	private := track(point("42.123456", "-8.654321", "") + point("43", "-8", ""))
	private = append(private, []byte("<secret-permission-evidence>")...)
	_, err := Parse(private)
	if err == nil || strings.Contains(err.Error(), "42.123456") || strings.Contains(err.Error(), "<secret") {
		t.Fatalf("unsafe error: %v", err)
	}
}
