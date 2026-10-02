package adminapp

import (
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
)

func TestParseEvaluateArgsAcceptsOneCoordinate(t *testing.T) {
	r, err := parseEvaluateArgs([]string{"--duration", "2", "--latitude", "42.7", "--longitude", "-8.7", "--altitude", "600"})
	if err != nil || len(r.Points) != 1 || r.Points[0].Source != hiking.SourceCoordinate || r.Points[0].Coordinate != (hiking.Coordinate{Latitude: 42.7, Longitude: -8.7}) || r.Points[0].Altitude == nil || *r.Points[0].Altitude != 600 {
		t.Fatalf("request=%+v err=%v", r, err)
	}
}

func TestParseEvaluateArgsRejectsIncompleteMixedAndRepeatedCoordinates(t *testing.T) {
	for _, args := range [][]string{
		{"--duration", "1", "--latitude", "42"},
		{"--duration", "1", "--longitude", "-8"},
		{"--duration", "1", "--latitude", "91", "--longitude", "-8"},
		{"--duration", "1", "--latitude", "NaN", "--longitude", "-8"},
		{"--duration", "1", "--latitude", "42", "--longitude", "-8", "--altitude", "9001"},
		{"--duration", "1", "--latitude", "42", "--longitude", "-8", "--latitude", "43"},
		{"--duration", "1", "--latitude", "42", "--longitude", "-8", "--longitude", "-7"},
		{"--duration", "1", "--latitude", "42", "--longitude", "-8", "--altitude", "1", "--altitude", "2"},
		{"--duration", "1", "--target-revision", "7", "--latitude", "42", "--longitude", "-8"},
		{"--duration", "1", "--target-revision", "7", "--altitude", "1"},
	} {
		if _, err := parseEvaluateArgs(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestParseEvaluateArgsPreservesRevisionOrderAndAltitude(t *testing.T) {
	request, err := parseEvaluateArgs([]string{"--duration", "2", "--target-revision", "9@500", "--target-revision", "4"})
	if err != nil {
		t.Fatal(err)
	}
	if request.Duration != 2 || len(request.Points) != 2 || request.Points[0].TargetRevision != 9 || request.Points[1].TargetRevision != 4 || request.Points[0].Altitude == nil || *request.Points[0].Altitude != 500 || request.Points[1].Altitude != nil {
		t.Fatalf("request = %+v", request)
	}
}

func TestParseEvaluateArgsRejectsInvalidInput(t *testing.T) {
	cases := map[string][]string{
		"missing duration":    {"--target-revision", "1"},
		"missing revision":    {"--duration", "2"},
		"six revisions":       {"--duration", "2", "--target-revision", "1", "--target-revision", "1", "--target-revision", "1", "--target-revision", "1", "--target-revision", "1", "--target-revision", "1"},
		"zero id":             {"--duration", "2", "--target-revision", "0"},
		"negative id":         {"--duration", "2", "--target-revision", "-1"},
		"bad id":              {"--duration", "2", "--target-revision", "x"},
		"bad altitude":        {"--duration", "2", "--target-revision", "1@NaN"},
		"high altitude":       {"--duration", "2", "--target-revision", "1@9001"},
		"fractional duration": {"--duration", "1.5", "--target-revision", "1"},
		"extra argument":      {"--duration", "2", "--target-revision", "1", "extra"},
		"unknown flag":        {"--duration", "2", "--target-revision", "1", "--latitude", "42"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseEvaluateArgs(args); err == nil {
				t.Fatalf("accepted %v", args)
			}
		})
	}
}

func TestParseEvaluateArgsAcceptsSharedRevisionAsSeparatePoints(t *testing.T) {
	request, err := parseEvaluateArgs([]string{"--duration", "2", "--target-revision", "3@400", "--target-revision", "3@1600"})
	if err != nil {
		t.Fatal(err)
	}
	if len(request.Points) != 2 || request.Points[0].TargetRevision != 3 || request.Points[1].TargetRevision != 3 ||
		*request.Points[0].Altitude != 400 || *request.Points[1].Altitude != 1600 {
		t.Fatalf("request = %+v", request)
	}
}
