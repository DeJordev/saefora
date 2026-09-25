// Package adminapp implements the monitored hiking evaluation diagnostic command.
package adminapp

import (
	"context"
	"fmt"
	"io"
)

// Run executes the admin hiking command family.
func Run(_ context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printHikingHelp(stdout)
		return 0
	}
	if args[0] == "evaluate" {
		if len(args) == 2 && args[1] == "--help" {
			printEvaluateHelp(stdout)
			return 0
		}
	}
	fmt.Fprintln(stderr, "error: unsupported hiking command")
	printHikingHelp(stderr)
	return 2
}

func printHikingHelp(w io.Writer) {
	fmt.Fprint(w, "Usage: admin hiking <command>\n\nCommands:\n  evaluate   Evaluate monitored target revisions\n")
}

func printEvaluateHelp(w io.Writer) {
	fmt.Fprint(w, "Usage: admin hiking evaluate --duration <1-12> --target-revision <id>[@<altitude>] ...\n\nRequires DATABASE_URL. Repeat --target-revision for one to five points.\n")
}
