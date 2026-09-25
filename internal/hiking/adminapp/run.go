// Package adminapp implements the hiking evaluation diagnostic command.
package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
)

// Run executes the admin hiking command family.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	client := &http.Client{Timeout: 10 * time.Second}
	return run(ctx, args, stdout, stderr, func(ctx context.Context) (pointQueryer, func(), error) {
		return connectPoint(ctx, meteosix.OfficialNumericEndpoint, meteosix.OfficialSolarEndpoint, client)
	}, time.Now)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, connectPoint connectPointFunc, clock func() time.Time) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printHikingHelp(stdout)
		return 0
	}
	if args[0] == "evaluate" {
		request, err := parseEvaluateArgs(args[1:])
		if err != nil {
			return reportEvaluateArguments(stdout, stderr, err)
		}
		if request.Points[0].Source == hiking.SourceCoordinate {
			return runCoordinate(ctx, request, stdout, stderr, connectPoint, clock)
		}
		return runMonitored(ctx, request, stdout, stderr, connectReader, time.Now)
	}
	fmt.Fprintln(stderr, "error: unsupported hiking command")
	printHikingHelp(stderr)
	return 2
}

type currentReader interface {
	ReadCurrent(context.Context, string, string, []forecast.TargetRevisionID) (reads.Snapshot, error)
}

type connectFunc func(context.Context) (currentReader, func(), error)

func connectReader(ctx context.Context) (currentReader, func(), error) {
	cfg, err := config.LoadDatabase()
	if err != nil {
		return nil, nil, errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, cfg.URL)
	if err != nil {
		return nil, nil, errors.New("invalid DATABASE_URL")
	}
	return forecastpostgres.NewSeriesReader(pool), pool.Close, nil
}

func runEvaluate(parent context.Context, args []string, stdout, stderr io.Writer, connect connectFunc, clock func() time.Time) int {
	request, err := parseEvaluateArgs(args)
	if err != nil {
		return reportEvaluateArguments(stdout, stderr, err)
	}
	return runMonitored(parent, request, stdout, stderr, connect, clock)
}

func reportEvaluateArguments(stdout, stderr io.Writer, err error) int {
	if errors.Is(err, flag.ErrHelp) {
		printEvaluateHelp(stdout)
		return 0
	}
	fmt.Fprintf(stderr, "error: %v\n", err)
	printEvaluateHelp(stderr)
	return 2
}

func runMonitored(parent context.Context, request hiking.Request, stdout, stderr io.Writer, connect connectFunc, clock func() time.Time) int {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	reader, closeReader, err := connect(ctx)
	if err != nil {
		if ctx.Err() != nil {
			fmt.Fprintln(stderr, "error: hiking evaluation failed")
			return 1
		}
		fmt.Fprintln(stderr, "error: DATABASE_URL configuration failed")
		return 2
	}
	defer closeReader()
	result, err := targeteval.Evaluate(ctx, request, reader, clock)
	if err != nil {
		var known *targeteval.Error
		if errors.As(err, &known) {
			fmt.Fprintln(stderr, "error:", known.Code)
			if known.Code == targeteval.CodeUnknownTargetRevision {
				return 2
			}
			return 1
		}
		fmt.Fprintln(stderr, "error: hiking evaluation failed")
		return 1
	}
	writeResult(stdout, result)
	return 0
}

func printHikingHelp(w io.Writer) {
	fmt.Fprint(w, "Usage: admin hiking <command>\n\nCommands:\n  evaluate   Evaluate hiking forecast windows\n")
}

func printEvaluateHelp(w io.Writer) {
	fmt.Fprint(w, "Usage: admin hiking evaluate --duration <1-12> (--target-revision <id>[@<altitude>] ... | --latitude <f> --longitude <f> [--altitude <m>])\n\nRequires DATABASE_URL. Coordinates also require METEOSIX_API_KEY.\n")
}
