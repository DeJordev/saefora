// Command admin exposes the catalogue-administration command surface.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/DeJordev/saefora/internal/forecast/adminapp"
	hikingadmin "github.com/DeJordev/saefora/internal/hiking/adminapp"
	routeadmin "github.com/DeJordev/saefora/internal/routecatalog/adminapp"
	sourcingadmin "github.com/DeJordev/saefora/internal/routesourcing/adminapp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printHelp(stdout)
		return 0
	}
	if args[0] == "forecast" {
		return adminapp.Run(ctx, args[1:], stdout, stderr)
	}
	if args[0] == "hiking" {
		return hikingadmin.Run(ctx, args[1:], stdout, stderr)
	}
	// Route sourcing depends on the route catalog, never the reverse, so its
	// subcommand is routed here rather than inside the catalog's family.
	if args[0] == "route" && len(args) > 1 && args[1] == "sync-routes" {
		return sourcingadmin.Run(ctx, args[2:], stdout, stderr)
	}
	if args[0] == "route" {
		return routeadmin.Run(ctx, args[1:], stdout, stderr)
	}

	fmt.Fprintln(stderr, "error: unsupported command")
	printHelp(stderr)
	return 2
}

func printHelp(writer io.Writer) {
	fmt.Fprint(writer, "Usage: admin [--help] <command>\n\n"+
		"Commands:\n"+
		"  forecast   Forecast-core targets and status (see 'admin forecast --help')\n"+
		"  hiking     Hiking evaluation (see 'admin hiking --help')\n"+
		"  route      Route catalog management (see 'admin route --help')\n")
}
