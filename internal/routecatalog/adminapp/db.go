package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/galiciaboundary"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/reconcile"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/territory"
)

func connectDatabase(ctx context.Context) (services, func(), error) {
	rawURL, ok := os.LookupEnv("DATABASE_URL")
	rawURL = strings.TrimSpace(rawURL)
	if !ok || rawURL == "" {
		return services{}, nil, errMissingDatabaseURL
	}

	config, err := pgxpool.ParseConfig(rawURL)
	if err != nil {
		return services{}, nil, errInvalidDatabaseURL
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return services{}, nil, errDatabaseConnection
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return services{}, nil, errDatabaseConnection
	}

	store := postgres.NewStore(pool)
	targets := staging.NewUseCase(store, forecastpostgres.NewTargetRegistry(pool), time.Now)
	published := publication.NewUseCase(store, targets, time.Now)
	return services{
		drafts:      drafts.NewUseCase(store),
		readiness:   readiness.NewUseCase(store, store),
		duplicates:  duplicates.NewUseCase(store, store),
		review:      review.NewUseCase(store),
		staging:     targets,
		publication: published,
		reconcile:   reconcile.NewUseCase(store, published, targets, time.Now),
		territory:   territory.NewUseCase(store, galiciaboundary.Edition, concellos),
		now:         time.Now,
	}, pool.Close, nil
}

// concellos adapts the pinned boundary artifact to the territory use case.
func concellos() ([]territory.Municipality, error) {
	pinned, err := galiciaboundary.Municipalities()
	if err != nil {
		return nil, err
	}
	municipalities := make([]territory.Municipality, len(pinned))
	for i, m := range pinned {
		municipalities[i] = territory.Municipality{Code: m.Code, WKB: m.WKB}
	}
	return municipalities, nil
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
