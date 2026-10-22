package httpserver

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/DeJordev/saefora/internal/generated"
)

func TestLocationDecodeFailuresUseTheSafeContractRefusal(t *testing.T) {
	for _, duration := range []string{"2.0", "2e0", "4.0", "6e0"} {
		t.Run(duration, func(t *testing.T) {
			var logs bytes.Buffer
			var received []api.LocationEvaluationRequest
			response := httptest.NewRecorder()
			server := mustNewServer(t, "", locationRecorder{received: &received}, slog.New(slog.NewJSONHandler(&logs, nil)))
			server.Handler.ServeHTTP(response, postLocation(locationPath, "application/json",
				`{"latitude":`+sentinelLatitude+`,"longitude":-8.5457,"durationHours":`+duration+`}`))

			assertInvalidRequest(t, response)
			if len(received) != 0 {
				t.Fatalf("dispatched %d refused requests", len(received))
			}
			if strings.Count(logs.String(), "\n") != 1 || strings.Contains(logs.String(), sentinelLatitude) ||
				strings.Contains(logs.String(), "unmarshal") {
				t.Fatalf("expected one safe refusal log, got %s", logs.String())
			}
		})
	}
}
