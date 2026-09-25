package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/pointeval"
)

type pointQueryer interface {
	Query(context.Context, forecast.Point) (pointquery.Result, error)
}

type connectPointFunc func(context.Context) (pointQueryer, func(), error)

var errInvalidPointDatabaseURL = errors.New("invalid DATABASE_URL")
var errInvalidProviderConfig = errors.New("invalid provider configuration")

// RunWithProvider exposes fixture endpoints for the command-path test. The
// production Run uses the official MeteoSIX endpoints only.
func RunWithProvider(ctx context.Context, args []string, stdout, stderr io.Writer, numericURL, solarURL string, client *http.Client, clock func() time.Time) int {
	return run(ctx, args, stdout, stderr, func(ctx context.Context) (pointQueryer, func(), error) {
		return connectPoint(ctx, numericURL, solarURL, client)
	}, clock)
}

func connectPoint(ctx context.Context, numericURL, solarURL string, client *http.Client) (pointQueryer, func(), error) {
	cfg, err := config.LoadProvider()
	if err != nil {
		return nil, nil, err
	}
	provider, err := meteosix.NewClient(numericURL, solarURL, client, cfg.APIKey)
	if err != nil {
		return nil, nil, errInvalidProviderConfig
	}
	pool, err := pgxpool.New(ctx, cfg.URL)
	if err != nil {
		client.CloseIdleConnections()
		return nil, nil, errInvalidPointDatabaseURL
	}
	query := pointquery.NewService(
		forecastpostgres.NewPointGridNormalizer(pool),
		meteosix.NewNumericProvider(provider),
		meteosix.NewSolarProvider(provider),
		forecastpostgres.NewOperationalStore(pool),
		forecastpostgres.NewPointCacheStore(pool),
		time.Now,
	)
	return query, func() { pool.Close(); client.CloseIdleConnections() }, nil
}

func runCoordinate(parent context.Context, request hiking.Request, stdout, stderr io.Writer, connect connectPointFunc, clock func() time.Time) int {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	query, closeQuery, err := connect(ctx)
	if err != nil {
		return reportCoordinateConnectError(stderr, err, ctx.Err())
	}
	defer closeQuery()
	result, err := pointeval.Evaluate(ctx, request, query, clock)
	if err != nil {
		return reportCoordinateEvaluationError(stderr, err)
	}
	writeResult(stdout, result)
	return 0
}

func reportCoordinateConnectError(stderr io.Writer, err, contextErr error) int {
	if contextErr != nil {
		fmt.Fprintln(stderr, "error: hiking evaluation failed")
		return 1
	}
	var missing config.MissingVariableError
	if errors.As(err, &missing) {
		fmt.Fprintln(stderr, "error:", missing)
		return 2
	}
	if errors.Is(err, errInvalidPointDatabaseURL) {
		fmt.Fprintln(stderr, "error: invalid DATABASE_URL")
		return 2
	}
	if errors.Is(err, errInvalidProviderConfig) {
		fmt.Fprintln(stderr, "error: invalid provider configuration")
		return 2
	}
	fmt.Fprintln(stderr, "error: hiking evaluation failed")
	return 1
}

func reportCoordinateEvaluationError(stderr io.Writer, err error) int {
	var validation hiking.ValidationError
	if errors.As(err, &validation) {
		fmt.Fprintln(stderr, "error:", validation)
		return 2
	}
	var known *pointeval.Error
	if errors.As(err, &known) && known.Code == pointeval.CodeNoUsableRun {
		fmt.Fprintln(stderr, "error:", known.Code)
		return 1
	}
	fmt.Fprintln(stderr, "error: hiking evaluation failed")
	return 1
}
