// Package adminapp composes 'admin route sync-routes', which captures the
// open route sources and applies them to the route catalog through
// routesourcing.Synchronizer. It lives with route sourcing because the route
// catalog must not depend on its sources; cmd/admin routes the subcommand here.
package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
)

type osmCapturer interface {
	Capture(ctx context.Context, ids []int64) routesourcing.Capture
}

type xuntaCapturer interface {
	Capture(ctx context.Context) routesourcing.Capture
}

type synchronizer interface {
	Run(ctx context.Context, captures []routesourcing.Capture) []routesourcing.ScopeReport
}

// lockFunc takes the run lock of one scope, or reports errSyncInProgress when
// another run holds it. Releasing frees the lock.
type lockFunc func(ctx context.Context, scope routesourcing.Scope) (func(), error)

// session composes the sources and the catalog of one run. A scope is
// captured and applied only while its lock is held.
type session struct {
	osm   osmCapturer
	xunta xuntaCapturer
	sync  synchronizer
	lock  lockFunc
}

// connectFunc opens a session, or fails before any source is contacted.
type connectFunc func(ctx context.Context) (session, func(), error)

// xuntaScope is the only Xunta dataset this synchronization admits.
var xuntaScope = routesourcing.Scope{Provider: syncedroute.ProviderXunta, Dataset: "0049"}

var (
	errDatasetWithoutXunta = errors.New("--dataset requires --source xunta")
	errUnknownDataset      = errors.New("--dataset must be 0049, the only synchronized Xunta dataset")
	errUnknownSource       = errors.New("--source must be osm or xunta")
	errPositionalArgs      = errors.New("unexpected positional arguments")
)

// Run executes 'admin route sync-routes' with the arguments that follow it.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return run(ctx, args, stdout, stderr, connect)
}

// run validates the selection before connecting, then synchronizes each
// selected scope in order, Xunta before OSM, and prints its report. A failed
// scope does not stop the next one; cancellation does. Failed records,
// pending forecast target retirement, a scope failure, a busy scope or a
// cancellation that skips a selected scope exit 1 so the operator can retry.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	scopes, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		printHelp(stdout)
		return 0
	} else if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		printHelp(stderr)
		return 2
	}
	sources, release, err := connect(ctx)
	if err != nil {
		return reportConnectError(stderr, err)
	}
	defer release()
	status, unresolved := 0, 0
	for _, scope := range scopes {
		// A cancelled run reports the scope it interrupted and starts no other.
		if ctx.Err() != nil {
			fmt.Fprintf(stderr, "error: sync-routes canceled before %s\n", scopeName(scope))
			status = 1
			break
		}
		pending, err := sources.synchronize(ctx, scope, stdout)
		switch {
		case errors.Is(err, errSyncInProgress):
			fmt.Fprintf(stderr, "error: another sync-routes run for %s is in progress; retry when it finishes\n", scopeName(scope))
			status = 1
		case err != nil:
			return reportConnectError(stderr, err)
		}
		unresolved += pending
	}
	if unresolved > 0 {
		fmt.Fprintf(stderr, "error: %d records failed or have pending forecast target retirement; repeat the command to retry\n", unresolved)
		return 1
	}
	return status
}

// synchronize captures and applies one scope while holding its lock and
// returns how many of its results need a repeat.
func (s session) synchronize(ctx context.Context, scope routesourcing.Scope, stdout io.Writer) (int, error) {
	unlock, err := s.lock(ctx, scope)
	if err != nil {
		return 0, err
	}
	defer unlock()
	var capture routesourcing.Capture
	if scope.Provider == syncedroute.ProviderXunta {
		capture = s.xunta.Capture(ctx)
	} else {
		capture = s.osm.Capture(ctx, routesourcing.OSMRelations)
	}
	unresolved := 0
	notes := notesByIdentity(capture)
	for _, report := range s.sync.Run(ctx, []routesourcing.Capture{capture}) {
		unresolved += printReport(stdout, report, notes)
	}
	return unresolved, nil
}

func scopeName(scope routesourcing.Scope) string {
	if scope.Dataset == "" {
		return "source " + string(scope.Provider)
	}
	return fmt.Sprintf("source %s dataset %s", scope.Provider, scope.Dataset)
}

// parseArgs returns the selected scopes in processing order.
func parseArgs(args []string) ([]routesourcing.Scope, error) {
	set := flag.NewFlagSet("admin route sync-routes", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	source := set.String("source", "", "route source")
	dataset := set.String("dataset", "", "Xunta dataset")
	if err := set.Parse(args); err != nil {
		return nil, err
	}
	given := make(map[string]bool, 2)
	set.Visit(func(f *flag.Flag) { given[f.Name] = true })
	switch {
	case set.NArg() > 0:
		return nil, errPositionalArgs
	case given["dataset"] && *source != string(syncedroute.ProviderXunta):
		return nil, errDatasetWithoutXunta
	case given["dataset"] && *dataset != xuntaScope.Dataset:
		return nil, errUnknownDataset
	case !given["source"]:
		return []routesourcing.Scope{xuntaScope, {Provider: syncedroute.ProviderOSM}}, nil
	case *source == string(syncedroute.ProviderXunta):
		return []routesourcing.Scope{xuntaScope}, nil
	case *source == string(syncedroute.ProviderOSM):
		return []routesourcing.Scope{{Provider: syncedroute.ProviderOSM}}, nil
	}
	return nil, errUnknownSource
}

func reportConnectError(stderr io.Writer, err error) int {
	switch {
	case errors.Is(err, errMissingDatabaseURL), errors.Is(err, errInvalidDatabaseURL):
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	fmt.Fprintln(stderr, "error: could not connect to database")
	return 1
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route sync-routes [--source osm|xunta] [--dataset 0049]

Synchronizes open route sources with their IGN MDT25 elevation: adds, changes
or withdraws the synced routes. Without --source it processes Xunta and then
OpenStreetMap; a failure in one source does not stop the other.

  xunta  Dataset 0049 (Camiño Inglés). Only the Sigüeiro–Santiago stage is
         admitted; its absence from a verified inventory withdraws it.
  osm    The reviewed list of hiking relations. A fixed list never proves an
         absence; losing the admitted reference withdraws a route.

One run per source and dataset at a time. Requires DATABASE_URL and access to
the sources and to the IGN WCS.

Flags:
  --source string    route source: osm or xunta
  --dataset string   Xunta dataset: 0049; requires --source xunta
`)
}
