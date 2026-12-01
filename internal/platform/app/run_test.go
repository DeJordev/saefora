package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	observationapi "github.com/DeJordev/saefora/internal/observationhistory/publicapi"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	forecastconfig "github.com/DeJordev/saefora/internal/forecast/config"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/platform/config"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/availability"
	evaluationapi "github.com/DeJordev/saefora/internal/routeexperience/publicapi"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
	statusapi "github.com/DeJordev/saefora/internal/trustandmethodology/publicapi"
)

// syntheticForecastKey is disposable test material; the API never sends it.
const syntheticForecastKey = "synthetic-forecast-key"

func TestRunReturnsConfigurationExitStatus(t *testing.T) {
	status := run(runtime{
		loadConfig: func() (config.Config, error) {
			return config.Config{}, errors.New("DATABASE_URL is required")
		},
	})

	if status != configurationExitStatus {
		t.Fatalf("expected configuration exit status %d, got %d", configurationExitStatus, status)
	}
}

// TestRunRejectsSecretsBeforeStarting loads the real process environment: a
// missing or malformed secret must stop the API before it reads migrations,
// creates the database pool or listens, and the log must name only the
// variable, never its value.
func TestRunRejectsSecretsBeforeStarting(t *testing.T) {
	const (
		routeKeyName    = "ROUTE_PUBLICATION_TOKEN_KEY"
		forecastKeyName = "METEOSIX_API_KEY"
	)
	tests := map[string]struct {
		variable string
		value    string
		set      bool
	}{
		"absent signing key":      {variable: routeKeyName, set: false},
		"malformed signing key":   {variable: routeKeyName, value: "c2FlZm9yYS1tYWxmb3JtZWQta2V5LXZhbHVl", set: true},
		"absent forecast key":     {variable: forecastKeyName, set: false},
		"empty forecast key":      {variable: forecastKeyName, value: "", set: true},
		"whitespace forecast key": {variable: forecastKeyName, value: " \t", set: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://saefora:development-only@127.0.0.1:1/saefora?sslmode=disable")
			t.Setenv(routeKeyName, base64.StdEncoding.EncodeToString(make([]byte, config.SigningKeySize)))
			t.Setenv(forecastKeyName, syntheticForecastKey)
			t.Setenv(test.variable, test.value)
			if !test.set {
				if err := os.Unsetenv(test.variable); err != nil {
					t.Fatalf("unset %s: %v", test.variable, err)
				}
			}
			var logs bytes.Buffer

			status := run(runtime{
				loadConfig: config.Load,
				expectedVersion: func() (int64, error) {
					t.Fatal("read migrations before validating configuration")
					return 0, nil
				},
				newDependencies: func(context.Context, string, int64) (dependencies, error) {
					t.Fatal("opened the database pool with an invalid secret")
					return nil, nil
				},
				newServer: func(config.Config, dependencies) (server, error) {
					t.Fatal("assembled the server with an invalid secret")
					return nil, nil
				},
				logger: slog.New(slog.NewTextHandler(&logs, nil)),
			})

			if status != configurationExitStatus {
				t.Fatalf("expected configuration exit status %d, got %d", configurationExitStatus, status)
			}
			if !strings.Contains(logs.String(), test.variable) {
				t.Fatalf("expected the log to name %s, got %q", test.variable, logs.String())
			}
			for _, secret := range []string{strings.TrimSpace(test.value), syntheticForecastKey} {
				if secret != "" && strings.Contains(logs.String(), secret) {
					t.Fatalf("log reveals a configured secret: %q", logs.String())
				}
			}
		})
	}
}

func TestRunReturnsStartupExitStatusAndClosesDatabase(t *testing.T) {
	checker := &fakeChecker{}
	status := run(runtime{
		loadConfig: validConfig,
		expectedVersion: func() (int64, error) {
			return 1, nil
		},
		newDependencies: func(context.Context, string, int64) (dependencies, error) {
			return checker, nil
		},
		newServer: func(config.Config, dependencies) (server, error) {
			return fakeServer{listenAndServe: func() error {
				return errors.New("listen failed")
			}}, nil
		},
		signalContext: neverSignalContext,
	})

	if status != startupExitStatus {
		t.Fatalf("expected startup exit status %d, got %d", startupExitStatus, status)
	}
	if !checker.closed {
		t.Fatal("expected database resources to close after startup failure")
	}
}

func TestRunReturnsStartupExitStatusWhenReadingEmbeddedMigrationsFails(t *testing.T) {
	status := run(runtime{
		loadConfig: validConfig,
		expectedVersion: func() (int64, error) {
			return 0, errors.New("embedded migrations are invalid")
		},
	})

	if status != startupExitStatus {
		t.Fatalf("expected startup exit status %d, got %d", startupExitStatus, status)
	}
}

func TestRunReturnsStartupExitStatusWhenCreatingCheckerFails(t *testing.T) {
	status := run(runtime{
		loadConfig: validConfig,
		expectedVersion: func() (int64, error) {
			return 1, nil
		},
		newDependencies: func(context.Context, string, int64) (dependencies, error) {
			return nil, errors.New("database configuration is invalid")
		},
	})

	if status != startupExitStatus {
		t.Fatalf("expected startup exit status %d, got %d", startupExitStatus, status)
	}
}

func TestRunShutsDownForSignalAndClosesDatabase(t *testing.T) {
	checker := &fakeChecker{}
	stopped := make(chan struct{})
	signals, cancel := context.WithCancel(context.Background())
	cancel()

	status := run(runtime{
		loadConfig: validConfig,
		expectedVersion: func() (int64, error) {
			return 1, nil
		},
		newDependencies: func(context.Context, string, int64) (dependencies, error) {
			return checker, nil
		},
		newServer: func(config.Config, dependencies) (server, error) {
			return fakeServer{
				listenAndServe: func() error {
					<-stopped
					return http.ErrServerClosed
				},
				shutdown: func(ctx context.Context) error {
					deadline, ok := ctx.Deadline()
					if !ok || time.Until(deadline) > 10*time.Second {
						t.Fatal("expected shutdown deadline of at most ten seconds")
					}
					close(stopped)
					return nil
				},
			}, nil
		},
		signalContext: func() (context.Context, context.CancelFunc) {
			return signals, func() {}
		},
	})

	if status != cleanExitStatus {
		t.Fatalf("expected clean exit status %d, got %d", cleanExitStatus, status)
	}
	if !checker.closed {
		t.Fatal("expected database resources to close after signal shutdown")
	}
}

func TestRunReturnsStartupExitStatusWhenShutdownFailsAndClosesDatabase(t *testing.T) {
	checker := &fakeChecker{}
	stopped := make(chan struct{})
	signals, cancel := context.WithCancel(context.Background())
	cancel()

	status := run(runtime{
		loadConfig: validConfig,
		expectedVersion: func() (int64, error) {
			return 1, nil
		},
		newDependencies: func(context.Context, string, int64) (dependencies, error) {
			return checker, nil
		},
		newServer: func(config.Config, dependencies) (server, error) {
			return fakeServer{
				listenAndServe: func() error {
					<-stopped
					return http.ErrServerClosed
				},
				shutdown: func(context.Context) error {
					close(stopped)
					return errors.New("shutdown failed")
				},
			}, nil
		},
		signalContext: func() (context.Context, context.CancelFunc) {
			return signals, func() {}
		},
	})

	if status != startupExitStatus {
		t.Fatalf("expected startup exit status %d, got %d", startupExitStatus, status)
	}
	if !checker.closed {
		t.Fatal("expected database resources to close after shutdown failure")
	}
}

func TestRunServesLivenessWhenPostgreSQLIsUnavailable(t *testing.T) {
	address := reserveLoopbackAddress(t)
	signals, stop := context.WithCancel(context.Background())
	status := make(chan int, 1)
	go func() {
		status <- run(runtime{
			loadConfig: func() (config.Config, error) {
				return config.Config{
					DatabaseURL:    "postgres://saefora:development-only@127.0.0.1:1/saefora?sslmode=disable",
					ForecastAPIKey: syntheticForecastKey,
					HTTPAddr:       address,
				}, nil
			},
			expectedVersion: func() (int64, error) {
				return 1, nil
			},
			newDependencies: openPostgres,
			newServer: func(configuration config.Config, deps dependencies) (server, error) {
				return newAPIServer(configuration, deps, slog.New(slog.NewTextHandler(io.Discard, nil)))
			},
			signalContext: func() (context.Context, context.CancelFunc) {
				return signals, func() {}
			},
		})
	}()
	t.Cleanup(func() {
		stop()
		select {
		case got := <-status:
			if got != cleanExitStatus {
				t.Errorf("expected clean exit status %d, got %d", cleanExitStatus, got)
			}
		case <-time.After(2 * time.Second):
			t.Error("API did not stop during cleanup")
		}
	})

	client := http.Client{Timeout: 100 * time.Millisecond}
	// A poll that times out mid-dial leaves the transport an idle connection
	// that never sends a request; Shutdown waits 5 s for such a connection
	// (Go issue 22682). Cleanups run last-in first-out, so this closes it
	// before the stop signal above.
	t.Cleanup(client.CloseIdleConnections)
	waitForLiveness(t, &client, address)

	response, err := client.Get("http://" + address + "/api/v1/health/ready")
	if err != nil {
		t.Fatalf("request readiness: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected readiness status %d, got %d", http.StatusServiceUnavailable, response.StatusCode)
	}

	assertCheckFailsVerification(t, &client, address)
}

// waitForLiveness polls address's liveness endpoint for up to two seconds
// and requires its first answer to be 200.
func waitForLiveness(t *testing.T, client *http.Client, address string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		response, requestErr := client.Get("http://" + address + "/api/v1/health/live")
		if requestErr == nil {
			if response.StatusCode != http.StatusOK {
				response.Body.Close()
				t.Fatalf("expected liveness status %d, got %d", http.StatusOK, response.StatusCode)
			}
			response.Body.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("API did not start while PostgreSQL was unavailable: %v", requestErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func neverSignalContext() (context.Context, context.CancelFunc) {
	return context.Background(), func() {}
}

func validConfig() (config.Config, error) {
	return config.Config{
		DatabaseURL:    "postgres://saefora:development-only@127.0.0.1:1/saefora?sslmode=disable",
		ForecastAPIKey: syntheticForecastKey,
		HTTPAddr:       "127.0.0.1:8080",
	}, nil
}

type fakeChecker struct {
	closed bool
}

func (c *fakeChecker) Ready(context.Context) error {
	return errors.New("database unavailable")
}

func (c *fakeChecker) Routes() *publicroute.UseCase {
	return nil
}

func (c *fakeChecker) RouteList() *publicroute.ListUseCase {
	return nil
}

func (c *fakeChecker) RouteEvaluations() evaluationapi.Evaluator {
	return nil
}

func (c *fakeChecker) RouteAvailability() availability.Reader {
	return nil
}

func (c *fakeChecker) LocationEvaluations(forecastconfig.APIKey) (locationapi.Evaluator, error) {
	return nil, nil
}

func (c *fakeChecker) ForecastStatusArchive() statusapi.PromotedRunReader { return nil }

func (c *fakeChecker) ObservationArchive() observationapi.Reader { return nil }

func (c *fakeChecker) ObservationHours() observationapi.HourlyReader { return nil }

func (c *fakeChecker) GeographicNames() geographicNames {
	return geographicNames{}
}

func (c *fakeChecker) Close() {
	c.closed = true
}

type fakeServer struct {
	listenAndServe func() error
	shutdown       func(context.Context) error
}

func (s fakeServer) ListenAndServe() error {
	return s.listenAndServe()
}

func (s fakeServer) Shutdown(ctx context.Context) error {
	if s.shutdown == nil {
		return nil
	}
	return s.shutdown(ctx)
}

func TestRunReturnsStartupExitStatusWhenServerAssemblyFails(t *testing.T) {
	checker := &fakeChecker{}
	status := run(runtime{
		loadConfig: validConfig,
		expectedVersion: func() (int64, error) {
			return 1, nil
		},
		newDependencies: func(context.Context, string, int64) (dependencies, error) {
			return checker, nil
		},
		newServer: func(config.Config, dependencies) (server, error) {
			return nil, errors.New("load the embedded API specification")
		},
		signalContext: neverSignalContext,
	})

	if status != startupExitStatus {
		t.Fatalf("expected startup exit status %d, got %d", startupExitStatus, status)
	}
	if !checker.closed {
		t.Fatal("expected database resources to close after a server assembly failure")
	}
}

// evaluationDependencies replaces only the route evaluation collaborator.
type evaluationDependencies struct {
	*fakeChecker
	evaluator evaluationapi.Evaluator
}

func (d evaluationDependencies) RouteEvaluations() evaluationapi.Evaluator {
	return d.evaluator
}

type evaluatorFunc func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error)

func (f evaluatorFunc) Evaluate(ctx context.Context, id uuid.UUID) (routeexperience.RouteEvaluation, error) {
	return f(ctx, id)
}

var assembledRouteID = uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")

func assemblyConfig() config.Config {
	configuration, _ := validConfig()
	for i := range configuration.RoutePublicationTokenKey {
		configuration.RoutePublicationTokenKey[i] = byte(i)
	}
	return configuration
}

func assembledEvaluations(t *testing.T, deps dependencies) *evaluationapi.Handler {
	t.Helper()
	signer := publicationtoken.NewSigner(assemblyConfig().RoutePublicationTokenKey)
	handler, ok := assembleHandler(deps, signer, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).(apiHandler)
	if !ok || handler.evaluations == nil {
		t.Fatal("production assembly did not wire route evaluation")
	}
	return handler.evaluations
}

func TestAssembleHandlerSignsWithTheConfiguredKey(t *testing.T) {
	evaluation := routeexperience.RouteEvaluation{
		Route:                   publicroute.Route{ID: assembledRouteID, IntendedDurationMinutes: 60},
		RevisionID:              7,
		EvaluationDurationHours: 1,
		Evaluation:              routeexperience.Evaluation{Status: routeexperience.StatusTemporaryFailure},
	}
	evaluations := assembledEvaluations(t, evaluationDependencies{fakeChecker: &fakeChecker{},
		evaluator: evaluatorFunc(func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error) { return evaluation, nil })})

	outcome, body, err := evaluations.Evaluate(context.Background(), assembledRouteID)
	if err != nil || outcome != evaluationapi.Evaluated {
		t.Fatalf("Evaluate = %v, %v; want Evaluated", outcome, err)
	}
	want, err := publicationtoken.NewSigner(assemblyConfig().RoutePublicationTokenKey).Token(assembledRouteID, 7)
	if err != nil {
		t.Fatal(err)
	}
	if body.PublicationToken != want {
		t.Fatalf("token = %q, want one signed with the configured key %q", body.PublicationToken, want)
	}
}

// TestProductionAssemblyEvaluatesThroughTheSharedPool drives the real
// composition against an unreachable database: the evaluation reads the
// route through the shared pool and fails as a route read, not as an
// unwired operation.
func TestProductionAssemblyEvaluatesThroughTheSharedPool(t *testing.T) {
	deps, err := openPostgres(context.Background(), validConfigDatabaseURL(t), 1)
	if err != nil {
		t.Fatalf("open dependencies: %v", err)
	}
	defer deps.Close()

	_, _, err = assembledEvaluations(t, deps).Evaluate(context.Background(), assembledRouteID)
	if !errors.Is(err, routeexperience.ErrRouteRead) {
		t.Fatalf("Evaluate error = %v, want a route read failure from the unreachable pool", err)
	}
}

func validConfigDatabaseURL(t *testing.T) string {
	t.Helper()
	configuration, err := validConfig()
	if err != nil {
		t.Fatal(err)
	}
	return configuration.DatabaseURL
}
