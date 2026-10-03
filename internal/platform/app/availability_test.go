package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/platform/config"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/availability"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

const assembledCheckURL = availability.Path + "?route=6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10"

// availabilityDependencies replaces the route evaluation and availability
// collaborators with fakes that both see revision 7.
type availabilityDependencies struct {
	*fakeChecker
	reader availability.Reader
}

func (d availabilityDependencies) RouteAvailability() availability.Reader {
	return d.reader
}

type revisionReaderFunc func(context.Context, uuid.UUID, time.Time) (publicroute.RevisionID, error)

func (f revisionReaderFunc) ReadPublicRevisionID(ctx context.Context, id uuid.UUID, at time.Time) (publicroute.RevisionID, error) {
	return f(ctx, id, at)
}

func checkFromLoopback(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.RemoteAddr = "127.0.0.1:41000"
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// TestNewAPIServerSignsTheCheckAndTheEvaluationAlike proves the production
// assembly mounts the check and signs it with the same configured key as
// the public evaluation operation.
func TestNewAPIServerSignsTheCheckAndTheEvaluationAlike(t *testing.T) {
	evaluation := routeexperience.RouteEvaluation{
		Route:                   publicroute.Route{ID: assembledRouteID, IntendedDurationMinutes: 60},
		RevisionID:              7,
		EvaluationDurationHours: 1,
		Evaluation:              routeexperience.Evaluation{Status: routeexperience.StatusTemporaryFailure},
	}
	deps := evaluationAndAvailabilityDependencies{
		evaluationDependencies: evaluationDependencies{fakeChecker: &fakeChecker{},
			evaluator: evaluatorFunc(func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error) { return evaluation, nil })},
		reader: revisionReaderFunc(func(context.Context, uuid.UUID, time.Time) (publicroute.RevisionID, error) { return 7, nil }),
	}
	server, err := newAPIServer(assemblyConfig(), deps, discardLogger())
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}

	check := checkFromLoopback(t, server.Handler, assembledCheckURL)
	evaluated := checkFromLoopback(t, server.Handler, "/api/v1/routes/"+assembledRouteID.String()+"/evaluation")

	if check.Code != http.StatusNoContent || evaluated.Code != http.StatusOK {
		t.Fatalf("check %d, evaluation %d; want 204 and 200", check.Code, evaluated.Code)
	}
	var body struct {
		PublicationToken string `json:"publicationToken"`
	}
	if err := json.Unmarshal(evaluated.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode evaluation: %v", err)
	}
	want, err := publicationtoken.NewSigner(assemblyConfig().RoutePublicationTokenKey).Token(assembledRouteID, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got := check.Header().Get(availability.TokenHeader); got != want || body.PublicationToken != want {
		t.Fatalf("check token %q, evaluation token %q; want both signed with the configured key %q", got, body.PublicationToken, want)
	}
}

// evaluationAndAvailabilityDependencies replaces both collaborators the
// joint operation and the check consume.
type evaluationAndAvailabilityDependencies struct {
	evaluationDependencies
	reader availability.Reader
}

func (d evaluationAndAvailabilityDependencies) RouteAvailability() availability.Reader {
	return d.reader
}

func TestNewAPIServerAnswersOtherInternalPathsWithNotFound(t *testing.T) {
	deps := availabilityDependencies{fakeChecker: &fakeChecker{},
		reader: revisionReaderFunc(func(context.Context, uuid.UUID, time.Time) (publicroute.RevisionID, error) {
			t.Error("unexpected provider read")
			return 7, nil
		})}
	server, err := newAPIServer(assemblyConfig(), deps, discardLogger())
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}

	for _, path := range []string{"/internal", "/internal/", "/internal/other", availability.Path + "/"} {
		if got := checkFromLoopback(t, server.Handler, path).Code; got != http.StatusNotFound {
			t.Fatalf("%s answered %d, want 404", path, got)
		}
	}
}

// TestRunRefusesToServeTheCheckOnAnUnsafeBinding drives the production
// server assembly through the process lifecycle: an unsafe address stops
// startup before listening and still closes the database resources.
func TestRunRefusesToServeTheCheckOnAnUnsafeBinding(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:8080", ":8080", "192.0.2.10:8080", "localhost:8080"} {
		t.Run(addr, func(t *testing.T) {
			checker := &fakeChecker{}
			status := run(runtime{
				loadConfig: func() (config.Config, error) {
					configuration := assemblyConfig()
					configuration.HTTPAddr = addr
					return configuration, nil
				},
				expectedVersion: func() (int64, error) { return 1, nil },
				newDependencies: func(context.Context, string, int64) (dependencies, error) { return checker, nil },
				newServer: func(configuration config.Config, deps dependencies) (server, error) {
					return newAPIServer(configuration, deps, discardLogger())
				},
				signalContext: func() (context.Context, context.CancelFunc) {
					t.Fatal("listened on an unsafe binding")
					return nil, nil
				},
				logger: discardLogger(),
			})

			if status != startupExitStatus || !checker.closed {
				t.Fatalf("status %d, closed %t; want startup failure with closed resources", status, checker.closed)
			}
		})
	}
}

// TestProductionAssemblyChecksThroughTheSharedPool drives the real
// composition against an unreachable database: the check reads through the
// shared pool and fails verification rather than reporting absence.
func TestProductionAssemblyChecksThroughTheSharedPool(t *testing.T) {
	deps, err := openPostgres(context.Background(), validConfigDatabaseURL(t), 1)
	if err != nil {
		t.Fatalf("open dependencies: %v", err)
	}
	defer deps.Close()

	_, err = deps.RouteAvailability().ReadPublicRevisionID(context.Background(), assembledRouteID, time.Now())
	if err == nil || errors.Is(err, publicroute.ErrNotFound) {
		t.Fatalf("read error = %v, want a read failure from the unreachable pool", err)
	}
}

// assertCheckFailsVerification requires the served check to answer 503
// without a token while PostgreSQL is unreachable.
func assertCheckFailsVerification(t *testing.T, client *http.Client, address string) {
	t.Helper()
	check, err := client.Get("http://" + address + assembledCheckURL)
	if err != nil {
		t.Fatalf("request route availability: %v", err)
	}
	defer check.Body.Close()
	if check.StatusCode != http.StatusServiceUnavailable || check.Header.Get(availability.TokenHeader) != "" {
		t.Fatalf("expected route availability to fail verification without a token, got %d %v", check.StatusCode, check.Header)
	}
}
