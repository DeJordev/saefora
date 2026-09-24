package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/health"
	"github.com/DeJordev/saefora/internal/platform/config"
	"github.com/DeJordev/saefora/internal/platform/database"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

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

func TestRunReturnsStartupExitStatusAndClosesDatabase(t *testing.T) {
	checker := &fakeChecker{}
	status := run(runtime{
		loadConfig: validConfig,
		expectedVersion: func() (int64, error) {
			return 1, nil
		},
		newChecker: func(context.Context, string, int64) (readinessChecker, error) {
			return checker, nil
		},
		newServer: func(string, readinessChecker) (server, error) {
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
		newChecker: func(context.Context, string, int64) (readinessChecker, error) {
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
		newChecker: func(context.Context, string, int64) (readinessChecker, error) {
			return checker, nil
		},
		newServer: func(string, readinessChecker) (server, error) {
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
		newChecker: func(context.Context, string, int64) (readinessChecker, error) {
			return checker, nil
		},
		newServer: func(string, readinessChecker) (server, error) {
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
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve HTTP address: %v", err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release HTTP address: %v", err)
	}

	signals, stop := context.WithCancel(context.Background())
	status := make(chan int, 1)
	go func() {
		status <- run(runtime{
			loadConfig: func() (config.Config, error) {
				return config.Config{
					DatabaseURL: "postgres://saefora:development-only@127.0.0.1:1/saefora?sslmode=disable",
					HTTPAddr:    address,
				}, nil
			},
			expectedVersion: func() (int64, error) {
				return 1, nil
			},
			newChecker: func(ctx context.Context, databaseURL string, expectedVersion int64) (readinessChecker, error) {
				return database.New(ctx, databaseURL, expectedVersion)
			},
			newServer: func(addr string, checker readinessChecker) (server, error) {
				logger := slog.New(slog.NewTextHandler(io.Discard, nil))
				return httpserver.New(addr, health.NewHandler(checker), logger)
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
		DatabaseURL: "postgres://saefora:development-only@127.0.0.1:1/saefora?sslmode=disable",
		HTTPAddr:    "127.0.0.1:8080",
	}, nil
}

type fakeChecker struct {
	closed bool
}

func (c *fakeChecker) Ready(context.Context) error {
	return errors.New("database unavailable")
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
		newChecker: func(context.Context, string, int64) (readinessChecker, error) {
			return checker, nil
		},
		newServer: func(string, readinessChecker) (server, error) {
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
