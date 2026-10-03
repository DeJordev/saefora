package publicapi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// refusingStack fails the test if any route or forecast stage runs.
func refusingStack(t *testing.T) *operationStack {
	stack := newOperationStack(3, nil)
	stack.input = func(context.Context, int) (publicroute.EvaluationInput, error) {
		t.Error("read route input for a refused request")
		return publicroute.EvaluationInput{}, errors.New("refused")
	}
	stack.check = func(context.Context, int) (publicroute.PublicationState, error) {
		t.Error("checked the publication for a refused request")
		return 0, errors.New("refused")
	}
	stack.forecast = func(context.Context, hiking.Request, func() time.Time) (hiking.Result, error) {
		t.Error("read the forecast for a refused request")
		return hiking.Result{}, errors.New("refused")
	}
	return stack
}

func TestOperationRefusesRequestsBeforeAnyWork(t *testing.T) {
	targets := []string{
		"/api/v1/routes/not-a-uuid/evaluation",
		"/api/v1/routes/6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b1/evaluation",
		evaluationTarget() + "?date=2026-10-02",
		evaluationTarget() + "?duration=4",
		evaluationTarget() + "?targetRevision=1",
		evaluationTarget() + "?unknown=",
		evaluationTarget() + "?a=1&a=1",
		evaluationTarget() + "?%zz",
		evaluationTarget() + "?=",
		"/api/v1/routes/not-a-uuid/evaluation?date=x",
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			stack := refusingStack(t)
			recorder := stack.serve(t, target)
			if recorder.Code != http.StatusBadRequest || strings.TrimSpace(recorder.Body.String()) != `{"code":"invalid_request"}` {
				t.Fatalf("got %d %s, want the documented 400", recorder.Code, recorder.Body)
			}
			if stack.logLines() != 1 || strings.Contains(stack.logs.String(), "evaluation") {
				t.Fatalf("expected one generic refusal log, got %s", stack.logs.String())
			}
		})
	}
}

// TestOperationNeverExposesServerOnlyData checks every delivered body and the
// captured logs for revision and target identities, point sources and causes.
func TestOperationNeverExposesServerOnlyData(t *testing.T) {
	evidence := evidenceEvaluation().Evaluation.Result
	tests := map[string]func(*operationStack){
		"ready with evidence": func(s *operationStack) {
			s.forecast = func(context.Context, hiking.Request, func() time.Time) (hiking.Result, error) { return *evidence, nil }
		},
		"temporary failure": func(s *operationStack) {
			s.forecast = func(context.Context, hiking.Request, func() time.Time) (hiking.Result, error) {
				return hiking.Result{}, errors.New(privateCause)
			}
		},
		"publication changed": func(s *operationStack) {
			s.check = func(context.Context, int) (publicroute.PublicationState, error) {
				return publicroute.PublicationReplaced, nil
			}
		},
		"route read failure": func(s *operationStack) {
			s.input = func(context.Context, int) (publicroute.EvaluationInput, error) {
				return publicroute.EvaluationInput{}, errors.New(privateCause)
			}
		},
		"projection failure": func(s *operationStack) {
			s.forecast = func(context.Context, hiking.Request, func() time.Time) (hiking.Result, error) {
				broken := *testResult(3, favorableWindow(9))
				broken.Points = broken.Points[:2]
				return broken, nil
			}
		},
	}
	private := []string{fmt.Sprint(privateRevision), fmt.Sprint(privateTargetRevision), privateCause,
		string(hiking.SourceTargetRevision), "targetRevision", "revisionId"}
	for name, configure := range tests {
		t.Run(name, func(t *testing.T) {
			stack := newOperationStack(3, testResult(3, favorableWindow(9)))
			configure(stack)
			recorder := stack.serve(t, evaluationTarget())
			for _, value := range private {
				if strings.Contains(recorder.Body.String(), value) || strings.Contains(stack.logs.String(), value) {
					t.Fatalf("%q exposed in body %s or logs %s", value, recorder.Body, stack.logs.String())
				}
			}
			if strings.Contains(stack.logs.String(), routeID.String()) || strings.Contains(stack.logs.String(), "/api/") {
				t.Fatalf("logs identify the route or request: %s", stack.logs.String())
			}
		})
	}
}

// untouched fails the test if a response is attempted in any way.
type untouched struct{ t *testing.T }

func (w untouched) Header() http.Header {
	w.t.Fatal("response headers were touched")
	return nil
}

func (w untouched) Write([]byte) (int, error) {
	w.t.Fatal("a response body was written")
	return 0, nil
}

func (w untouched) WriteHeader(int) { w.t.Fatal("a response status was written") }

// serveWithin answers one request whose context ctx controls.
func (s *operationStack) serveWithin(t *testing.T, ctx context.Context, w http.ResponseWriter) {
	t.Helper()
	s.handler(t).ServeHTTP(w, httptest.NewRequest(http.MethodGet, evaluationTarget(), nil).WithContext(ctx))
}

// replacedOnce makes the first final check report a replacement, so the
// operation retries once.
func replacedOnce(_ context.Context, call int) (publicroute.PublicationState, error) {
	if call == 1 {
		return publicroute.PublicationReplaced, nil
	}
	return publicroute.PublicationUnchanged, nil
}

func TestOperationWritesNothingWhenTheCallerCancels(t *testing.T) {
	tests := map[string]func(s *operationStack, cancel context.CancelFunc){
		"during the forecast": func(s *operationStack, cancel context.CancelFunc) {
			next := s.forecast
			s.forecast = func(ctx context.Context, r hiking.Request, clock func() time.Time) (hiking.Result, error) {
				cancel()
				return next(ctx, r, clock)
			}
		},
		"during the final check": func(s *operationStack, cancel context.CancelFunc) {
			s.check = func(context.Context, int) (publicroute.PublicationState, error) {
				cancel()
				return publicroute.PublicationUnchanged, nil
			}
		},
		"during the retry": func(s *operationStack, cancel context.CancelFunc) {
			s.check = replacedOnce
			s.input = func(_ context.Context, call int) (publicroute.EvaluationInput, error) {
				if call == 2 {
					cancel()
				}
				return operationInput(3, 241), nil
			}
		},
		"before the route is read": func(_ *operationStack, cancel context.CancelFunc) { cancel() },
	}
	for name, configure := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stack := newOperationStack(3, testResult(3, favorableWindow(9)))
			configure(stack, cancel)
			stack.serveWithin(t, ctx, untouched{t})
			if stack.logLines() != 0 {
				t.Fatalf("logged a caller's own cancellation: %s", stack.logs.String())
			}
		})
	}
}

func TestOperationAnswersAnExpiredRequestDeadlineWithTheGenericError(t *testing.T) {
	tests := map[string]func(s *operationStack, expireAt func(context.Context)){
		"during the forecast": func(s *operationStack, expireAt func(context.Context)) {
			s.forecast = func(ctx context.Context, _ hiking.Request, _ func() time.Time) (hiking.Result, error) {
				expireAt(ctx)
				return hiking.Result{}, ctx.Err()
			}
		},
		"during the final check": func(s *operationStack, expireAt func(context.Context)) {
			s.check = func(ctx context.Context, _ int) (publicroute.PublicationState, error) {
				expireAt(ctx)
				return publicroute.PublicationUnchanged, nil
			}
		},
		"during the retry": func(s *operationStack, expireAt func(context.Context)) {
			s.check = replacedOnce
			s.input = func(ctx context.Context, call int) (publicroute.EvaluationInput, error) {
				if call == 2 {
					expireAt(ctx)
				}
				return operationInput(3, 241), nil
			}
		},
	}
	for name, configure := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, expire := newRequestDeadline(t)
			stack := newOperationStack(3, testResult(3, favorableWindow(9)))
			reached := false
			configure(stack, func(ctx context.Context) {
				if err := ctx.Err(); err != nil {
					t.Fatalf("stage reached after interruption: %v", err)
				}
				reached = true
				expire()
				<-ctx.Done()
			})
			request := httptest.NewRequest(http.MethodGet, evaluationTarget(), nil).WithContext(ctx)
			recorder := httptest.NewRecorder()
			stack.handler(t).ServeHTTP(recorder, request)

			if !reached {
				t.Fatal("deadline expired before the intended stage")
			}
			want := map[string][3]int{"during the forecast": {1, 1, 0}, "during the final check": {1, 1, 1}, "during the retry": {2, 1, 1}}[name]
			if got := [3]int{stack.inputCalls, stack.forecastCalls, stack.checkCalls}; got != want {
				t.Fatalf("stage work = %v, want %v with no work after expiry", got, want)
			}
			validateDelivered(t, request, recorder)
			if recorder.Code != http.StatusInternalServerError || strings.TrimSpace(recorder.Body.String()) != `{"status":"error"}` {
				t.Fatalf("got %d %s, want the generic 500", recorder.Code, recorder.Body)
			}
			if stack.logLines() != 1 {
				t.Fatalf("expected one failure log, got %q", stack.logs.String())
			}
		})
	}
}

// TestOperationRetryKeepsTheDeadlineAndConsultationInstant proves the retry
// runs within the original five-second budget at the same instant.
func TestOperationRetryKeepsTheDeadlineAndConsultationInstant(t *testing.T) {
	var deadlines []time.Time
	var instants []time.Time
	stack := newOperationStack(3, testResult(3, favorableWindow(9)))
	stack.check = replacedOnce
	stack.forecast = func(ctx context.Context, _ hiking.Request, clock func() time.Time) (hiking.Result, error) {
		deadline, _ := ctx.Deadline()
		deadlines = append(deadlines, deadline)
		instants = append(instants, clock())
		return *testResult(3, favorableWindow(9)), nil
	}
	start := time.Now()
	recorder := stack.serve(t, evaluationTarget())
	end := time.Now()

	if recorder.Code != http.StatusOK || len(deadlines) != 2 {
		t.Fatalf("got %d after %d forecasts, want 200 after a retry", recorder.Code, len(deadlines))
	}
	if !deadlines[0].Equal(deadlines[1]) || deadlines[0].Before(start.Add(5*time.Second)) || deadlines[0].After(end.Add(5*time.Second)) {
		t.Fatalf("forecast deadlines %v, want one shared five-second budget", deadlines)
	}
	if !instants[0].Equal(consultationInstant) || !instants[1].Equal(consultationInstant) {
		t.Fatalf("consultation instants %v, want %s for both attempts", instants, consultationInstant)
	}
}
