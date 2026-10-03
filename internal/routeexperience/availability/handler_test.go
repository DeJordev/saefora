package availability_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience/availability"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

const routeText = "6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10"

var (
	routeID  = uuid.MustParse(routeText)
	instant  = time.Date(2026, 10, 3, 9, 30, 0, 0, time.UTC)
	validURL = availability.Path + "?route=" + routeText
)

// readerFunc adapts a function to the handler's publication port.
type readerFunc func(context.Context, uuid.UUID, time.Time) (publicroute.RevisionID, error)

func (f readerFunc) ReadPublicRevisionID(ctx context.Context, id uuid.UUID, at time.Time) (publicroute.RevisionID, error) {
	return f(ctx, id, at)
}

func returning(revision publicroute.RevisionID, err error) readerFunc {
	return func(context.Context, uuid.UUID, time.Time) (publicroute.RevisionID, error) { return revision, err }
}

// unreachable fails the test if the handler reads the provider.
func unreachable(t *testing.T) readerFunc {
	return func(context.Context, uuid.UUID, time.Time) (publicroute.RevisionID, error) {
		t.Error("unexpected provider read")
		return 0, errors.New("unexpected read")
	}
}

func testSigner() publicationtoken.Signer {
	var key [publicationtoken.KeySize]byte
	for i := range key {
		key[i] = byte(i)
	}
	return publicationtoken.NewSigner(key)
}

func newTestHandler(reader availability.Reader) (availability.Handler, *bytes.Buffer) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	return availability.NewHandler(reader, testSigner(), func() time.Time { return instant }, logger), &logs
}

// loopbackRequest is a request from a local peer, as Caddy sends it.
func loopbackRequest(ctx context.Context, method, target string) *http.Request {
	r := httptest.NewRequestWithContext(ctx, method, target, nil)
	r.RemoteAddr = "127.0.0.1:41000"
	return r
}

func serve(handler http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func assertAnswer(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d", w.Code, status)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if w.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", w.Body)
	}
	if status != http.StatusNoContent && w.Header().Get(availability.TokenHeader) != "" {
		t.Fatalf("status %d carries a publication token", status)
	}
}

func logLines(logs *bytes.Buffer) int { return strings.Count(logs.String(), "\n") }

func TestHandlerAnswersAnEligibleRouteWithItsPublicationToken(t *testing.T) {
	var gotID uuid.UUID
	var gotAt time.Time
	handler, logs := newTestHandler(readerFunc(func(_ context.Context, id uuid.UUID, at time.Time) (publicroute.RevisionID, error) {
		gotID, gotAt = id, at
		return 42, nil
	}))

	w := serve(handler, loopbackRequest(context.Background(), http.MethodGet, validURL))

	assertAnswer(t, w, http.StatusNoContent)
	want, err := testSigner().Token(routeID, 42)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.Header().Get(availability.TokenHeader); got != want {
		t.Fatalf("token = %q, want the shared signer's %q", got, want)
	}
	if gotID != routeID || !gotAt.Equal(instant) {
		t.Fatalf("read (%s, %s), want (%s, %s)", gotID, gotAt, routeID, instant)
	}
	if logLines(logs) != 0 {
		t.Fatalf("expected no log, got %s", logs)
	}
}

func TestHandlerAnswersAnUnavailableRouteWithAGenericNotFound(t *testing.T) {
	handler, logs := newTestHandler(returning(0, publicroute.ErrNotFound))

	w := serve(handler, loopbackRequest(context.Background(), http.MethodGet, validURL))

	assertAnswer(t, w, http.StatusNotFound)
	if logLines(logs) != 0 {
		t.Fatalf("routine absence logged: %s", logs)
	}
}

func TestHandlerFailsVerificationWithoutDisclosingTheCause(t *testing.T) {
	cases := map[string]readerFunc{
		"read failure":      returning(0, errors.New("connection refused")),
		"zero revision":     returning(0, nil),
		"negative revision": returning(-7, nil),
		"read deadline":     returning(0, context.DeadlineExceeded),
	}
	for name, reader := range cases {
		t.Run(name, func(t *testing.T) {
			handler, logs := newTestHandler(reader)

			w := serve(handler, loopbackRequest(context.Background(), http.MethodGet, validURL))

			assertAnswer(t, w, http.StatusServiceUnavailable)
			if logLines(logs) != 1 {
				t.Fatalf("want one verification log, got %q", logs)
			}
			if strings.Contains(logs.String(), routeText) {
				t.Fatalf("log discloses the route: %s", logs)
			}
		})
	}
}

func TestHandlerRejectsMalformedRequestsWithoutReading(t *testing.T) {
	cases := map[string]string{
		"no query":            availability.Path,
		"empty route":         availability.Path + "?route=",
		"repeated route":      validURL + "&route=" + routeText,
		"extra field":         validURL + "&locale=es",
		"uppercase id":        availability.Path + "?route=" + strings.ToUpper(routeText),
		"braced id":           availability.Path + "?route={" + routeText + "}",
		"urn id":              availability.Path + "?route=urn:uuid:" + routeText,
		"unhyphenated id":     availability.Path + "?route=" + strings.ReplaceAll(routeText, "-", ""),
		"not an id":           availability.Path + "?route=..%2Fsecret",
		"invalid query":       availability.Path + "?route=%zz",
		"semicolon separator": availability.Path + "?route=" + routeText + ";x=1",
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			handler, logs := newTestHandler(unreachable(t))

			w := serve(handler, loopbackRequest(context.Background(), http.MethodGet, target))

			assertAnswer(t, w, http.StatusNotFound)
			if logLines(logs) != 0 {
				t.Fatalf("malformed request logged: %s", logs)
			}
		})
	}
}

func TestHandlerRejectsOtherMethods(t *testing.T) {
	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		t.Run(method, func(t *testing.T) {
			handler, _ := newTestHandler(unreachable(t))

			w := serve(handler, loopbackRequest(context.Background(), method, validURL))

			assertAnswer(t, w, http.StatusNotFound)
		})
	}
}

func TestHandlerOnlyAnswersLoopbackPeers(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:41000":        true,
		"127.0.0.53:41000":       true,
		"[::1]:41000":            true,
		"[::ffff:127.0.0.1]:410": true,
		"192.0.2.10:41000":       false,
		"[2001:db8::1]:41000":    false,
		"[::ffff:192.0.2.10]:41": false,
		"localhost:41000":        false,
		"127.0.0.1":              false,
		"":                       false,
	}
	for peer, allowed := range cases {
		t.Run(peer, func(t *testing.T) {
			reader := returning(42, nil)
			if !allowed {
				reader = unreachable(t)
			}
			handler, _ := newTestHandler(reader)
			r := loopbackRequest(context.Background(), http.MethodGet, validURL)
			r.RemoteAddr = peer

			w := serve(handler, r)

			want := http.StatusNotFound
			if allowed {
				want = http.StatusNoContent
			}
			assertAnswer(t, w, want)
		})
	}
}

func TestHandlerIgnoresForwardedHeadersFromRemotePeers(t *testing.T) {
	handler, _ := newTestHandler(unreachable(t))
	r := loopbackRequest(context.Background(), http.MethodGet, validURL)
	r.RemoteAddr = "192.0.2.10:41000"
	for _, name := range []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded"} {
		r.Header.Set(name, "127.0.0.1")
	}
	r.Header.Set(availability.TokenHeader, "forged")

	w := serve(handler, r)

	assertAnswer(t, w, http.StatusNotFound)
}

func TestHandlerReadsFreshlyOnEveryRequest(t *testing.T) {
	answers := []struct {
		revision publicroute.RevisionID
		err      error
		status   int
	}{
		{revision: 1, status: http.StatusNoContent},
		{revision: 2, status: http.StatusNoContent},
		{err: publicroute.ErrNotFound, status: http.StatusNotFound},
		{revision: 3, status: http.StatusNoContent},
	}
	var reads []time.Time
	clock := instant
	reader := readerFunc(func(_ context.Context, _ uuid.UUID, at time.Time) (publicroute.RevisionID, error) {
		answer := answers[len(reads)]
		reads = append(reads, at)
		return answer.revision, answer.err
	})
	handler := availability.NewHandler(reader, testSigner(), func() time.Time { return clock }, slog.New(slog.DiscardHandler))

	for i, answer := range answers {
		clock = instant.Add(time.Duration(i) * time.Minute)
		w := serve(handler, loopbackRequest(context.Background(), http.MethodGet, validURL))
		assertAnswer(t, w, answer.status)
		if answer.status != http.StatusNoContent {
			continue
		}
		want, _ := testSigner().Token(routeID, answer.revision)
		if got := w.Header().Get(availability.TokenHeader); got != want {
			t.Fatalf("request %d token = %q, want revision %d's %q", i, got, answer.revision, want)
		}
	}
	for i, at := range reads {
		if want := instant.Add(time.Duration(i) * time.Minute); !at.Equal(want) {
			t.Fatalf("read %d at %s, want the clock sampled for that request (%s)", i, at, want)
		}
	}
	if len(reads) != len(answers) {
		t.Fatalf("reads = %d, want one per request", len(reads))
	}
}

func TestHandlerBoundsTheReadByItsOwnBudget(t *testing.T) {
	var deadline time.Time
	var bounded bool
	handler, _ := newTestHandler(readerFunc(func(ctx context.Context, _ uuid.UUID, _ time.Time) (publicroute.RevisionID, error) {
		deadline, bounded = ctx.Deadline()
		return 42, nil
	}))

	r := loopbackRequest(context.Background(), http.MethodGet, validURL)
	before := time.Now()
	serve(handler, r)
	after := time.Now()

	if !bounded {
		t.Fatal("the provider read has no deadline")
	}
	if deadline.Before(before.Add(5*time.Second)) || deadline.After(after.Add(5*time.Second)) {
		t.Fatalf("read deadline %s is not five seconds after handler entry (%s..%s)", deadline, before, after)
	}
}

func TestHandlerPreservesAnEarlierCallerDeadline(t *testing.T) {
	callerDeadline := time.Now().Add(time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), callerDeadline)
	defer cancel()
	var got time.Time
	handler, _ := newTestHandler(readerFunc(func(ctx context.Context, _ uuid.UUID, _ time.Time) (publicroute.RevisionID, error) {
		got, _ = ctx.Deadline()
		return 42, nil
	}))

	serve(handler, loopbackRequest(ctx, http.MethodGet, validURL))

	if !got.Equal(callerDeadline) {
		t.Fatalf("read deadline = %s, want the caller's %s", got, callerDeadline)
	}
}

// expiringContext reaches its deadline only when its test calls expire, so no
// wall-clock timer can fire during setup. It implements AfterFunc so derived
// contexts expire synchronously with it rather than through a watcher.
type expiringContext struct {
	done chan struct{}
	once sync.Once

	mu    sync.Mutex
	after []func()
}

func newExpiringContext(t *testing.T) *expiringContext {
	c := &expiringContext{done: make(chan struct{})}
	t.Cleanup(c.expire)
	return c
}

func (c *expiringContext) expire() {
	c.once.Do(func() {
		c.mu.Lock()
		after := c.after
		c.after = nil
		close(c.done)
		c.mu.Unlock()
		for _, f := range after {
			f()
		}
	})
}

func (c *expiringContext) AfterFunc(f func()) func() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.done:
		go f()
	default:
		c.after = append(c.after, f)
	}
	return func() bool { return false }
}

func (c *expiringContext) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *expiringContext) Done() <-chan struct{}       { return c.done }
func (c *expiringContext) Value(any) any               { return nil }
func (c *expiringContext) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func TestHandlerFailsVerificationWhenTheDeadlinePassesAfterTheRead(t *testing.T) {
	for name, read := range map[string]readerFunc{
		"eligible":     returning(42, nil),
		"absent":       returning(0, publicroute.ErrNotFound),
		"read failure": returning(0, errors.New("connection refused")),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := newExpiringContext(t)
			handler, logs := newTestHandler(readerFunc(func(rctx context.Context, id uuid.UUID, at time.Time) (publicroute.RevisionID, error) {
				ctx.expire()
				return read(rctx, id, at)
			}))

			w := serve(handler, loopbackRequest(ctx, http.MethodGet, validURL))

			assertAnswer(t, w, http.StatusServiceUnavailable)
			if logLines(logs) != 1 || !strings.Contains(logs.String(), context.DeadlineExceeded.Error()) {
				t.Fatalf("want one deadline verification log, got %q", logs)
			}
		})
	}
}

func TestHandlerDoesNotAnswerACancelledCaller(t *testing.T) {
	cases := map[string]readerFunc{
		"during a successful read": returning(42, nil),
		"failing the read": func(ctx context.Context, _ uuid.UUID, _ time.Time) (publicroute.RevisionID, error) {
			<-ctx.Done()
			return 0, ctx.Err()
		},
	}
	for name, read := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			var propagated bool
			handler, logs := newTestHandler(readerFunc(func(rctx context.Context, id uuid.UUID, at time.Time) (publicroute.RevisionID, error) {
				cancel()
				propagated = rctx.Err() != nil
				return read(rctx, id, at)
			}))

			w := serve(handler, loopbackRequest(ctx, http.MethodGet, validURL))

			if len(w.Header()) != 0 || w.Body.Len() != 0 || w.Flushed {
				t.Fatalf("answered a cancelled caller: %d %v %q", w.Code, w.Header(), w.Body)
			}
			if !propagated {
				t.Fatal("owned work was not cancelled with the caller")
			}
			if logLines(logs) != 0 {
				t.Fatalf("caller cancellation logged: %s", logs)
			}
		})
	}
}
