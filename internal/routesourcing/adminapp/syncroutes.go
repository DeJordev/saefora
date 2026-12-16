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
	"slices"
	"strconv"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
	xuntaapi "github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

type osmCapturer interface {
	Capture(ctx context.Context, check routesourcing.AbsenceCheck) routesourcing.Capture
}

type xuntaCapturer interface {
	Capture(ctx context.Context, dataset string) routesourcing.Capture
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

// connectFunc opens a session whose synchronizer applies limit, or fails
// before any source is contacted. A nil limit is unbounded.
type connectFunc func(ctx context.Context, limit *routesourcing.AdmissionLimit) (session, func(), error)

// maxNewCeiling bounds --max-new, well above the admitted catalog.
const maxNewCeiling = 10000

var (
	errDatasetWithoutXunta = errors.New("--dataset requires --source xunta")
	errUnknownDataset      = errors.New("--dataset must be one of 0004, 0049, 0076, 0255, 0256, 0258, 0259, 0390 or 0391")
	errUnknownSource       = errors.New("--source must be osm or xunta")
	errInvalidMaxNew       = fmt.Errorf("--max-new must be an integer from 1 to %d", maxNewCeiling)
	errPositionalArgs      = errors.New("unexpected positional arguments")
)

// selection is a validated command line: the scopes in processing order and
// the admission limit of the run, nil when --max-new is absent.
type selection struct {
	scopes []routesourcing.Scope
	limit  *routesourcing.AdmissionLimit
}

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
	selected, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		printHelp(stdout)
		return 0
	} else if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		printHelp(stderr)
		return 2
	}
	sources, release, err := connect(ctx, selected.limit)
	if err != nil {
		return reportConnectError(stderr, err)
	}
	defer release()
	// A limited run never withdraws by absence, so it confirms none.
	check := routesourcing.ConfirmAbsences
	if selected.limit != nil {
		check = routesourcing.SkipAbsences
	}
	status, pending := 0, unresolved{}
	for _, scope := range selected.scopes {
		// A cancelled run reports the scope it interrupted and starts no other.
		if ctx.Err() != nil {
			fmt.Fprintf(stderr, "error: sync-routes canceled before %s\n", scopeName(scope))
			status = 1
			break
		}
		scopePending, err := sources.synchronize(ctx, scope, check, stdout)
		switch {
		case errors.Is(err, errSyncInProgress):
			fmt.Fprintf(stderr, "error: another sync-routes run for %s is in progress; retry when it finishes\n", scopeName(scope))
			status = 1
		case err != nil:
			return reportConnectError(stderr, err)
		}
		pending.add(scopePending)
	}
	if summary := pending.summary(); summary != "" {
		fmt.Fprintf(stderr, "error: %s; repeat the command to retry\n", summary)
		return 1
	}
	return status
}

// unresolved counts what a repeated run must retry: failed records or
// records with pending forecast target retirement, and failed scopes.
type unresolved struct {
	records, scopes int
}

func (u *unresolved) add(other unresolved) {
	u.records += other.records
	u.scopes += other.scopes
}

func (u unresolved) summary() string {
	records := fmt.Sprintf("%d records failed or have pending forecast target retirement", u.records)
	scopes := fmt.Sprintf("%d scopes failed", u.scopes)
	switch {
	case u.records > 0 && u.scopes > 0:
		return records + " and " + scopes
	case u.records > 0:
		return records
	case u.scopes > 0:
		return scopes
	}
	return ""
}

// synchronize captures and applies one scope while holding its lock and
// returns what of it needs a repeat. check applies to OSM.
func (s session) synchronize(ctx context.Context, scope routesourcing.Scope, check routesourcing.AbsenceCheck,
	stdout io.Writer,
) (unresolved, error) {
	unlock, err := s.lock(ctx, scope)
	if err != nil {
		return unresolved{}, err
	}
	defer unlock()
	var capture routesourcing.Capture
	if scope.Provider == syncedroute.ProviderXunta {
		capture = s.xunta.Capture(ctx, scope.Dataset)
	} else {
		capture = s.osm.Capture(ctx, check)
	}
	var pending unresolved
	notes := notesByIdentity(capture)
	for _, report := range s.sync.Run(ctx, []routesourcing.Capture{capture}) {
		pending.add(printReport(stdout, report, notes))
	}
	return pending, nil
}

func scopeName(scope routesourcing.Scope) string {
	if scope.Dataset == "" {
		return "source " + string(scope.Provider)
	}
	return fmt.Sprintf("source %s dataset %s", scope.Provider, scope.Dataset)
}

// parseArgs returns the selected scopes in processing order and the limit.
func parseArgs(args []string) (selection, error) {
	set := flag.NewFlagSet("admin route sync-routes", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	source := set.String("source", "", "route source")
	dataset := set.String("dataset", "", "Xunta dataset")
	maxNew := set.String("max-new", "", "new route limit")
	if err := set.Parse(args); err != nil {
		return selection{}, err
	}
	given := make(map[string]bool, 3)
	set.Visit(func(f *flag.Flag) { given[f.Name] = true })
	var selected selection
	if given["max-new"] {
		n, err := strconv.Atoi(*maxNew)
		if err != nil || n < 1 || n > maxNewCeiling {
			return selection{}, errInvalidMaxNew
		}
		selected.limit = routesourcing.NewAdmissionLimit(n)
	}
	scopes, err := selectScopes(set.NArg(), given, *source, *dataset)
	selected.scopes = scopes
	return selected, err
}

func selectScopes(positional int, given map[string]bool, source, dataset string) ([]routesourcing.Scope, error) {
	osm := routesourcing.Scope{Provider: syncedroute.ProviderOSM}
	switch {
	case positional > 0:
		return nil, errPositionalArgs
	case given["dataset"] && source != string(syncedroute.ProviderXunta):
		return nil, errDatasetWithoutXunta
	case given["dataset"] && !slices.Contains(xuntaapi.Datasets, dataset):
		return nil, errUnknownDataset
	case given["dataset"]:
		return []routesourcing.Scope{xuntaScope(dataset)}, nil
	case !given["source"]:
		return append(xuntaScopes(), osm), nil
	case source == string(syncedroute.ProviderXunta):
		return xuntaScopes(), nil
	case source == string(syncedroute.ProviderOSM):
		return []routesourcing.Scope{osm}, nil
	}
	return nil, errUnknownSource
}

func xuntaScope(dataset string) routesourcing.Scope {
	return routesourcing.Scope{Provider: syncedroute.ProviderXunta, Dataset: dataset}
}

// xuntaScopes lists every admitted dataset in processing order.
func xuntaScopes() []routesourcing.Scope {
	scopes := make([]routesourcing.Scope, 0, len(xuntaapi.Datasets))
	for _, dataset := range xuntaapi.Datasets {
		scopes = append(scopes, xuntaScope(dataset))
	}
	return scopes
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
	fmt.Fprint(w, `Usage: admin route sync-routes [--source osm|xunta] [--dataset NNNN] [--max-new N]

Synchronizes open route sources with their IGN MDT25 elevation: adds, changes
or withdraws the synced routes. Without --source it processes Xunta and then
OpenStreetMap; a failure in one source or dataset does not stop the next.

  xunta  Datasets 0004, 0049, 0076, 0255, 0256, 0258, 0259, 0390 and 0391,
         in that order. Only stages whose length lies within 85 %–115 % of
         their pinned official length are admitted. A stage repeated in a
         later dataset is a duplicate. Only 0049, 0256 and 0390 publish a
         stage inventory, so only their verified absences withdraw a stage.
  osm    The PR-G, GR and SL-G hiking relations of the Overpass inventory
         of Galicia. Only a complete inventory, under 48 h old and no more
         than 20 % smaller than the last complete one, proves an absence,
         which the OSM API then confirms route by route. Losing the admitted
         reference withdraws a route.

--max-new N admits at most N new routes in the whole run, in processing
order. Known routes still update; further new routes are reported as
deferred_max_new, and no route is withdrawn because it is absent, so no
absence is confirmed.

One run per source and dataset at a time. Requires DATABASE_URL and access to
the sources, the Overpass API and the IGN WCS.

Flags:
  --source string    route source: osm or xunta
  --dataset string   one Xunta dataset; requires --source xunta
  --max-new int      new route limit, 1 to 10000; disables absence withdrawals
`)
}
