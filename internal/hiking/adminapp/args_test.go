package adminapp

import (
	"testing"
)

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
		"duplicate":           {"--duration", "2", "--target-revision", "1", "--target-revision", "1"},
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
