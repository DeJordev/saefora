package app

import (
	"bytes"
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/search"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// Private values a hostile source may return, which no log or failure may
// carry. sentinelName is the submitted text.
const (
	sentinelItemID     = "987654321"
	sentinelLatitude   = "42.7654321"
	sentinelHostileURL = "https://hostile.test/leak"
)

// hostileCause echoes every private value, as a misbehaving provider might.
var hostileCause = errors.New("GET " + sentinelHostileURL + "?q=" + sentinelName + " item " + sentinelItemID + " at " + sentinelLatitude)

var privateValues = []string{sentinelName, sentinelItemID, sentinelLatitude, sentinelHostileURL}

// captureAllLogs collects the transport and adapter loggers and the
// process-global default loggers, which no search may reach either. The
// defaults are global, so callers must not run in parallel.
func captureAllLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	previousSlog, previousOutput := slog.Default(), log.Writer()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(&buffer)
	t.Cleanup(func() {
		slog.SetDefault(previousSlog)
		log.SetOutput(previousOutput)
	})
	return &buffer
}

func assertNoPrivateValue(t *testing.T, where, text string) {
	t.Helper()
	for _, value := range privateValues {
		if strings.Contains(text, value) {
			t.Fatalf("%s carries %q: %s", where, value, text)
		}
	}
}

// hostileSource answers every province with a hostile cause, or with a
// population whose label cannot be projected, and counts its requests.
type hostileSource struct {
	projectionDefect bool
	calls            atomic.Int32
}

func (s *hostileSource) Candidates(context.Context, locationexperience.SearchText, locationexperience.SearchProvince,
) (locationexperience.CandidateBatch, error) {
	s.calls.Add(1)
	if s.projectionDefect {
		return batch(locationexperience.SourceCandidate{Source: locationexperience.SourceCartoCiudadPopulation,
			ID: "150780001", Name: "San Martiño", Municipality: sentinelName + "\xff"}), nil
	}
	return batch(ngbeName(sentinelItemID, pindoPoint)), nil
}

// hostileItems fails every lookup with the hostile cause.
type hostileItems struct{}

func (hostileItems) Item(context.Context, string) (locationexperience.NGBEItem, error) {
	return locationexperience.NGBEItem{}, hostileCause
}

func postSearchBody(handler http.Handler, target, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// Invalid requests are refused before any source request, and neither they,
// a hostile source failure nor a projection defect leaves the submitted
// text or a provider value in a response or a log.
func TestComposedSearchKeepsPrivateValuesOutOfAnswersAndLogs(t *testing.T) {
	invalid := `{"code":"invalid_request"}`
	cases := []struct {
		name             string
		target, body     string
		projectionDefect bool
		wantStatus       int
		wantBody         string
		wantCalls        int32
		wantLog          string
	}{
		{name: "control character", target: geographicNameSearchesPath, body: `{"text":"` + sentinelName + `\u0007"}`,
			wantStatus: http.StatusBadRequest, wantBody: invalid},
		{name: "too long", target: geographicNameSearchesPath, body: `{"text":"` + strings.Repeat(sentinelName, 7) + `"}`,
			wantStatus: http.StatusBadRequest, wantBody: invalid},
		{name: "extra field", target: geographicNameSearchesPath,
			body:       `{"text":"` + sentinelName + `","url":"` + sentinelHostileURL + `"}`,
			wantStatus: http.StatusBadRequest, wantBody: invalid, wantLog: "contract request validation failed"},
		{name: "query string", target: geographicNameSearchesPath + "?q=" + sentinelItemID, body: `{"text":"` + sentinelName + `"}`,
			wantStatus: http.StatusBadRequest, wantBody: invalid, wantLog: "contract request validation failed"},
		{name: "hostile source failure", target: geographicNameSearchesPath, body: `{"text":"` + sentinelName + `"}`,
			wantStatus: http.StatusServiceUnavailable, wantBody: `{"code":"source_unavailable"}`, wantCalls: 4,
			wantLog: "outcome=unavailable results=0 lookups=4 lookup_failures=4 join_mismatches=0"},
		{name: "projection defect", target: geographicNameSearchesPath, body: `{"text":"` + sentinelName + `"}`,
			projectionDefect: true, wantStatus: http.StatusInternalServerError, wantBody: `{"status":"error"}`, wantCalls: 4,
			wantLog: "strict handler failure"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			logs := captureAllLogs(t)
			source := &hostileSource{projectionDefect: testCase.projectionDefect}
			recorder := postSearchBody(composedSearchServer(t, logs, source, hostileItems{}), testCase.target, testCase.body)

			if recorder.Code != testCase.wantStatus || recorder.Header().Get("Cache-Control") != "no-store" ||
				strings.TrimSpace(recorder.Body.String()) != testCase.wantBody {
				t.Fatalf("got %d %v %q, want a no-store %d %s", recorder.Code, recorder.Header(), recorder.Body.String(),
					testCase.wantStatus, testCase.wantBody)
			}
			if source.calls.Load() != testCase.wantCalls {
				t.Fatalf("source requests = %d, want %d", source.calls.Load(), testCase.wantCalls)
			}
			if !strings.Contains(logs.String(), testCase.wantLog) {
				t.Fatalf("logs %q, want %q", logs.String(), testCase.wantLog)
			}
			assertNoPrivateValue(t, "logs", logs.String())
		})
	}
}

// lateSource answers only after the caller's context has ended, with a
// result that must never escape.
type lateSource struct{ entered atomic.Int32 }

func (s *lateSource) Candidates(ctx context.Context, _ locationexperience.SearchText, _ locationexperience.SearchProvince,
) (locationexperience.CandidateBatch, error) {
	s.entered.Add(1)
	<-ctx.Done()
	return batch(locationexperience.SourceCandidate{Source: locationexperience.SourceCartoCiudadPopulation,
		ID: sentinelItemID, Name: sentinelName}), nil
}

// searchWriteRecorder detects even a header-only response to a cancelled caller.
type searchWriteRecorder struct {
	*httptest.ResponseRecorder
	touched bool
}

func (r *searchWriteRecorder) Header() http.Header {
	r.touched = true
	return r.ResponseRecorder.Header()
}

func (r *searchWriteRecorder) WriteHeader(status int) {
	r.touched = true
	r.ResponseRecorder.WriteHeader(status)
}

func (r *searchWriteRecorder) Write(body []byte) (int, error) {
	r.touched = true
	return r.ResponseRecorder.Write(body)
}

// A caller that leaves receives no write and no log; one whose deadline
// passes receives the generic 500. Fake time advances only after the source
// workers block, so both cases exercise work started before the caller ends.
func TestComposedSearchHandsNoLateAnswerToAnEndedCaller(t *testing.T) {
	cases := []struct {
		name     string
		end      func(context.Context) (context.Context, context.CancelFunc)
		wantBody string
		wantLog  string
	}{
		{name: "cancelled", end: func(ctx context.Context) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(ctx)
			time.AfterFunc(20*time.Millisecond, cancel)
			return ctx, cancel
		}},
		{name: "deadline", end: func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, 20*time.Millisecond)
		}, wantBody: `{"status":"error"}`, wantLog: "strict handler failure"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				logs := captureAllLogs(t)
				source := &lateSource{}
				handler := composedSearchServer(t, logs, source, itemSource{})
				ctx, cancel := testCase.end(context.Background())
				defer cancel()
				request := httptest.NewRequestWithContext(ctx, http.MethodPost, geographicNameSearchesPath,
					strings.NewReader(`{"text":"`+sentinelName+`"}`))
				request.Header.Set("Content-Type", "application/json")
				recorder := &searchWriteRecorder{ResponseRecorder: httptest.NewRecorder()}
				handler.ServeHTTP(recorder, request)

				if source.entered.Load() != int32(len(locationexperience.SearchProvinces())) {
					t.Fatalf("entered %d province requests, want all four before the caller ends", source.entered.Load())
				}
				if testCase.wantBody == "" && recorder.touched {
					t.Fatal("cancelled caller received a response write")
				}
				if strings.TrimSpace(recorder.Body.String()) != testCase.wantBody {
					t.Fatalf("body %q, want %q", recorder.Body.String(), testCase.wantBody)
				}
				if strings.Contains(logs.String(), "location.search") ||
					(testCase.wantLog == "") != (logs.Len() == 0) || !strings.Contains(logs.String(), testCase.wantLog) {
					t.Fatalf("logs %q, want only %q", logs.String(), testCase.wantLog)
				}
				assertNoPrivateValue(t, "body", recorder.Body.String())
			})
		})
	}
}

// gatedSource holds every A Coruña request until release closes, ignoring
// the caller, so an admitted search keeps its slot until its delegated work
// returns. The other provinces answer at once with nothing.
type gatedSource struct {
	entered chan struct{}
	release chan struct{}
	gated   atomic.Int32
}

func (s *gatedSource) Candidates(_ context.Context, _ locationexperience.SearchText, province locationexperience.SearchProvince,
) (locationexperience.CandidateBatch, error) {
	if province != locationexperience.ProvinceACoruna {
		return locationexperience.CandidateBatch{}, nil
	}
	s.gated.Add(1)
	select {
	case s.entered <- struct{}{}:
	default:
	}
	<-s.release
	return locationexperience.CandidateBatch{}, nil
}

func awaitEntered(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("an admitted search never reached its source")
	}
}

// Copies of one composed search share the four slots of its limit across
// servers: a fifth search is refused as busy before any request, a
// cancelled one keeps its slot until its work settles, and every slot is
// reusable afterwards. The test owns and joins every request it starts.
func TestComposedSearchCopiesShareSaturationAndRecover(t *testing.T) {
	logs := captureAllLogs(t)
	source := &gatedSource{entered: make(chan struct{}, searchlimit.Capacity), release: make(chan struct{})}
	searches := locationapi.NewSearchHandler(search.New(source, itemSource{}), searchlimit.New(),
		slog.New(slog.NewTextHandler(logs, nil)))
	servers := []http.Handler{
		searchServer(t, logs, WithGeographicNameSearch(searches)),
		searchServer(t, logs, WithGeographicNameSearch(searches)),
	}
	var release sync.Once
	releaseAll := func() { release.Do(func() { close(source.release) }) }
	var inFlight sync.WaitGroup
	t.Cleanup(func() { releaseAll(); inFlight.Wait() })

	cancelled, cancel := context.WithCancel(context.Background())
	defer cancel()
	recorders := make([]*httptest.ResponseRecorder, searchlimit.Capacity)
	for i := range recorders {
		ctx := context.Background()
		if i == 0 {
			ctx = cancelled
		}
		request := httptest.NewRequestWithContext(ctx, http.MethodPost, geographicNameSearchesPath,
			strings.NewReader(`{"text":"`+sentinelName+`"}`))
		request.Header.Set("Content-Type", "application/json")
		recorders[i] = httptest.NewRecorder()
		inFlight.Go(func() { servers[i%len(servers)].ServeHTTP(recorders[i], request) })
		awaitEntered(t, source.entered)
	}

	assertBusy(t, postWithin(t, &inFlight, servers[1]), "fifth search")
	cancel()
	assertBusy(t, postWithin(t, &inFlight, servers[0]), "search while a cancelled one settles")
	if source.gated.Load() != searchlimit.Capacity {
		t.Fatalf("gated requests = %d, want only the %d admitted searches", source.gated.Load(), searchlimit.Capacity)
	}

	releaseAll()
	inFlight.Wait()
	if recorders[0].Body.Len() != 0 {
		t.Fatalf("cancelled caller received %q, want no write", recorders[0].Body.String())
	}
	for i, recorder := range recorders[1:] {
		if recorder.Code != http.StatusOK {
			t.Fatalf("search %d: got %d %q, want 200 once released", i+1, recorder.Code, recorder.Body.String())
		}
	}
	reuse := make([]*httptest.ResponseRecorder, searchlimit.Capacity)
	for i := range reuse {
		reuse[i] = postSearch(servers[i%len(servers)])
		if reuse[i].Code != http.StatusOK {
			t.Fatalf("reuse %d: got %d %q, want a freed slot", i, reuse[i].Code, reuse[i].Body.String())
		}
	}
	if got := strings.Count(logs.String(), "msg=location.search outcome=empty"); got != 3+searchlimit.Capacity {
		t.Fatalf("recorded %d searches, want only the %d completed ones: %s", got, 3+searchlimit.Capacity, logs.String())
	}
	assertNoPrivateValue(t, "logs", logs.String())
}

func assertBusy(t *testing.T, recorder *httptest.ResponseRecorder, what string) {
	t.Helper()
	if recorder.Code != http.StatusServiceUnavailable || recorder.Header().Get("Cache-Control") != "no-store" ||
		strings.TrimSpace(recorder.Body.String()) != `{"code":"busy"}` {
		t.Fatalf("%s: got %d %v %q, want a no-store busy 503", what, recorder.Code, recorder.Header(), recorder.Body.String())
	}
}

// postWithin searches through handler in a request owned by inFlight and
// fails, instead of hanging, when no answer arrives promptly.
func postWithin(t *testing.T, inFlight *sync.WaitGroup, handler http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	answered := make(chan *httptest.ResponseRecorder, 1)
	inFlight.Go(func() { answered <- postSearch(handler) })
	select {
	case recorder := <-answered:
		return recorder
	case <-time.After(2 * time.Second):
		t.Fatal("a search beyond capacity waited instead of being refused")
		return nil
	}
}
