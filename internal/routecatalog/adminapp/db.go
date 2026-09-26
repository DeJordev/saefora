package adminapp

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

// draftService describes the operations required by adminapp from drafts.UseCase.
type draftService interface {
	Import(ctx context.Context, input drafts.ImportInput) (drafts.ImportResult, error)
	Get(ctx context.Context, routeID [16]byte, revisionNumber int) (drafts.Draft, error)
}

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
