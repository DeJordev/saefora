// Command worker exposes the future scheduled-ingestion command surface.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printHelp(stdout)
		return 0
	}

	fmt.Fprintln(stderr, "error: unsupported command")
	printHelp(stderr)
	return 2
}

func printHelp(writer io.Writer) {
	fmt.Fprint(writer, "Usage: worker [--help]\n\nWorker commands are not yet available.\n")
}
