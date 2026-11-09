package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience/cartociudad"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbe"
)

const privateItemSelected = `{"source":"ngbe","id":"` + sentinelItemID + `"}`

// hostileBody repeats every private value, as a misbehaving source might.
const hostileBody = "GET " + sentinelHostileURL + " " + sentinelName + " " + sentinelItemID + " " + sentinelLatitude

// No reply of a source and no refused request leaves a private value in an
// answer or a log, through the real clients and the production logger.
func TestProductionNameOperationsKeepPrivateValuesOut(t *testing.T) {
	const invalid = `{"code":"invalid_request"}`
	searchText := `{"text":"` + sentinelName + `"}`
	hostileFailure := upstreamReply{status: http.StatusBadGateway, body: hostileBody}
	hostileDocument := upstreamReply{status: http.StatusOK, body: hostileBody}
	hostileError := upstreamReply{err: hostileCause}
	excludedItem := upstreamReply{status: http.StatusOK, body: `{"type":"Feature","properties":{"codigo_ngbe":"3.1.1","etiqueta":"` + sentinelName +
		`"},"id":"` + sentinelItemID + `","geometry":{"type":"Point","coordinates":[-9.1,` + sentinelLatitude + `]}}`}

	cases := []struct {
		name, target, body string
		reply              upstreamReply
		status             int
		want               string
	}{
		{"search, failing source", geographicNameSearchesPath, searchText, hostileFailure, http.StatusServiceUnavailable, sourceDown},
		{"search, hostile document", geographicNameSearchesPath, searchText, hostileDocument, http.StatusServiceUnavailable, sourceDown},
		{"search, hostile error", geographicNameSearchesPath, searchText, hostileError, http.StatusServiceUnavailable, sourceDown},
		{"search, extra field", geographicNameSearchesPath, `{"text":"` + sentinelName + `","url":"` + sentinelHostileURL + `"}`,
			hostileFailure, http.StatusBadRequest, invalid},
		{"resolution, failing source", geographicNameResolutionsPath, privateItemSelected, hostileFailure, http.StatusServiceUnavailable, sourceDown},
		{"resolution, hostile document", geographicNameResolutionsPath, privateItemSelected, hostileDocument, http.StatusServiceUnavailable, sourceDown},
		{"resolution, hostile error", geographicNameResolutionsPath, privateItemSelected, hostileError, http.StatusServiceUnavailable, sourceDown},
		{"resolution, excluded class", geographicNameResolutionsPath, privateItemSelected, excludedItem, http.StatusNotFound, notFoundBody},
		{"resolution, extra field", geographicNameResolutionsPath, `{"source":"ngbe","id":"` + sentinelItemID + `","url":"` + sentinelHostileURL + `"}`,
			hostileFailure, http.StatusBadRequest, invalid},
		{"resolution, query string", geographicNameResolutionsPath + "?id=" + sentinelItemID, privateItemSelected,
			hostileFailure, http.StatusBadRequest, invalid},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			upstream := &namesUpstream{respond: routed(test.reply, test.reply, test.reply)}
			process := startNamesProcess(t, upstream)

			recorder := postSearchBody(process.handler, test.target, test.body)

			assertAnswer(t, test.target, recorder, test.status, test.want)
			assertNoPrivateValue(t, "logs", process.logs.String())
			if test.status == http.StatusBadRequest && len(upstream.recorded()) != 0 {
				t.Fatalf("a refused request reached the source: %d requests", len(upstream.recorded()))
			}
			process.assertOnlyNameEffects(t)
		})
	}
}

// A successful resolution returns its documented values and logs none of them;
// a successful search logs only its aggregate record.
func TestProductionNameOperationsLogNoSuccessfulValue(t *testing.T) {
	found := `[{"id":"ngbe_` + sentinelItemID + `","type":"ngbe","lat":` + sentinelLatitude + `,"lng":-9.1}]`
	item := upstreamReply{status: http.StatusOK, body: `{"type":"Feature","properties":{"codigo_ngbe":"4.1.1","etiqueta":"` + sentinelName +
		`"},"id":"` + sentinelItemID + `","geometry":{"type":"Point","coordinates":[-9.1,` + sentinelLatitude + `]}}`}
	process := startNamesProcess(t, &namesUpstream{respond: routed(upstreamReply{status: http.StatusOK, body: found}, item, item)})

	resolved := postSearchBody(process.handler, geographicNameResolutionsPath, privateItemSelected)
	searched := postSearchBody(process.handler, geographicNameSearchesPath, `{"text":"`+sentinelName+`"}`)

	for _, recorder := range []*httptest.ResponseRecorder{resolved, searched} {
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), sentinelName) {
			t.Fatalf("got %d %s, want 200 with the official name", recorder.Code, recorder.Body)
		}
	}
	logs := process.logs.String()
	assertNoPrivateValue(t, "logs", logs)
	if strings.Count(logs, "\n") != 1 || !strings.Contains(logs, "msg=location.search") {
		t.Fatalf("logs %q, want only the search's aggregate record", logs)
	}
}

// Only the fixed identity and format leave for the official sources, whatever
// the visitor sent: no visitor header, address or credential, and no other host.
func TestProductionNameOperationsForwardNothingOfTheVisitor(t *testing.T) {
	const visitorValue = "visitor-sentinel"
	cases := map[string]struct{ path, body string }{
		"search":     {geographicNameSearchesPath, nameSearchBody},
		"population": {geographicNameResolutionsPath, populationSelected},
		"item":       {geographicNameResolutionsPath, itemSelected},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			upstream := &namesUpstream{respond: healthySources()}
			process := startNamesProcess(t, upstream)
			request := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body))
			request.RemoteAddr = "203.0.113.7:41000"
			for _, header := range []string{"Accept", "Authorization", "Cookie", "Referer", "Origin", "User-Agent", "Accept-Language",
				"X-Forwarded-For", "X-Real-Ip", "Forwarded", "X-Api-Key"} {
				request.Header.Set(header, visitorValue)
			}
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()

			process.handler.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf("got %d %s, want 200", recorder.Code, recorder.Body)
			}
			for _, sent := range upstream.recorded() {
				assertOnlyFixedIdentity(t, sent)
				assertOfficialDestination(t, sent)
				if text := sent.URL.String(); strings.Contains(text, visitorValue) || strings.Contains(text, "203.0.113.7") {
					t.Fatalf("the visitor reached the source's URL: %s", text)
				}
			}
			if len(upstream.recorded()) == 0 {
				t.Fatal("the operation reached no source")
			}
		})
	}
}

func assertOnlyFixedIdentity(t *testing.T, sent *http.Request) {
	t.Helper()
	names := []string{}
	for name := range sent.Header {
		names = append(names, name)
	}
	slices.Sort(names)
	wantAccept := "application/json"
	if strings.HasPrefix(sent.URL.String(), ngbe.OfficialItemsEndpoint+"/") {
		wantAccept = "application/geo+json"
	}
	if !slices.Equal(names, []string{"Accept", "User-Agent"}) ||
		!slices.Equal(sent.Header.Values("User-Agent"), []string{"saefora"}) ||
		!slices.Equal(sent.Header.Values("Accept"), []string{wantAccept}) {
		t.Fatalf("source received headers %v, want Accept %q and User-Agent saefora", sent.Header, wantAccept)
	}
}

func assertOfficialDestination(t *testing.T, sent *http.Request) {
	t.Helper()
	location := sent.URL.Scheme + "://" + sent.URL.Host + sent.URL.Path
	for _, official := range []string{cartociudad.OfficialCandidatesEndpoint, cartociudad.OfficialFindEndpoint, ngbe.OfficialItemsEndpoint} {
		if strings.HasPrefix(location, official) {
			return
		}
	}
	t.Fatalf("a name request left for %s", location)
}

// roundGate holds every source request until the current round is released.
type roundGate struct {
	namesUpstream
	entered chan struct{}
	release atomic.Pointer[chan struct{}]
}

func newRoundGate() *roundGate {
	gate := &roundGate{entered: make(chan struct{}, 2*heldSourceRequests)}
	gate.respond = healthySources()
	return gate
}

func (g *roundGate) RoundTrip(request *http.Request) (*http.Response, error) {
	release := *g.release.Load()
	g.entered <- struct{}{}
	<-release
	return g.namesUpstream.RoundTrip(request)
}

// heldSourceRequests counts what a full mixed capacity of two searches and two
// resolutions issues: each search asks all four provinces.
const heldSourceRequests = 2*4 + 2

// refusedAtOnce posts in a request owned by held and fails, instead of hanging
// on the closed gate, when an operation beyond capacity is admitted.
func refusedAtOnce(t *testing.T, held *sync.WaitGroup, handler http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	answered := make(chan *httptest.ResponseRecorder, 1)
	held.Go(func() { answered <- postSearchBody(handler, path, body) })
	select {
	case recorder := <-answered:
		return recorder
	case <-time.After(2 * time.Second):
		t.Fatal("an operation beyond capacity was admitted instead of refused")
		return nil
	}
}

// saturateOnce holds a full mixed capacity, proves that a further search and a
// further resolution are refused without reaching a source, then releases it.
func saturateOnce(t *testing.T, handler http.Handler, gate *roundGate) {
	t.Helper()
	release := make(chan struct{})
	gate.release.Store(&release)
	operations := []struct{ path, body string }{
		{geographicNameSearchesPath, nameSearchBody},
		{geographicNameResolutionsPath, populationSelected},
		{geographicNameSearchesPath, nameSearchBody},
		{geographicNameResolutionsPath, itemSelected},
	}
	answers := make([]*httptest.ResponseRecorder, len(operations))
	var held sync.WaitGroup
	var releaseOnce sync.Once
	releaseAll := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(func() { releaseAll(); held.Wait() })
	for i, operation := range operations {
		held.Go(func() { answers[i] = postSearchBody(handler, operation.path, operation.body) })
	}
	for range heldSourceRequests {
		select {
		case <-gate.entered:
		case <-time.After(5 * time.Second):
			t.Fatal("the admitted operations did not reach their sources")
		}
	}

	assertBusy(t, refusedAtOnce(t, &held, handler, geographicNameSearchesPath, nameSearchBody), "fifth operation, a search")
	assertBusy(t, refusedAtOnce(t, &held, handler, geographicNameResolutionsPath, itemSelected), "fifth operation, a resolution")
	if got := len(gate.entered); got != 0 {
		t.Fatalf("refused operations issued %d source requests, want none", got)
	}

	releaseAll()
	held.Wait()
	for i, answer := range answers {
		if answer.Code != http.StatusOK {
			t.Fatalf("admitted operation %d = %d %s, want 200", i, answer.Code, answer.Body)
		}
	}
}

// Searches and resolutions compete for the same four slots through the real
// clients, and all four are free again once they settle.
func TestProductionNameOperationsSaturateTogetherAndRecover(t *testing.T) {
	gate := newRoundGate()
	process := startNamesProcess(t, gate)

	for round := range 2 {
		t.Run(fmt.Sprintf("round %d", round+1), func(t *testing.T) {
			saturateOnce(t, process.handler, gate)
		})
	}
	if got := len(gate.recorded()); got != 2*heldSourceRequests {
		t.Fatalf("sources completed %d requests, want only the admitted %d", got, 2*heldSourceRequests)
	}
	assertNoPrivateValue(t, "logs", process.logs.String())
	process.assertOnlyNameEffects(t)
}

// Names answer while weather consultation cannot: its provider fails every
// request and its database is gone. The location request is the control that
// the counters can see the path names must not take, and it leaves names intact.
func TestProductionNameOperationsAnswerWhileWeatherIsUnavailable(t *testing.T) {
	upstream := &namesUpstream{respond: healthySources()}
	process := startNamesProcess(t, upstream)
	assertNames := func(t *testing.T) {
		t.Helper()
		assertAnswer(t, geographicNameResolutionsPath, postSearchBody(process.handler, geographicNameResolutionsPath, itemSelected), http.StatusOK, resolvedItem)
		assertAnswer(t, geographicNameSearchesPath, postSearchBody(process.handler, geographicNameSearchesPath, nameSearchBody),
			http.StatusOK, `{"mayBeIncomplete":false,"results":[]}`)
	}

	assertNames(t)
	process.assertOnlyNameEffects(t)

	location := postLocation(process.handler)
	if location.Code != http.StatusServiceUnavailable || locationErrorCode(t, location.Body.Bytes()) != "eligibility_unavailable" {
		t.Fatalf("location evaluation = %d %s, want 503 eligibility_unavailable", location.Code, location.Body)
	}
	if process.databaseConnections.Load() == 0 {
		t.Fatal("the database counter did not observe the location evaluation")
	}

	assertNames(t)
	if got := process.forecastCalls(); got != 0 {
		t.Fatalf("issued %d forecast requests, want none", got)
	}
}
