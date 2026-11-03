package cartociudad

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// hostileTransport fails with an error that embeds the identifier and URL.
type hostileTransport struct{}

func (hostileTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("dial %s for %s refused", request.URL, request.URL.Query().Get("id"))
}

// failingBodyTransport answers 200 with a body whose read fails with an error
// that embeds the identifier, and counts its closure.
type failingBodyTransport struct{ closed atomic.Int32 }

func (f *failingBodyTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	body := &failingBody{message: "read " + request.URL.String(), closed: &f.closed}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body, Request: request}, nil
}

type failingBody struct {
	message string
	closed  *atomic.Int32
}

func (b *failingBody) Read([]byte) (int, error) { return 0, errors.New(b.message) }

func (b *failingBody) Close() error {
	b.closed.Add(1)
	return nil
}

func findClientWith(t *testing.T, endpoint string, transport http.RoundTripper) *FindClient {
	t.Helper()
	client, err := NewFindClient(endpoint+findPath, transport)
	if err != nil {
		t.Fatalf("NewFindClient: %v", err)
	}
	return client
}

func TestPopulationDropsHostileTransportDetails(t *testing.T) {
	for name, transport := range map[string]http.RoundTripper{
		"transport error": hostileTransport{},
		"body read error": &failingBodyTransport{},
	} {
		t.Run(name, func(t *testing.T) {
			client := findClientWith(t, "https://find.example.test", transport)

			_, err := client.Population(context.Background(), selectedPopulationID)
			if !errors.Is(err, ErrFindUnavailable) {
				t.Fatalf("error = %v, want ErrFindUnavailable", err)
			}
			for _, secret := range []string{selectedPopulationID, "find.example.test", "refused", "read "} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("error %q discloses %q", err, secret)
				}
			}
		})
	}
}

func TestPopulationClosesEveryResponseBody(t *testing.T) {
	exactlyMaximum := findReply(strings.Repeat(" ", maximumFindBytes-len(findReply(""))))
	for _, test := range []struct {
		status int
		body   string
	}{
		{http.StatusOK, findReply("")},
		{http.StatusOK, exactlyMaximum},
		{http.StatusOK, exactlyMaximum + " "},
		{http.StatusOK, `{"id":"1200004098"}`},
		{http.StatusOK, `not json`},
		{http.StatusNoContent, ``},
		{http.StatusNotFound, `missing`},
		{http.StatusBadGateway, `bad`},
	} {
		t.Run(fmt.Sprint(test.status, " ", len(test.body)), func(t *testing.T) {
			reply := serveReply(t, test.status, test.body)
			transport := &closeCountingTransport{}

			_, _ = findClientWith(t, reply.server.URL, transport).Population(context.Background(), selectedPopulationID)
			if opened, closed := transport.opened.Load(), transport.closed.Load(); opened != 1 || closed != 1 {
				t.Fatalf("opened %d, closed %d bodies", opened, closed)
			}
		})
	}
	t.Run("failed read", func(t *testing.T) {
		transport := &failingBodyTransport{}

		_, _ = findClientWith(t, "https://find.example.test", transport).Population(context.Background(), selectedPopulationID)
		if closed := transport.closed.Load(); closed != 1 {
			t.Fatalf("closed %d bodies", closed)
		}
	})
}

func TestPopulationBoundsTheRequestDuration(t *testing.T) {
	client := findClientWith(t, blockingServer(t).URL, nil)
	client.requestTimeout = time.Millisecond

	_, err := client.Population(context.Background(), selectedPopulationID)
	if !errors.Is(err, ErrFindUnavailable) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want an unavailable request distinct from the caller's deadline", err)
	}
}

func TestPopulationReturnsTheCallerContextError(t *testing.T) {
	client := findClientWith(t, blockingServer(t).URL, nil)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Population(cancelled, selectedPopulationID); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled error = %v", err)
	}
	expiring, cancelExpiring := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancelExpiring()
	if _, err := client.Population(expiring, selectedPopulationID); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline error = %v", err)
	}
}

func TestPopulationReturnsTheCallerContextErrorDuringTheRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		cancel()
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: request,
			Body: io.NopCloser(&contextReader{ctx: request.Context()})}, nil
	})

	_, err := findClientWith(t, "https://find.example.test", transport).Population(ctx, selectedPopulationID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want the caller's cancellation", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// contextReader fails with its context's error once that context ends.
type contextReader struct{ ctx context.Context }

func (r *contextReader) Read([]byte) (int, error) {
	<-r.ctx.Done()
	return 0, r.ctx.Err()
}
