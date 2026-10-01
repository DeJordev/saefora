//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func occupiedPublicDetailPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL is required")
	}
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse pool configuration: %v", err)
	}
	config.MaxConns = 1
	config.MinConns, config.MinIdleConns = 0, 0
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(pool.Close)
	connection, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("occupy connection: %v", err)
	}
	t.Cleanup(connection.Release)
	return pool
}

func TestRouteCatalogPublicDetail_CancelsPoolWaitAndReturnsSafeError(t *testing.T) {
	// The parent bounds the test if the handler loses its own timeout. It must
	// remain live after the response: only the handler's budget may end the wait.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool := occupiedPublicDetailPool(t, ctx)
	store := postgres.NewStore(pool)
	server, err := httpserver.New("", app.NewHandler(alwaysReady{}, publicroute.NewUseCase(store, time.Now), publicroute.NewListUseCase(store, time.Now)), silentLogger())
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+uuid.NewString(), nil).WithContext(ctx)
	server.Handler.ServeHTTP(response, request)
	if ctx.Err() != nil {
		t.Fatalf("handler did not bound pool acquisition: %v", ctx.Err())
	}
	if response.Code != http.StatusInternalServerError || response.Body.String() != "{\"status\":\"error\"}\n" {
		t.Fatalf("response = %d %q, want generic 500", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("unsafe error headers: %v", response.Header())
	}
	if got := pool.Stat().AcquiredConns(); got != 1 {
		t.Fatalf("acquired connections = %d, want only the held connection", got)
	}
}
