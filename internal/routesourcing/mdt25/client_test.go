package mdt25

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
)

const (
	sampleType   = "multipart/mixed; boundary=wcs"
	sampleSHA256 = "bef2fb5e3f53e5b1f2642c1ccdbd7cfca865833f3ede8490020201c11a34f6e6"
)

type reply struct {
	status      int
	contentType string
	body        []byte
	location    string
	drop        bool // close the connection without a response
	truncate    bool // declare one byte more than the body sends
}

type wcsServer struct {
	*httptest.Server
	attempts atomic.Int32
	request  atomic.Pointer[http.Request]
}

func newWCSServer(t *testing.T, replies ...reply) *wcsServer {
	t.Helper()
	s := &wcsServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(s.attempts.Add(1))
		s.request.Store(r.Clone(context.Background()))
		next := replies[min(n, len(replies))-1]
		if next.drop {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		w.Header().Set("Content-Type", next.contentType)
		if next.location != "" {
			w.Header().Set("Location", next.location)
		}
		if next.truncate {
			w.Header().Set("Content-Length", strconv.Itoa(len(next.body)+1))
		}
		w.WriteHeader(next.status)
		_, _ = w.Write(next.body)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *wcsServer) client(t *testing.T) *Client {
	t.Helper()
	client, err := NewClient(s.URL+servicePath, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.retryDelays = []time.Duration{0, 0}
	return client
}

func sample(t *testing.T) reply {
	t.Helper()
	body, err := os.ReadFile("../derive/testdata/ign-mdt25-prg170.asc")
	if err != nil {
		t.Fatal(err)
	}
	return reply{status: http.StatusOK, contentType: sampleType, body: body}
}

// seedTrack spans part of the pinned PR-G 170 window.
var seedTrack = []routecatalog.Coordinate{
	{Latitude: 42.470, Longitude: -8.770},
	{Latitude: 42.490, Longitude: -8.745},
	{Latitude: 42.480, Longitude: -8.760},
}

func TestClientRequestsTheTrackBoxWithInterpolationMargin(t *testing.T) {
	server := newWCSServer(t, sample(t))

	got, err := server.client(t).Coverage(context.Background(), seedTrack)
	if err != nil {
		t.Fatal(err)
	}
	if got.SHA256 != sampleSHA256 {
		t.Fatalf("SHA-256 = %s", got.SHA256)
	}
	if _, err := got.Grid.Elevation(seedTrack[1]); err != nil {
		t.Fatalf("decoded grid lacks a track vertex: %v", err)
	}

	request := server.request.Load()
	query := request.URL.Query()
	for key, want := range map[string]string{
		"SERVICE": "WCS", "VERSION": "2.0.1", "REQUEST": "GetCoverage",
		"COVERAGEID": "Elevacion4258_25", "FORMAT": "application/asc",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if request.URL.Path != servicePath || request.Header.Get("User-Agent") != "saefora" {
		t.Fatalf("request = %s, User-Agent %q", request.URL, request.Header.Get("User-Agent"))
	}
	subsets := query["SUBSET"]
	if len(subsets) != 2 {
		t.Fatalf("SUBSET = %v", subsets)
	}
	assertSubset(t, subsets[0], "Lat", 42.469, 42.491)
	assertSubset(t, subsets[1], "Long", -8.771, -8.744)
}

var subsetPattern = regexp.MustCompile(`^(\w+)\(([-0-9.]+),([-0-9.]+)\)$`)

func assertSubset(t *testing.T, subset, axis string, low, high float64) {
	t.Helper()
	match := subsetPattern.FindStringSubmatch(subset)
	if match == nil || match[1] != axis {
		t.Fatalf("subset %q, want axis %s", subset, axis)
	}
	gotLow, _ := strconv.ParseFloat(match[2], 64)
	gotHigh, _ := strconv.ParseFloat(match[3], 64)
	if math.Abs(gotLow-low) > 1e-9 || math.Abs(gotHigh-high) > 1e-9 {
		t.Fatalf("subset %q, want %s(%g,%g)", subset, axis, low, high)
	}
}

func TestClientClassifiesResponses(t *testing.T) {
	asc := sample(t)
	for _, tc := range []struct {
		name     string
		replies  []reply
		want     error
		attempts int32
	}{
		{"server error then coverage", []reply{{status: http.StatusBadGateway}, {status: http.StatusTooManyRequests}, asc}, nil, 3},
		{"dropped connection then coverage", []reply{{drop: true}, asc}, nil, 2},
		{"truncated body then coverage", []reply{{status: http.StatusOK, contentType: sampleType, body: asc.body[:64], truncate: true}, asc}, nil, 2},
		{"persistent server error", []reply{{status: http.StatusInternalServerError}}, ErrUnavailable, 3},
		{"client error", []reply{{status: http.StatusBadRequest}}, ErrUnavailable, 1},
		{"redirect", []reply{{status: http.StatusFound, location: "/elsewhere"}, asc}, ErrUnavailable, 1},
		{"missing coverage", []reply{{status: http.StatusNotFound}}, ErrUnavailable, 1},
		{"service exception", []reply{{status: http.StatusOK, contentType: "application/xml", body: []byte("<ExceptionReport/>")}}, derive.ErrElevationUnavailable, 1},
		{"oversized body", []reply{{status: http.StatusOK, contentType: "application/asc", body: make([]byte, maximumCoverageBytes+1)}}, ErrUnavailable, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newWCSServer(t, tc.replies...)
			_, err := server.client(t).Coverage(context.Background(), seedTrack)
			if !errors.Is(err, tc.want) || (tc.want == nil) != (err == nil) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if got := server.attempts.Load(); got != tc.attempts {
				t.Fatalf("attempts = %d, want %d", got, tc.attempts)
			}
		})
	}
}

func TestClientReturnsTheCallersCancellation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		delays []time.Duration
		reply  func(*http.Request) (*http.Response, error)
	}{
		// The cancellation arrives while waiting to retry a server error.
		{"while waiting", []time.Duration{time.Hour}, http.DefaultTransport.RoundTrip},
		// The cancellation fails the final attempt itself.
		{"during the last attempt", nil, func(*http.Request) (*http.Response, error) { return nil, errors.New("connection reset") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			server := newWCSServer(t, reply{status: http.StatusServiceUnavailable})
			client := server.client(t)
			client.retryDelays = tc.delays
			client.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				defer cancel()
				return tc.reply(r)
			})
			if _, err := client.Coverage(ctx, seedTrack); !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want the caller's cancellation", err)
			}
		})
	}
}

func TestClientRejectsInvalidRequests(t *testing.T) {
	for _, endpoint := range []string{
		"http://servicios.idee.es" + servicePath,
		"https://servicios.idee.es/wcs-inspire/mdt2",
		"https://servicios.idee.es" + servicePath + "?SERVICE=WCS",
		"https://servicios.idee.es" + servicePath + "?",
		"https://servicios.idee.es" + servicePath + "#coverage",
		"https://user@servicios.idee.es" + servicePath,
		"https://" + servicePath,
	} {
		if _, err := NewClient(endpoint, nil); !errors.Is(err, ErrInvalidEndpoint) {
			t.Errorf("NewClient(%q) error = %v", endpoint, err)
		}
	}
	for _, endpoint := range []string{OfficialEndpoint, "http://localhost:8080" + servicePath} {
		if _, err := NewClient(endpoint, nil); err != nil {
			t.Fatalf("NewClient(%q): %v", endpoint, err)
		}
	}
	server := newWCSServer(t, sample(t))
	for _, track := range [][]routecatalog.Coordinate{
		nil,
		{{Latitude: math.NaN(), Longitude: -8.7}},
		{{Latitude: 42.5, Longitude: 181}},
	} {
		if _, err := server.client(t).Coverage(context.Background(), track); !errors.Is(err, ErrInvalidTrack) {
			t.Errorf("track %v: error = %v", track, err)
		}
	}
	if got := server.attempts.Load(); got != 0 {
		t.Fatalf("attempts = %d, want none for invalid tracks", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
