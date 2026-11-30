// Command worker exposes one-shot meteorological ingestion commands.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/DeJordev/saefora/internal/forecast/workerapp"
	observationworker "github.com/DeJordev/saefora/internal/observationhistory/workerapp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := runWithContext(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithContext(context.Background(), args, stdout, stderr)
}

func runWithContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printHelp(stdout)
		return 0
	}
	switch args[0] {
	case "forecast":
		return workerapp.Run(ctx, args[1:], stdout, stderr)
	case "observations":
		return observationworker.Run(ctx, args[1:], stdout, stderr)
	}

	fmt.Fprintln(stderr, "error: unsupported command")
	printHelp(stderr)
	return 2
}

func printHelp(writer io.Writer) {
	fmt.Fprint(writer, "Usage: worker [--help] <command>\n\nCommands:\n  forecast       Forecast operations (see 'worker forecast --help')\n  observations   Observation archive (see 'worker observations --help')\n")
}
