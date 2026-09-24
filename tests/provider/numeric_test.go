package provider

import "testing"

func TestInstantsAreUTCRequiresAZeroOffsetOnEveryInstant(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"nested UTC instants", `{"features":[{"properties":{"modelRun":"2026-09-22T00:00:00Z","days":[{"timeInstant":"2026-09-22T01:00:00Z"}]}}]}`, true},
		{"explicit zero offset", `{"timeInstant":"2026-09-22T01:00:00+00:00"}`, true},
		{"one non-UTC instant", `{"a":{"timeInstant":"2026-09-22T01:00:00Z"},"b":{"timeInstant":"2026-09-22T03:00:00+02:00"}}`, false},
		{"non-UTC model run", `{"modelRun":"2026-09-22T02:00:00+02:00"}`, false},
		{"unparseable instant", `{"timeInstant":"yesterday"}`, false},
		{"no instant at all", `{"features":[]}`, false},
		{"non-string instant is only walked", `{"timeInstant":{"modelRun":"2026-09-22T00:00:00Z"}}`, true},
		{"invalid JSON", `{`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := instantsAreUTC([]byte(tc.raw)); got != tc.want {
				t.Fatalf("instantsAreUTC = %v, want %v", got, tc.want)
			}
		})
	}
}
