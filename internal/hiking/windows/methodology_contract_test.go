package windows

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// methodologyPresentation is the shared web definition used to explain the
// policy wherever a hiking evaluation is presented, such as route detail or a
// location consultation. It is test-only: production Go code never depends on
// web sources.
const methodologyPresentation = "../../../web/app/hikingevaluation/methodology-policy.ts"

type presentedCriteria struct {
	PolicyVersion            string `json:"policyVersion"`
	PrecipitationMillimetres struct {
		MixedFrom       *float64 `json:"mixedFrom"`
		UnfavorableFrom *float64 `json:"unfavorableFrom"`
	} `json:"precipitationMillimetres"`
	WindKilometresPerHour struct {
		MixedFrom             *float64 `json:"mixedFrom"`
		UnfavorableFrom       *float64 `json:"unfavorableFrom"`
		MetresPerSecondFactor *float64 `json:"metresPerSecondFactor"`
		RoundingStep          *float64 `json:"roundingStep"`
	} `json:"windKilometresPerHour"`
	TemperatureCelsius struct {
		UnfavorableBelow *float64 `json:"unfavorableBelow"`
		FavorableFrom    *float64 `json:"favorableFrom"`
		MixedFrom        *float64 `json:"mixedFrom"`
		UnfavorableFrom  *float64 `json:"unfavorableFrom"`
	} `json:"temperatureCelsius"`
	DaylightMarginMinutes *float64 `json:"daylightMarginMinutes"`
}

// TestMethodologyPresentationMatchesPolicy keeps every web explanation of the
// policy bound to the evaluated one: changing the version or a limit here
// without updating the presentation definition fails.
func TestMethodologyPresentationMatchesPolicy(t *testing.T) {
	source, err := os.ReadFile(methodologyPresentation)
	if err != nil {
		t.Fatalf("read presentation: %v", err)
	}
	definition := delimitedDefinition(t, source)

	var presented presentedCriteria
	decoder := json.NewDecoder(bytes.NewReader(definition))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&presented); err != nil {
		t.Fatalf("decode presentation definition: %v", err)
	}

	if presented.PolicyVersion != PolicyVersion {
		t.Errorf("policyVersion = %q, want %q", presented.PolicyVersion, PolicyVersion)
	}
	limits := []struct {
		name  string
		value *float64
		want  float64
	}{
		{"precipitation mixed", presented.PrecipitationMillimetres.MixedFrom, precipitationMixed},
		{"precipitation unfavorable", presented.PrecipitationMillimetres.UnfavorableFrom, precipitationUnfavorable},
		{"wind mixed", presented.WindKilometresPerHour.MixedFrom, windMixed},
		{"wind unfavorable", presented.WindKilometresPerHour.UnfavorableFrom, windUnfavorable},
		{"wind conversion", presented.WindKilometresPerHour.MetresPerSecondFactor, windConversion},
		{"wind rounding step", presented.WindKilometresPerHour.RoundingStep, 1 / windPrecision},
		{"temperature unfavorable low", presented.TemperatureCelsius.UnfavorableBelow, temperatureUnfavorableLow},
		{"temperature favorable low", presented.TemperatureCelsius.FavorableFrom, temperatureFavorableLow},
		{"temperature mixed high", presented.TemperatureCelsius.MixedFrom, temperatureMixedHigh},
		{"temperature unfavorable high", presented.TemperatureCelsius.UnfavorableFrom, temperatureUnfavorableHigh},
		{"daylight margin minutes", presented.DaylightMarginMinutes, daylightMargin.Minutes()},
	}
	for _, limit := range limits {
		if limit.value == nil {
			t.Errorf("%s is missing from the presentation definition", limit.name)
			continue
		}
		if *limit.value != limit.want {
			t.Errorf("%s = %v, want %v", limit.name, *limit.value, limit.want)
		}
	}
}

// delimitedDefinition returns the object literal between the presentation
// markers, without its TypeScript declaration.
func delimitedDefinition(t *testing.T, source []byte) []byte {
	t.Helper()
	_, afterBegin, found := bytes.Cut(source, []byte("// methodology-policy:begin\n"))
	if !found {
		t.Fatal("presentation begin marker not found")
	}
	block, _, found := bytes.Cut(afterBegin, []byte("// methodology-policy:end"))
	if !found {
		t.Fatal("presentation end marker not found")
	}
	_, object, found := bytes.Cut(block, []byte("= "))
	if !found {
		t.Fatal("presentation definition assignment not found")
	}
	return object
}
