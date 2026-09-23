// Package workerapp composes the one-shot forecast worker command.
package workerapp

import (
	"context"
	"fmt"
	"io"
)

func runCommands(ctx context.Context, args []string, stdout, stderr io.Writer, dispatch func(context.Context, []string, io.Writer, io.Writer) int) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printForecastHelp(stdout)
		return 0
	}
	if args[0] == "sync" || args[0] == "prune" {
		return dispatch(ctx, args, stdout, stderr)
	}
	fmt.Fprintln(stderr, "error: unsupported forecast worker command")
	printForecastHelp(stderr)
	return 2
}

func printForecastHelp(writer io.Writer) {
	fmt.Fprint(writer, "Usage: worker forecast <command>\n\nCommands:\n  sync   Ingest one monitored forecast run\n  prune  Remove expired forecast data\n")
}
