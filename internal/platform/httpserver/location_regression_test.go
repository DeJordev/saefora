package httpserver

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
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

// handoffDeadline expires only once the composed operation has returned.
type handoffDeadline struct {
	context.Context
	expired bool
	done    chan struct{}
}

func (c *handoffDeadline) Err() error {
	if c.expired {
		return context.DeadlineExceeded
	}
	return nil
}

func (c *handoffDeadline) Done() <-chan struct{} { return c.done }

func TestLocationDeadlineAtHandoffUsesTheGenericError(t *testing.T) {
	for name, failure := range map[string]error{"outcome": nil, "refusal": locationexperience.ErrOutsideGalicia, "defect": errors.New("private defect")} {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			ctx := &handoffDeadline{Context: context.Background(), done: make(chan struct{})}
			evaluation := locationexperience.Evaluation{Status: locationexperience.StatusNoForecast, Reason: locationexperience.ReasonNoUsableRun}
			handler := composed(locationAnswering(evaluation, failure), logger, func() {
				ctx.expired = true
				close(ctx.done)
			})
			response := httptest.NewRecorder()
			mustNewServer(t, "", handler, logger).Handler.ServeHTTP(response,
				postLocation(locationPath, "application/json", sentinelBody(0)).WithContext(ctx))
			assertGenericError(t, response)
			if strings.Count(logs.String(), "strict handler failure") != 1 || strings.Contains(logs.String(), "private") {
				t.Fatalf("expected one safe transport error, got %s", logs.String())
			}
		})
	}
}
