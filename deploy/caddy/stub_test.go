package caddy_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// checkAnswer is how the stubbed Go availability check answers for one route.
type checkAnswer int

const (
	answerAvailable checkAnswer = iota
	answerUnavailable
	answerFailure
	answerWithoutToken
	answerInvalidToken
	answerHang
)

// checkRoute configures the stub's answer and token for one route id.
type checkRoute struct {
	answer checkAnswer
	token  string
}

// checkCall is one request the stub received from Caddy.
type checkCall struct {
	route          string
	method         string
	forwardedURI   string
	forwardedVerb  string
	clientTokenSet bool
}

// checkStub stands in for the Go availability check. Caddy calls it from its
// own goroutines while the test reads the recorded calls, so access is locked.
type checkStub struct {
	routes map[string]checkRoute

	mu    sync.Mutex
	calls []checkCall
}

func (s *checkStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := r.URL.Query().Get("route")
	s.record(checkCall{
		route:          route,
		method:         r.Method,
		forwardedURI:   r.Header.Get("X-Forwarded-Uri"),
		forwardedVerb:  r.Header.Get("X-Forwarded-Method"),
		clientTokenSet: r.Header.Get("X-Saefora-Publication-Token") != "",
	})

	if r.URL.Path != "/internal/route-availability" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	configured, ok := s.routes[route]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	switch configured.answer {
	case answerAvailable:
		w.Header().Set("X-Saefora-Publication-Token", configured.token)
		w.WriteHeader(http.StatusNoContent)
	case answerUnavailable:
		w.WriteHeader(http.StatusNotFound)
	case answerFailure:
		w.WriteHeader(http.StatusServiceUnavailable)
	case answerWithoutToken:
		w.WriteHeader(http.StatusNoContent)
	case answerInvalidToken:
		w.Header().Set("X-Saefora-Publication-Token", "../"+configured.token)
		w.WriteHeader(http.StatusNoContent)
	case answerHang:
		<-r.Context().Done()
	}
}

func (s *checkStub) record(call checkCall) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, call)
}

// takeCalls returns and forgets the calls received so far, so each case sees
// only the checks its own request caused.
func (s *checkStub) takeCalls() []checkCall {
	s.mu.Lock()
	defer s.mu.Unlock()

	calls := s.calls
	s.calls = nil

	return calls
}

// startStub serves the check on a loopback port for the duration of the test.
func startStub(t *testing.T, routes map[string]checkRoute) (*checkStub, string) {
	t.Helper()

	stub := &checkStub{routes: routes}
	server := httptest.NewServer(stub)
	t.Cleanup(server.Close)

	return stub, strings.TrimPrefix(server.URL, "http://")
}
