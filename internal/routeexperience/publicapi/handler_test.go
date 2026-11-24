package publicapi_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	routeapi "github.com/DeJordev/saefora/internal/routecatalog/publicapi"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/publicapi"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

var routeID = uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")

// evaluatorFunc adapts a function to the adapter's evaluation port.
type evaluatorFunc func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error)

func (f evaluatorFunc) Evaluate(ctx context.Context, id uuid.UUID) (routeexperience.RouteEvaluation, error) {
	return f(ctx, id)
}

func returning(evaluation routeexperience.RouteEvaluation, err error) evaluatorFunc {
	return func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error) { return evaluation, err }
}

func testSigner() publicationtoken.Signer {
	var key [publicationtoken.KeySize]byte
	for i := range key {
		key[i] = byte(i)
	}
	return publicationtoken.NewSigner(key)
}

func newTestHandler(evaluator publicapi.Evaluator) (publicapi.Handler, *bytes.Buffer) {
	var logs bytes.Buffer
	return publicapi.NewHandler(evaluator, testSigner(), slog.New(slog.NewJSONHandler(&logs, nil))), &logs
}

func logLines(logs *bytes.Buffer) int { return strings.Count(logs.String(), "\n") }

func TestHandlerAnswersAProjectedSignedEvaluation(t *testing.T) {
	evaluation := ready(3, favorableWindow(9))
	handler, logs := newTestHandler(returning(evaluation, nil))

	outcome, body, err := handler.Evaluate(context.Background(), routeID)
	if err != nil || outcome != publicapi.Evaluated {
		t.Fatalf("Evaluate = %v, %v; want Evaluated", outcome, err)
	}
	token, err := testSigner().Token(evaluation.Route.ID, evaluation.RevisionID)
	if err != nil {
		t.Fatal(err)
	}
	want, err := publicapi.Response(evaluation, token)
	if err != nil {
		t.Fatal(err)
	}
	if body.PublicationToken != token || !reflect.DeepEqual(body.Route, want.Route) || body.ConsultedAt != want.ConsultedAt {
		t.Fatalf("body = %#v, want projection with token %s", body, token)
	}
	if logLines(logs) != 0 {
		t.Fatalf("expected no log, got %s", logs)
	}
}

func TestHandlerPassesTheRouteIDToTheEvaluator(t *testing.T) {
	var got uuid.UUID
	handler, _ := newTestHandler(evaluatorFunc(func(_ context.Context, id uuid.UUID) (routeexperience.RouteEvaluation, error) {
		got = id
		return ready(3, favorableWindow(9)), nil
	}))
	if _, _, err := handler.Evaluate(context.Background(), routeID); err != nil {
		t.Fatal(err)
	}
	if got != routeID {
		t.Fatalf("evaluated %s, want %s", got, routeID)
	}
}

func TestHandlerMapsWholeOperationOutcomes(t *testing.T) {
	tests := map[string]struct {
		err      error
		want     publicapi.Outcome
		wantErr  bool
		wantLogs int
	}{
		"unavailable route":   {err: fmt.Errorf("check: %w", routeexperience.ErrRouteUnavailable), want: publicapi.RouteNotFound},
		"publication changed": {err: routeexperience.ErrPublicationChanged, want: publicapi.PublicationUnstable, wantLogs: 1},
		"route read failure":  {err: fmt.Errorf("%w: %s", routeexperience.ErrRouteRead, privateCause), wantErr: true},
		"deadline":            {err: context.DeadlineExceeded, wantErr: true},
		"cancellation":        {err: context.Canceled, wantErr: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			handler, logs := newTestHandler(returning(routeexperience.RouteEvaluation{}, test.err))
			outcome, body, err := handler.Evaluate(context.Background(), routeID)

			if test.wantErr != (err != nil) || (!test.wantErr && outcome != test.want) {
				t.Fatalf("Evaluate = %v, %v; want outcome %v, error %v", outcome, err, test.want, test.wantErr)
			}
			if body.PublicationToken != "" || !reflect.ValueOf(body.Route).IsZero() {
				t.Fatalf("a whole-operation outcome returned route data: %#v", body)
			}
			if logLines(logs) != test.wantLogs || strings.Contains(logs.String(), privateCause) {
				t.Fatalf("expected %d safe log lines, got %s", test.wantLogs, logs)
			}
		})
	}
}

func TestHandlerFailsWithoutRouteFactsWhenProjectionOrSigningFails(t *testing.T) {
	incoherent := ready(3, favorableWindow(9))
	incoherent.EvaluationDurationHours = 9
	unsigned := ready(3, favorableWindow(9))
	unsigned.RevisionID = 0

	for name, evaluation := range map[string]routeexperience.RouteEvaluation{"projection": incoherent, "signing": unsigned} {
		t.Run(name, func(t *testing.T) {
			handler, logs := newTestHandler(returning(evaluation, nil))
			_, body, err := handler.Evaluate(context.Background(), routeID)
			if err == nil {
				t.Fatal("expected an error for the transport's generic 500")
			}
			if !reflect.ValueOf(body.Route).IsZero() || body.PublicationToken != "" {
				t.Fatalf("failure returned route data: %#v", body)
			}
			if logLines(logs) != 0 {
				t.Fatalf("the transport owns this failure's log, got %s", logs)
			}
		})
	}
}

func TestHandlerLogsATemporaryFailureSafelyAndStillAnswers(t *testing.T) {
	evaluation := testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusTemporaryFailure, Cause: errors.New(privateCause)})
	handler, logs := newTestHandler(returning(evaluation, nil))

	outcome, body, err := handler.Evaluate(context.Background(), routeID)
	if err != nil || outcome != publicapi.Evaluated {
		t.Fatalf("Evaluate = %v, %v; want Evaluated", outcome, err)
	}
	want, err := routeapi.RouteDetail(evaluation.Route)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := body.Evaluation.AsTemporaryFailureEvaluation(); err != nil || !reflect.DeepEqual(body.Route, want) {
		t.Fatalf("body = %#v, want the verified route with a temporary failure", body)
	}
	if logLines(logs) != 1 || strings.Contains(logs.String(), privateCause) || strings.Contains(logs.String(), routeID.String()) {
		t.Fatalf("expected one safe log line, got %s", logs)
	}
}

func TestHandlerBoundsEvaluationByFiveSeconds(t *testing.T) {
	var deadline time.Time
	handler, _ := newTestHandler(evaluatorFunc(func(ctx context.Context, _ uuid.UUID) (routeexperience.RouteEvaluation, error) {
		deadline, _ = ctx.Deadline()
		return ready(3, favorableWindow(9)), nil
	}))
	start := time.Now()
	if _, _, err := handler.Evaluate(context.Background(), routeID); err != nil {
		t.Fatal(err)
	}
	end := time.Now()
	if deadline.Before(start.Add(5*time.Second)) || deadline.After(end.Add(5*time.Second)) {
		t.Fatalf("evaluation deadline %s is not five seconds after entry (%s–%s)", deadline, start, end)
	}
}

func TestHandlerKeepsTheCallersEarlierDeadline(t *testing.T) {
	want := time.Now().Add(time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), want)
	defer cancel()
	var got time.Time
	handler, _ := newTestHandler(evaluatorFunc(func(ctx context.Context, _ uuid.UUID) (routeexperience.RouteEvaluation, error) {
		got, _ = ctx.Deadline()
		return ready(3, favorableWindow(9)), nil
	}))
	if _, _, err := handler.Evaluate(ctx, routeID); err != nil {
		t.Fatal(err)
	}
	if !got.Equal(want) {
		t.Fatalf("evaluator deadline = %s, want the caller's %s", got, want)
	}
}

// TestHandlerRechecksInterruptionBeforeAnswering covers work that completes
// just as the caller cancels or the deadline passes: the completed
// evaluation must not be answered.
func TestHandlerRechecksInterruptionBeforeAnswering(t *testing.T) {
	for _, want := range []error{context.Canceled, context.DeadlineExceeded} {
		t.Run(want.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if want == context.DeadlineExceeded {
				var expire context.CancelFunc
				ctx, expire = context.WithTimeout(ctx, 20*time.Millisecond)
				defer expire()
			}
			handler, logs := newTestHandler(evaluatorFunc(func(evaluationContext context.Context, _ uuid.UUID) (routeexperience.RouteEvaluation, error) {
				if want == context.Canceled {
					cancel()
				}
				<-evaluationContext.Done()
				return ready(3, favorableWindow(9)), nil
			}))

			outcome, body, err := handler.Evaluate(ctx, routeID)
			if !errors.Is(err, want) || outcome != 0 || !reflect.ValueOf(body.Route).IsZero() {
				t.Fatalf("Evaluate = %v, %#v, %v; want %v without a response", outcome, body, err, want)
			}
			if want == context.DeadlineExceeded && errors.Is(err, context.Canceled) {
				t.Fatalf("deadline error also reports cancellation: %v", err)
			}
			if logLines(logs) != 0 {
				t.Fatalf("expected no adapter log, got %s", logs)
			}
		})
	}
}
