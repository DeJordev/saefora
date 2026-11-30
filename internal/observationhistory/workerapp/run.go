// Package workerapp composes the observation archive synchronization command.
package workerapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/observationhistory/meteogalicia"
	"github.com/DeJordev/saefora/internal/observationhistory/postgres"
	"github.com/DeJordev/saefora/internal/observationhistory/syncdaily"
	"github.com/DeJordev/saefora/internal/platform/database"
)

// Run executes a one-shot sync suitable for a recurring scheduler.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		fmt.Fprintln(stdout, "Usage: worker observations sync")
		return 0
	}
	if len(args) != 1 || args[0] != "sync" {
		fmt.Fprintln(stderr, "Usage: worker observations sync")
		return 2
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fmt.Fprintln(stderr, "error: DATABASE_URL is required")
		return 2
	}
	if err := sync(ctx, dsn); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	fmt.Fprintln(stdout, "Observation archive updated")
	return 0
}

func sync(ctx context.Context, dsn string) error {
	lock, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return errors.New("connect to PostgreSQL for observation sync")
	}
	defer closeLock(lock)
	var acquired bool
	if err := lock.QueryRow(ctx, "SELECT pg_try_advisory_lock(248017551, 1)").Scan(&acquired); err != nil {
		return fmt.Errorf("lock observation sync: %w", err)
	}
	if !acquired {
		return errors.New("observation sync already running")
	}
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		return errors.New("open observation archive")
	}
	defer pool.Close()
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	archive := postgres.New(pool)
	now := time.Now()
	if err := archive.PruneCaptures(ctx, now.Add(-90*24*time.Hour)); err != nil {
		return err
	}
	source := meteogalicia.New(client).WithCapture(archive.SaveCapture)
	return syncdaily.Run(ctx, source, archive, now)
}

func closeLock(conn *pgx.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = conn.Close(ctx)
}
