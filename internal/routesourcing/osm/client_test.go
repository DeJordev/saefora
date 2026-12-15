package osm

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// apiServer answers each attempt with the next reply; the last one repeats.
type apiServer struct {
	*httptest.Server
	attempts atomic.Int32
	request  atomic.Pointer[http.Request]
}

type reply struct {
	status   int
	body     []byte
	location string
	drop     bool // close the connection without a response
	truncate bool // declare one byte more than the body sends
}

func newAPIServer(t *testing.T, replies ...reply) *apiServer {
	t.Helper()
	s := &apiServer{}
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

func (s *apiServer) client(t *testing.T) *Client {
	t.Helper()
	client, err := NewClient(s.URL+"/api/0.6", nil)
	if err != nil {
		t.Fatal(err)
	}
	client.retryDelays = []time.Duration{0, 0}
	return client
}

func TestClientFetchesOneFullRelation(t *testing.T) {
	sample, err := os.ReadFile("testdata/relation-5434597-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	server := newAPIServer(t, reply{status: http.StatusOK, body: sample})

	got, err := server.client(t).Relation(context.Background(), 5434597)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, sample) {
		t.Fatal("body differs from the served relation")
	}
	request := server.request.Load()
	if request.Method != http.MethodGet || request.URL.Path != "/api/0.6/relation/5434597/full" || request.URL.RawQuery != "" {
		t.Fatalf("request = %s %s", request.Method, request.URL)
	}
	if request.Header.Get("User-Agent") != "saefora/1.0 (+https://github.com/DeJordev/saefora)" {
		t.Fatalf("User-Agent = %q", request.Header.Get("User-Agent"))
	}
	if _, err := Normalize(got, 5434597); err != nil {
		t.Fatalf("fetched relation does not normalize: %v", err)
	}
}

func TestClientClassifiesResponses(t *testing.T) {
	ok := reply{status: http.StatusOK, body: []byte("<osm/>")}
	for _, tc := range []struct {
		name     string
		replies  []reply
		want     error
		attempts int32
	}{
		{"deleted relation", []reply{{status: http.StatusGone}}, ErrRelationGone, 1},
		{"unknown relation", []reply{{status: http.StatusNotFound}}, ErrRelationNotFound, 1},
		{"client error", []reply{{status: http.StatusBadRequest}}, ErrUnavailable, 1},
		{"redirect", []reply{{status: http.StatusFound, location: "/elsewhere"}, ok}, ErrUnavailable, 1},
		{"server error then success", []reply{{status: http.StatusServiceUnavailable}, {status: http.StatusBadGateway}, ok}, nil, 3},
		{"dropped connection then success", []reply{{drop: true}, ok}, nil, 2},
		{"truncated body then success", []reply{{status: http.StatusOK, body: []byte("<osm"), truncate: true}, ok}, nil, 2},
		{"persistent rate limit", []reply{{status: http.StatusTooManyRequests}}, ErrUnavailable, 3},
		{"persistent server error", []reply{{status: http.StatusInternalServerError}}, ErrUnavailable, 3},
		{"oversized body", []reply{{status: http.StatusOK, body: bytes.Repeat([]byte("x"), maximumRelationBytes+1)}}, ErrUnavailable, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newAPIServer(t, tc.replies...)
			_, err := server.client(t).Relation(context.Background(), 1)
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
			server := newAPIServer(t, reply{status: http.StatusServiceUnavailable})
			client := server.client(t)
			client.retryDelays = tc.delays
			client.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				defer cancel()
				return tc.reply(r)
			})
			if _, err := client.Relation(ctx, 1); !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want the caller's cancellation", err)
			}
		})
	}
}

func TestClientRejectsInvalidRequests(t *testing.T) {
	for _, endpoint := range []string{
		"http://api.openstreetmap.org/api/0.6",
		"https://api.openstreetmap.org/api/0.5",
		"https://api.openstreetmap.org/api/0.6?x=1",
		"https://user@api.openstreetmap.org/api/0.6",
		"api.openstreetmap.org/api/0.6",
		"https:///api/0.6",
		"https://api.openstreetmap.org/api/0.6#relation",
		"https://api.openstreetmap.org/api/0.6?",
	} {
		if _, err := NewClient(endpoint, nil); !errors.Is(err, ErrInvalidEndpoint) {
			t.Errorf("NewClient(%q) error = %v", endpoint, err)
		}
	}
	for _, endpoint := range []string{OfficialAPIEndpoint, "http://localhost:8080/api/0.6"} {
		if _, err := NewClient(endpoint, nil); err != nil {
			t.Fatalf("NewClient(%q): %v", endpoint, err)
		}
	}
	server := newAPIServer(t, reply{status: http.StatusOK})
	if _, err := server.client(t).Relation(context.Background(), 0); !errors.Is(err, ErrInvalidRelationID) || server.attempts.Load() != 0 {
		t.Fatalf("error = %v after %d attempts, want ErrInvalidRelationID without a request", err, server.attempts.Load())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
