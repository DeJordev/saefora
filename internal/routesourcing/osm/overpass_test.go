package osm

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func (s *apiServer) overpass(t *testing.T) *OverpassClient {
	t.Helper()
	client, err := NewOverpassClient(s.URL+"/api/interpreter", nil)
	if err != nil {
		t.Fatal(err)
	}
	client.retryDelays = []time.Duration{0, 0}
	return client
}

func TestOverpassPostsThePinnedQuery(t *testing.T) {
	body := inventoryDocument(freshBase, "", areaElement, countThree)
	var form url.Values
	server := newAPIServer(t, reply{status: http.StatusOK, body: body})
	server.Config.Handler = captureForm(server.Config.Handler, &form)

	got, err := server.overpass(t).Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatal("body differs from the served inventory")
	}
	request := server.request.Load()
	if request.Method != http.MethodPost || request.URL.Path != "/api/interpreter" || request.URL.RawQuery != "" {
		t.Fatalf("request = %s %s", request.Method, request.URL)
	}
	if request.Header.Get("User-Agent") != "saefora/1.0 (+https://github.com/DeJordev/saefora)" ||
		request.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Fatalf("headers = %v", request.Header)
	}
	if form.Get("data") != GaliciaInventoryQuery || len(form) != 1 {
		t.Fatalf("form = %v, want only the pinned query", form)
	}
}

// captureForm records the form of the last request before next answers it.
func captureForm(next http.Handler, form *url.Values) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*form, _ = url.ParseQuery(string(raw))
		r.Body = io.NopCloser(bytes.NewReader(raw))
		next.ServeHTTP(w, r)
	})
}

func TestOverpassClassifiesResponses(t *testing.T) {
	ok := reply{status: http.StatusOK, body: []byte("{}")}
	for _, tc := range []struct {
		name     string
		replies  []reply
		want     error
		attempts int32
	}{
		{"bad request", []reply{{status: http.StatusBadRequest}}, ErrInventoryUnavailable, 1},
		{"not found", []reply{{status: http.StatusNotFound}}, ErrInventoryUnavailable, 1},
		{"redirect", []reply{{status: http.StatusFound, location: "/elsewhere"}, ok}, ErrInventoryUnavailable, 1},
		{"rate limit then success", []reply{{status: http.StatusTooManyRequests}, ok}, nil, 2},
		{"gateway timeout then success", []reply{{status: http.StatusGatewayTimeout}, ok}, nil, 2},
		{"persistent rate limit", []reply{{status: http.StatusTooManyRequests}}, ErrInventoryUnavailable, 3},
		{"oversized body", []reply{{status: http.StatusOK, body: bytes.Repeat([]byte("x"), maximumInventoryBytes+1)}}, ErrInventoryUnavailable, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newAPIServer(t, tc.replies...)
			_, err := server.overpass(t).Inventory(context.Background())
			if !errors.Is(err, tc.want) || (tc.want == nil) != (err == nil) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if got := server.attempts.Load(); got != tc.attempts {
				t.Fatalf("attempts = %d, want %d", got, tc.attempts)
			}
		})
	}
}

func TestOverpassRejectsInvalidEndpoints(t *testing.T) {
	for _, endpoint := range []string{
		"http://overpass-api.de/api/interpreter",
		"https://overpass-api.de/api/0.6",
		"https://overpass-api.de/api/interpreter?data=x",
		"https://user@overpass-api.de/api/interpreter",
	} {
		if _, err := NewOverpassClient(endpoint, nil); !errors.Is(err, ErrInvalidEndpoint) {
			t.Errorf("NewOverpassClient(%q) error = %v", endpoint, err)
		}
	}
	for _, endpoint := range []string{OfficialOverpassEndpoint, "http://127.0.0.1:8080/api/interpreter"} {
		if _, err := NewOverpassClient(endpoint, nil); err != nil {
			t.Fatalf("NewOverpassClient(%q): %v", endpoint, err)
		}
	}
}

func TestClientFetchesTheCurrentRelation(t *testing.T) {
	server := newAPIServer(t, reply{status: http.StatusOK, body: []byte("<osm/>")})
	if _, err := server.client(t).Current(context.Background(), 42); err != nil {
		t.Fatal(err)
	}
	if request := server.request.Load(); request.Method != http.MethodGet || request.URL.Path != "/api/0.6/relation/42" {
		t.Fatalf("request = %s %s", request.Method, request.URL)
	}
	gone := newAPIServer(t, reply{status: http.StatusGone})
	if _, err := gone.client(t).Current(context.Background(), 42); !errors.Is(err, ErrRelationGone) {
		t.Fatalf("error = %v, want ErrRelationGone", err)
	}
}
