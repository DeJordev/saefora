package publicapi

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// These sentinels are private input or source data that no log, error or
// formatting may disclose.
const (
	logSentinelText      = "Texto Secreto"
	logSentinelID        = "4242424242"
	logSentinelName      = "Sentinela Privada"
	logSentinelLatitude  = "42.8806123"
	logSentinelLongitude = "8.5457321"
	logSentinelURL       = "upstream.example"
)

type searcherFunc func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error)

func (f searcherFunc) Search(ctx context.Context, text locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
	return f(ctx, text)
}

// observedHandler returns a handler whose clock advances 1,250 ms between
// readings, and its JSON log.
func observedHandler(searcher Searcher) (SearchHandler, *bytes.Buffer) {
	var logs bytes.Buffer
	handler := NewSearchHandler(searcher, searchlimit.New(), slog.New(slog.NewJSONHandler(&logs, nil)))
	reading := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	handler.now = func() time.Time {
		current := reading
		reading = reading.Add(1250 * time.Millisecond)
		return current
	}
	return handler, &logs
}

func sentinelNGBE() locationexperience.GeographicNameCandidate {
	return locationexperience.GeographicNameCandidate{
		Source: locationexperience.SourceNGBE, ID: logSentinelID, Name: logSentinelName, NGBECode: "4.1",
		Coordinate: &hiking.Coordinate{Latitude: 42.8806123, Longitude: -8.5457321},
	}
}

// records decodes every JSON log record, dropping its time.
func records(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var decoded []map[string]any
	for line := range strings.Lines(logs.String()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("decode log %q: %v", line, err)
		}
		delete(record, "time")
		decoded = append(decoded, record)
	}
	return decoded
}

func assertNoSentinel(t *testing.T, text string) {
	t.Helper()
	for _, private := range []string{logSentinelText, logSentinelID, logSentinelName, logSentinelLatitude, logSentinelLongitude, logSentinelURL} {
		if strings.Contains(text, private) {
			t.Fatalf("%q discloses %q", text, private)
		}
	}
}

func TestSearchGeographicNamesRecordsEachCompletedSearchOnceWithOnlyAggregates(t *testing.T) {
	tests := map[string]struct {
		result locationexperience.GeographicNameSearchResult
		err    error
		want   map[string]any
	}{
		"ok and incomplete": {
			result: locationexperience.GeographicNameSearchResult{
				Candidates:      []locationexperience.GeographicNameCandidate{sentinelNGBE(), sentinelNGBE()},
				MayBeIncomplete: true,
				Diagnostics:     locationexperience.SearchDiagnostics{Lookups: 5, LookupFailures: 2, JoinMismatches: 1},
			},
			want: map[string]any{"level": "INFO", "outcome": "ok", "results": 2.0,
				"lookups": 5.0, "lookup_failures": 2.0, "join_mismatches": 1.0},
		},
		"empty after mismatches": {
			result: locationexperience.GeographicNameSearchResult{
				MayBeIncomplete: true,
				Diagnostics:     locationexperience.SearchDiagnostics{Lookups: 3, JoinMismatches: 3},
			},
			want: map[string]any{"level": "INFO", "outcome": "empty", "results": 0.0,
				"lookups": 3.0, "lookup_failures": 0.0, "join_mismatches": 3.0},
		},
		"unavailable": {
			result: locationexperience.GeographicNameSearchResult{
				Diagnostics: locationexperience.SearchDiagnostics{Lookups: 4, LookupFailures: 4},
			},
			err: fmt.Errorf("GET https://%s/%s: %w", logSentinelURL, logSentinelText, locationexperience.ErrSearchUnavailable),
			want: map[string]any{"level": "WARN", "outcome": "unavailable", "results": 0.0,
				"lookups": 4.0, "lookup_failures": 4.0, "join_mismatches": 0.0},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			handler, logs := observedHandler(searcherFunc(func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
				return test.result, test.err
			}))

			_, err := handler.SearchGeographicNames(context.Background(),
				api.SearchGeographicNamesRequestObject{Body: &api.GeographicNameSearchRequest{Text: logSentinelText}})
			if err != nil {
				t.Fatalf("SearchGeographicNames: %v", err)
			}

			want := maps.Clone(test.want)
			want["msg"] = "location.search"
			want["duration_ms"] = 1250.0
			got := records(t, logs)
			if len(got) != 1 || !maps.Equal(got[0], want) {
				t.Fatalf("records = %v\nwant one  %v", got, want)
			}
			assertNoSentinel(t, logs.String())
		})
	}
}

func TestSearchGeographicNamesRecordsNoSearchForRefusalsCallersOrDefects(t *testing.T) {
	hostile := errors.New("GET https://" + logSentinelURL + "/" + logSentinelText + " " + logSentinelID)
	ended, cancel := context.WithCancel(context.Background())
	tests := map[string]struct {
		ctx       context.Context
		text      string
		zeroLimit bool
		searcher  searcherFunc
	}{
		"invalid": {text: "\x00" + logSentinelText},
		"busy":    {zeroLimit: true},
		"abandoned caller": {ctx: ended, searcher: func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
			cancel()
			return locationexperience.GeographicNameSearchResult{}, locationexperience.ErrSearchUnavailable
		}},
		"unexpected error": {searcher: func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
			return locationexperience.GeographicNameSearchResult{}, hostile
		}},
		"unprojectable result": {searcher: func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
			invalid := sentinelNGBE()
			invalid.NGBECode = ""
			return locationexperience.GeographicNameSearchResult{Candidates: []locationexperience.GeographicNameCandidate{invalid}}, nil
		}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			handler, logs := observedHandler(test.searcher)
			if test.zeroLimit {
				handler.limit = searchlimit.Limit{}
			}
			ctx := cmp.Or(test.ctx, context.Background())
			text := cmp.Or(test.text, logSentinelText)

			response, err := handler.SearchGeographicNames(ctx, api.SearchGeographicNamesRequestObject{Body: &api.GeographicNameSearchRequest{Text: text}})

			if logs.Len() != 0 {
				t.Fatalf("logged %s, want nothing", logs)
			}
			for _, formatted := range []string{fmt.Sprintf("%v %+v %#v", err, err, err), fmt.Sprintf("%#v", response)} {
				assertNoSentinel(t, formatted)
			}
		})
	}
}
