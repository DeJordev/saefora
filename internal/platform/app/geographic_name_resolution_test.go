package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/DeJordev/saefora/internal/generated/spec"
)

const (
	notFoundBody = `{"code":"result_unavailable"}`
	sourceDown   = `{"code":"source_unavailable"}`

	resolvedPopulation = `{"coordinate":{"latitude":42.24463995634654,"longitude":-7.714752575501429},"id":"1200004099",` +
		`"kind":{"code":"population"},"municipality":"Baños de Molgas","name":"San Martiño","province":"Ourense","source":"cartociudad_population"}`
	// resolvedItem carries only the official item: the municipality its search
	// candidate showed is not recovered.
	resolvedItem = `{"coordinate":{"latitude":42.8897094420001,"longitude":-9.11730965099991},"id":"55117",` +
		`"kind":{"code":"ngbe","ngbeCode":"4.1.1"},"name":"Monte do Pindo","source":"ngbe"}`
)

// upstreamReply is one answer of a name source; a non-nil err fails the request.
type upstreamReply struct {
	status int
	body   string
	err    error
}

// namesUpstream answers every request through respond, without any network,
// and records what reached it.
type namesUpstream struct {
	respond  func(*http.Request) upstreamReply
	mu       sync.Mutex
	requests []*http.Request
}

func (u *namesUpstream) RoundTrip(request *http.Request) (*http.Response, error) {
	u.mu.Lock()
	u.requests = append(u.requests, request)
	u.mu.Unlock()
	reply := u.respond(request)
	if reply.err != nil {
		return nil, reply.err
	}
	return &http.Response{StatusCode: reply.status, Header: http.Header{}, Request: request,
		Body: io.NopCloser(strings.NewReader(reply.body))}, nil
}

func (u *namesUpstream) CloseIdleConnections() {}

func (u *namesUpstream) recorded() []*http.Request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]*http.Request(nil), u.requests...)
}

// routed answers by operation: candidates, population find or NGBE item.
func routed(candidates, find, item upstreamReply) func(*http.Request) upstreamReply {
	return func(request *http.Request) upstreamReply {
		switch {
		case strings.Contains(request.URL.Path, "/find"):
			return find
		case strings.Contains(request.URL.Path, "/items/"):
			return item
		}
		return candidates
	}
}

// healthySources answers every operation with its usable fixture.
func healthySources() func(*http.Request) upstreamReply {
	return routed(upstreamReply{status: http.StatusOK, body: providerCandidatesReply},
		upstreamReply{status: http.StatusOK, body: providerPopulationReply},
		upstreamReply{status: http.StatusOK, body: providerItemReply})
}

// namesProcess is the production assembly over a fixture transport, a weather
// provider that fails every request it counts, and a database address that
// counts each connection and then drops it.
type namesProcess struct {
	handler             http.Handler
	logs                *bytes.Buffer
	forecastCalls       func() int64
	databaseConnections *atomic.Int64
}

func startNamesProcess(t *testing.T, transport geographicNameTransport) namesProcess {
	t.Helper()
	logs := captureAllLogs(t)
	databaseURL, connections := countingDatabaseAddress(t)
	forecast, _, forecastCalls := unusedForecast(t)
	deps, err := openPostgresWithProviders(context.Background(), databaseURL, 1, forecast, fixtureNames(transport))
	if err != nil {
		t.Fatalf("open dependencies: %v", err)
	}
	t.Cleanup(deps.Close)
	server, err := newAPIServer(assemblyConfig(), deps, slog.Default())
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}
	return namesProcess{handler: server.Handler, logs: logs, forecastCalls: forecastCalls, databaseConnections: connections}
}

// countingDatabaseAddress listens on loopback until the test ends, so an
// attempt to reach the database is observed instead of only failing.
func countingDatabaseAddress(t *testing.T) (string, *atomic.Int64) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	connections := &atomic.Int64{}
	var accepting sync.WaitGroup
	accepting.Go(func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			connection.Close()
		}
	})
	t.Cleanup(func() {
		listener.Close()
		accepting.Wait()
	})
	return "postgres://saefora:development-only@" + listener.Addr().String() + "/saefora?sslmode=disable", connections
}

// assertOnlyNameEffects requires that nothing reached the weather provider or
// the database, where forecast, cache and archive work would have to go.
func (p namesProcess) assertOnlyNameEffects(t *testing.T) {
	t.Helper()
	if got := p.forecastCalls(); got != 0 {
		t.Errorf("name operations issued %d forecast requests, want none", got)
	}
	if got := p.databaseConnections.Load(); got != 0 {
		t.Errorf("name operations opened %d database connections, want none", got)
	}
}

// assertAnswer requires the exact body, no-store and agreement with the
// published contract.
func assertAnswer(t *testing.T, path string, recorder *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if got := strings.TrimSpace(recorder.Body.String()); recorder.Code != status || got != body {
		t.Fatalf("got %d %s, want %d %s", recorder.Code, got, status, body)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	assertContractual(t, path, recorder)
}

func assertContractual(t *testing.T, path string, recorder *httptest.ResponseRecorder) {
	t.Helper()
	document, err := spec.GetSpec()
	if err != nil {
		t.Fatalf("load the embedded specification: %v", err)
	}
	router, err := legacy.NewRouter(document)
	if err != nil {
		t.Fatalf("build the contract router: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, path, nil)
	route, params, err := router.FindRoute(request)
	if err != nil {
		t.Fatalf("resolve %s against the contract: %v", path, err)
	}
	err = openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: request, PathParams: params, Route: route},
		Status:                 recorder.Code,
		Header:                 recorder.Header(),
		Body:                   io.NopCloser(bytes.NewReader(recorder.Body.Bytes())),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	})
	if err != nil {
		t.Fatalf("response breaks the contract: %v\n%s", err, recorder.Body)
	}
}

// searchedSelections returns the source and id of each search result, as a
// client would resend them.
func searchedSelections(t *testing.T, body []byte) []string {
	t.Helper()
	type selection struct {
		Source string `json:"source"`
		ID     string `json:"id"`
	}
	var answer struct {
		Results []selection `json:"results"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	selections := []string{}
	for _, result := range answer.Results {
		encoded, err := json.Marshal(selection{Source: result.Source, ID: result.ID})
		if err != nil {
			t.Fatalf("encode selection: %v", err)
		}
		selections = append(selections, string(encoded))
	}
	return selections
}

// A search through the real clients offers one population and one NGBE name,
// and resending each exactly as offered resolves it with one source request.
func TestProductionAssemblySearchesThenResolvesTheSelectedNames(t *testing.T) {
	const candidates = `[{"id":"1200004099","type":"poblacion","poblacion":"San Martiño","muni":"Baños de Molgas","province":"Ourense","lat":0,"lng":0},` +
		`{"id":"ngbe_55117","type":"ngbe","muni":"Carnota","province":"A Coruña","lat":42.8897094420001,"lng":-9.11730965099991}]`
	upstream := &namesUpstream{}
	answer := healthySources()
	upstream.respond = func(request *http.Request) upstreamReply {
		if request.URL.Query().Get("provincia_filter") == "A Coruña" {
			return upstreamReply{status: http.StatusOK, body: candidates}
		}
		return answer(request)
	}
	process := startNamesProcess(t, upstream)

	found := postSearchBody(process.handler, geographicNameSearchesPath, nameSearchBody)
	if found.Code != http.StatusOK {
		t.Fatalf("search = %d %s, want 200", found.Code, found.Body)
	}
	assertContractual(t, geographicNameSearchesPath, found)
	selections := searchedSelections(t, found.Body.Bytes())

	want := map[string]string{populationSelected: resolvedPopulation, itemSelected: resolvedItem}
	if len(selections) != len(want) {
		t.Fatalf("search offered %v, want one population and one NGBE name", selections)
	}
	for _, selection := range selections {
		expected, ok := want[selection]
		if !ok {
			t.Fatalf("unexpected or repeated selection: %s", selection)
		}
		delete(want, selection)
		before := len(upstream.recorded())
		recorder := postSearchBody(process.handler, geographicNameResolutionsPath, selection)
		assertAnswer(t, geographicNameResolutionsPath, recorder, http.StatusOK, expected)
		if got := len(upstream.recorded()) - before; got != 1 {
			t.Fatalf("resolving %s issued %d source requests, want one", selection, got)
		}
	}
	process.assertOnlyNameEffects(t)
}

func itemReply(code, name, coordinates string) upstreamReply {
	return upstreamReply{status: http.StatusOK, body: `{"type":"Feature","properties":{"codigo_ngbe":"` + code + `","etiqueta":"` + name +
		`"},"id":"55117","geometry":{"type":"Point","coordinates":` + coordinates + `}}`}
}

func populationReply(id, lat, lng string) upstreamReply {
	return upstreamReply{status: http.StatusOK, body: `{"id":"` + id + `","type":"poblacion","poblacion":"San Martiño","lat":` + lat + `,"lng":` + lng + `}`}
}

// Every outcome reaches the caller through the real clients. Each case issues
// one source request and is decided without any geographic or weather check.
func TestProductionResolutionAnswersEachOutcome(t *testing.T) {
	const exteriorItem = `{"coordinate":{"latitude":38.7,"longitude":-9.1},"id":"55117","kind":{"code":"ngbe","ngbeCode":"4.1.1"},"name":"Monte","source":"ngbe"}`
	const greenwichItem = `{"coordinate":{"latitude":42.5,"longitude":0},"id":"55117","kind":{"code":"ngbe","ngbeCode":"4.1.1"},"name":"Monte","source":"ngbe"}`
	const exteriorPopulation = `{"coordinate":{"latitude":43.36,"longitude":-5.85},"id":"1200004099","kind":{"code":"population"},` +
		`"name":"San Martiño","source":"cartociudad_population"}`

	cases := []struct {
		name, selection string
		reply           upstreamReply
		status          int
		body            string
	}{
		{"exterior item", itemSelected, itemReply("4.1.1", "Monte", "[-9.1,38.7]"), http.StatusOK, exteriorItem},
		{"exterior population", populationSelected, populationReply(providerPopulationID, "43.36", "-5.85"), http.StatusOK, exteriorPopulation},
		{"zero in one axis", itemSelected, itemReply("4.1.1", "Monte", "[0,42.5]"), http.StatusOK, greenwichItem},
		{"excluded class", itemSelected, itemReply("3.1.1", "Monte", "[-9.1,42.8]"), http.StatusNotFound, notFoundBody},
		{"unknown class", itemSelected, itemReply("9.9.9", "Monte", "[-9.1,42.8]"), http.StatusNotFound, notFoundBody},
		{"missing item", itemSelected, upstreamReply{status: http.StatusNotFound, body: `{}`}, http.StatusNotFound, notFoundBody},
		{"missing population", populationSelected, upstreamReply{status: http.StatusNoContent}, http.StatusNotFound, notFoundBody},
		{"other population", populationSelected, populationReply("1200004098", "42.2", "-7.7"), http.StatusNotFound, notFoundBody},
		{"other item", itemSelected, upstreamReply{status: http.StatusOK, body: strings.Replace(providerItemReply, `"id":"55117"`, `"id":"55118"`, 1)},
			http.StatusNotFound, notFoundBody},
		{"nameless item", itemSelected, itemReply("4.1.1", " ", "[-9.1,42.8]"), http.StatusNotFound, notFoundBody},
		{"placeholder item point", itemSelected, itemReply("4.1.1", "Monte", "[0,0]"), http.StatusNotFound, notFoundBody},
		{"placeholder population point", populationSelected, populationReply(providerPopulationID, "0", "0"), http.StatusNotFound, notFoundBody},
		{"item source failure", itemSelected, upstreamReply{status: http.StatusBadGateway, body: `bad`}, http.StatusServiceUnavailable, sourceDown},
		{"population source failure", populationSelected, upstreamReply{status: http.StatusBadGateway, body: `bad`}, http.StatusServiceUnavailable, sourceDown},
		{"malformed item", itemSelected, upstreamReply{status: http.StatusOK, body: `{"id":`}, http.StatusServiceUnavailable, sourceDown},
		{"unreachable source", populationSelected, upstreamReply{err: io.ErrUnexpectedEOF}, http.StatusServiceUnavailable, sourceDown},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			upstream := &namesUpstream{respond: routed(upstreamReply{}, test.reply, test.reply)}
			process := startNamesProcess(t, upstream)

			recorder := postSearchBody(process.handler, geographicNameResolutionsPath, test.selection)

			assertAnswer(t, geographicNameResolutionsPath, recorder, test.status, test.body)
			if got := len(upstream.recorded()); got != 1 {
				t.Fatalf("source requests = %d, want one", got)
			}
			process.assertOnlyNameEffects(t)
		})
	}
}

// lateness is how long after a request's context ends lateReply still answers,
// so that every enclosing deadline has also passed on the fake clock.
const lateness = time.Millisecond

// lateReply answers successfully only after the request's context has ended,
// the worst timing for an ended caller or budget.
func lateReply(request *http.Request) upstreamReply {
	<-request.Context().Done()
	time.Sleep(lateness)
	return healthySources()(request)
}

func cancelledSoon(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	time.AfterFunc(20*time.Millisecond, cancel)
	return ctx, cancel
}

func expiringSoon(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 20*time.Millisecond)
}

// A late success never reaches an ended caller, whichever operation it serves:
// a caller that left gets no write and one whose deadline passed the generic
// 500. A resolution's own budget is different: the caller is told the source
// is unavailable, and only when the three seconds have passed.
func TestProductionNameOperationsHandNoLateAnswer(t *testing.T) {
	const genericFailure = `{"status":"error"}`
	cases := []struct {
		name, path, body string
		end              func(context.Context) (context.Context, context.CancelFunc)
		status           int
		want             string
		wantElapsed      time.Duration
	}{
		{name: "population, caller left", path: geographicNameResolutionsPath, body: populationSelected, end: cancelledSoon},
		{name: "item, caller left", path: geographicNameResolutionsPath, body: itemSelected, end: cancelledSoon},
		{name: "search, caller left", path: geographicNameSearchesPath, body: nameSearchBody, end: cancelledSoon},
		{name: "population, caller deadline", path: geographicNameResolutionsPath, body: populationSelected, end: expiringSoon,
			status: http.StatusInternalServerError, want: genericFailure},
		{name: "item, caller deadline", path: geographicNameResolutionsPath, body: itemSelected, end: expiringSoon,
			status: http.StatusInternalServerError, want: genericFailure},
		{name: "search, caller deadline", path: geographicNameSearchesPath, body: nameSearchBody, end: expiringSoon,
			status: http.StatusInternalServerError, want: genericFailure},
		{name: "population, own budget", path: geographicNameResolutionsPath, body: populationSelected,
			status: http.StatusServiceUnavailable, want: sourceDown, wantElapsed: 3*time.Second + lateness},
		{name: "item, own budget", path: geographicNameResolutionsPath, body: itemSelected,
			status: http.StatusServiceUnavailable, want: sourceDown, wantElapsed: 3*time.Second + lateness},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			upstream := &namesUpstream{respond: lateReply}
			process := startNamesProcess(t, upstream)

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.Background(), func() {}
				if test.end != nil {
					ctx, cancel = test.end(ctx)
				}
				defer cancel()
				request := httptest.NewRequestWithContext(ctx, http.MethodPost, test.path, strings.NewReader(test.body))
				request.Header.Set("Content-Type", "application/json")
				recorder := &searchWriteRecorder{ResponseRecorder: httptest.NewRecorder()}
				started := time.Now()

				process.handler.ServeHTTP(recorder, request)

				if test.want == "" {
					if recorder.touched {
						t.Fatal("a caller that left received a response write")
					}
				} else {
					assertAnswer(t, test.path, recorder.ResponseRecorder, test.status, test.want)
				}
				if test.wantElapsed != 0 && time.Since(started) != test.wantElapsed {
					t.Fatalf("answered after %v, want %v", time.Since(started), test.wantElapsed)
				}
			})
			if len(upstream.recorded()) == 0 {
				t.Fatal("the operation ended before reaching its source")
			}
			process.assertOnlyNameEffects(t)
		})
	}
}
