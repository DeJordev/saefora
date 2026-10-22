package app

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// largeTrackReader returns a complete public record whose track is as dense
// as a maximal GPX allows: 10 MiB of the shortest track points, about 30
// bytes each.
type largeTrackReader struct{ vertices int }

func (r largeTrackReader) ReadPublicRoute(_ context.Context, id uuid.UUID, _ time.Time) (publicroute.Record, error) {
	ascent := 40.0
	track := make([]routecatalog.Coordinate, r.vertices)
	for i := range track {
		track[i] = routecatalog.Coordinate{Latitude: 42.6 + 1e-6*float64(i%100000), Longitude: -8.2 - 1e-6*float64(i%100000)}
	}
	return publicroute.Record{
		RouteID: id, NameGL: "Ruta do Tambre", ShortDescriptionGL: "Ruta pola beira do río.",
		DistanceMeters: 1234.5, CalculatedAscentMeters: &ascent, IntendedDurationMinutes: 185,
		Author: "Comunidade de Montes", Source: "Federación Galega", RightsBasis: "license",
		PublicAttribution: "Comunidade de Montes", AccessReviewedOn: time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC),
		Points: []publicroute.RecordPoint{{Ordinal: 0, GPXIndex: 0}, {Ordinal: 1, GPXIndex: 1}, {Ordinal: 2, GPXIndex: 2}},
		Track:  track,
	}, nil
}

type readyChecker struct{}

func (readyChecker) Ready(context.Context) error { return nil }

// The full track is served without simplification. This records the size and
// in-process serving time of the largest track an import accepts; the 10 s
// write timeout also bounds the transfer to a slow client.
func TestHandlerServesTheLargestTrackUnsimplified(t *testing.T) {
	const vertices = (10 << 20) / 30
	routes := publicroute.NewUseCase(largeTrackReader{vertices: vertices}, time.Now)
	server, err := httpserver.New("", NewHandler(readyChecker{}, routes, nil), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("create server: %v", err)
	}

	started := time.Now()
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+uuid.NewString(), nil))
	elapsed := time.Since(started)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	if got := bytes.Count(response.Body.Bytes(), []byte("],[")) + 1; got != vertices {
		t.Fatalf("served %d positions, want %d", got, vertices)
	}
	t.Logf("%d vertices: %d bytes in %s", vertices, response.Body.Len(), elapsed)
}

// TestNewHandlerFailsClosedWithoutRouteEvaluation proves the composition
// without route evaluation answers the operation with the generic 500 rather
// than a response, so it can never present an unverified evaluation.
func TestNewHandlerFailsClosedWithoutRouteEvaluation(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	server, err := httpserver.New("127.0.0.1:0", NewHandler(&fakeChecker{}, nil, nil), logger)
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}
	recorder := httptest.NewRecorder()
	server.Handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet,
		"/api/v1/routes/6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10/evaluation", nil))

	if recorder.Code != http.StatusInternalServerError || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("got %d %v, want the generic 500", recorder.Code, recorder.Header())
	}
	if !bytes.Contains(logs.Bytes(), []byte("strict handler failure")) {
		t.Fatalf("expected the transport's failure log, got %s", logs.String())
	}
}

// TestNewHandlerFailsClosedWithoutLocationEvaluation proves that, until a
// consultation is composed, a valid location request reaches the operation
// and answers the generic 500 without logging the submitted coordinate.
func TestNewHandlerFailsClosedWithoutLocationEvaluation(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	server, err := httpserver.New("127.0.0.1:0", NewHandler(&fakeChecker{}, nil, nil), logger)
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/location-evaluations",
		strings.NewReader(`{"latitude":42.8806137,"longitude":-8.5457,"durationHours":2}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	server.Handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError || recorder.Header().Get("Cache-Control") != "no-store" ||
		strings.TrimSpace(recorder.Body.String()) != `{"status":"error"}` {
		t.Fatalf("got %d %v %q, want the generic 500", recorder.Code, recorder.Header(), recorder.Body.String())
	}
	if !bytes.Contains(logs.Bytes(), []byte("strict handler failure")) || bytes.Contains(logs.Bytes(), []byte("42.8806137")) {
		t.Fatalf("expected the transport's failure log without the coordinate, got %s", logs.String())
	}
}
