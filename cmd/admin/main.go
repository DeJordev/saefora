// Command admin exposes the catalogue-administration command surface.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/DeJordev/saefora/internal/forecast/adminapp"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printHelp(stdout)
		return 0
	}
	if args[0] == "forecast" {
		return adminapp.Run(args[1:], stdout, stderr)
	}

	fmt.Fprintln(stderr, "error: unsupported command")
	printHelp(stderr)
	return 2
}

func printHelp(writer io.Writer) {
	fmt.Fprint(writer, "Usage: admin [--help] <command>\n\n"+
		"Commands:\n"+
		"  forecast   Forecast-core target administration (see 'admin forecast --help')\n\n"+
		"Other admin commands are not yet available.\n")
}
