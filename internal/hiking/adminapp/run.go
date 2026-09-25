// Package adminapp implements the monitored hiking evaluation diagnostic command.
package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
)

// Run executes the admin hiking command family.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printHikingHelp(stdout)
		return 0
	}
	if args[0] == "evaluate" {
		if len(args) == 2 && args[1] == "--help" {
			printEvaluateHelp(stdout)
			return 0
		}
		return runEvaluate(ctx, args[1:], stdout, stderr, connectReader, time.Now)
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
	if errors.Is(err, flag.ErrHelp) {
		printEvaluateHelp(stdout)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		printEvaluateHelp(stderr)
		return 2
	}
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
	fmt.Fprint(w, "Usage: admin hiking <command>\n\nCommands:\n  evaluate   Evaluate monitored target revisions\n")
}

func printEvaluateHelp(w io.Writer) {
	fmt.Fprint(w, "Usage: admin hiking evaluate --duration <1-12> --target-revision <id>[@<altitude>] ...\n\nRequires DATABASE_URL. Repeat --target-revision for one to five points.\n")
}
