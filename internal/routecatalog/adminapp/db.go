package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

type connectFunc func(ctx context.Context) (*drafts.UseCase, func(), error)

func connectDatabase(ctx context.Context) (*drafts.UseCase, func(), error) {
	rawURL, ok := os.LookupEnv("DATABASE_URL")
	rawURL = strings.TrimSpace(rawURL)
	if !ok || rawURL == "" {
		return nil, nil, errMissingDatabaseURL
	}

	config, err := pgxpool.ParseConfig(rawURL)
	if err != nil {
		return nil, nil, errInvalidDatabaseURL
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, nil, errDatabaseConnection
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, errDatabaseConnection
	}

	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	return uc, pool.Close, nil
}

var (
	errMissingDatabaseURL = errors.New("DATABASE_URL is required and must not be blank")
	errInvalidDatabaseURL = errors.New("invalid DATABASE_URL")
	errDatabaseConnection = errors.New("database connection failed")
)

func handleConnectError(stderr io.Writer, err error) int {
	if errors.Is(err, errMissingDatabaseURL) || errors.Is(err, errInvalidDatabaseURL) {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	fmt.Fprintf(stderr, "error: could not connect to database\n")
	return 1
}
