// Package adminapp composes 'admin route sync-routes', which captures an open
// route source and applies it to the route catalog through
// routesourcing.Synchronizer. It lives with route sourcing because the route
// catalog must not depend on its sources; cmd/admin routes the subcommand here.
package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
)

type capturer interface {
	Capture(ctx context.Context, ids []int64) routesourcing.Capture
}

type synchronizer interface {
	Run(ctx context.Context, captures []routesourcing.Capture) []routesourcing.ScopeReport
}

// session is one synchronization of the OSM source while it holds the
// source's run lock. Its release function frees the lock and the database.
type session struct {
	osm  capturer
	sync synchronizer
}

// connectFunc opens a session, or fails before any source is contacted.
type connectFunc func(ctx context.Context) (session, func(), error)

var (
	errMissingSource       = errors.New("--source is required; use --source osm until synchronization of Xunta stages is available")
	errXuntaUnavailable    = errors.New("synchronization of Xunta stages is not available yet; use --source osm")
	errDatasetWithoutXunta = errors.New("--dataset requires --source xunta")
	errUnknownSource       = errors.New("--source must be osm or xunta")
	errPositionalArgs      = errors.New("unexpected positional arguments")
)

// Run executes 'admin route sync-routes' with the arguments that follow it.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return run(ctx, args, stdout, stderr, connectOSM)
}

// run validates the arguments before connecting, synchronizes the fixed OSM
// list once and prints its report. Failed records, pending forecast target
// retirement or a scope failure exit 1 so that the operator can repeat it.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	if err := parseArgs(args); errors.Is(err, flag.ErrHelp) {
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
	capture := sources.osm.Capture(ctx, routesourcing.OSMRelations)
	unresolved := 0
	notes := notesByIdentity(capture)
	for _, report := range sources.sync.Run(ctx, []routesourcing.Capture{capture}) {
		unresolved += printReport(stdout, report, notes)
	}
	if unresolved > 0 {
		fmt.Fprintf(stderr, "error: %d records failed or have pending forecast target retirement; repeat the command to retry\n", unresolved)
		return 1
	}
	return 0
}

func parseArgs(args []string) error {
	set := flag.NewFlagSet("admin route sync-routes", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	source := set.String("source", "", "route source")
	dataset := set.String("dataset", "", "Xunta dataset")
	if err := set.Parse(args); err != nil {
		return err
	}
	switch {
	case set.NArg() > 0:
		return errPositionalArgs
	case *dataset != "" && *source != string(syncedroute.ProviderXunta):
		return errDatasetWithoutXunta
	case *source == string(syncedroute.ProviderOSM):
		return nil
	case *source == string(syncedroute.ProviderXunta):
		return errXuntaUnavailable
	case *source == "":
		return errMissingSource
	}
	return errUnknownSource
}

func reportConnectError(stderr io.Writer, err error) int {
	switch {
	case errors.Is(err, errMissingDatabaseURL), errors.Is(err, errInvalidDatabaseURL):
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	case errors.Is(err, errSyncInProgress):
		fmt.Fprintln(stderr, "error: another sync-routes run for this source is in progress; retry when it finishes")
		return 1
	}
	fmt.Fprintln(stderr, "error: could not connect to database")
	return 1
}

func notesByIdentity(capture routesourcing.Capture) map[syncedroute.Identity][]string {
	notes := make(map[syncedroute.Identity][]string)
	for _, entry := range capture.Records {
		notes[entry.Record.Identity] = append(notes[entry.Record.Identity], entry.Notes...)
	}
	return notes
}

var reportedOutcomes = []routesourcing.Outcome{
	routesourcing.Added, routesourcing.Changed, routesourcing.Unchanged, routesourcing.Withdrawn,
	routesourcing.Discarded, routesourcing.Omitted, routesourcing.Failed,
}

// printReport writes one scope with safe categories only and returns how many
// of its results need a repeat. Each capture note follows its first record.
func printReport(w io.Writer, report routesourcing.ScopeReport, notes map[syncedroute.Identity][]string) int {
	fmt.Fprintf(w, "source: %s\ncomplete: %t\n", report.Scope.Provider, report.Complete)
	counts := make(map[routesourcing.Outcome]int, len(reportedOutcomes))
	unresolved := 0
	for _, result := range report.Records {
		fmt.Fprintln(w, recordLine(result))
		for _, note := range notes[result.Identity] {
			fmt.Fprintf(w, "note: identity=%s text=%q\n", result.Identity, note)
		}
		delete(notes, result.Identity)
		counts[result.Outcome]++
		if result.Outcome == routesourcing.Failed || result.Err != nil {
			unresolved++
		}
	}
	for _, outcome := range reportedOutcomes {
		fmt.Fprintf(w, "%s: %d\n", outcome, counts[outcome])
	}
	if report.Err != nil {
		fmt.Fprintf(w, "scope_error: %s\n", problemCategory(report.Err))
		unresolved++
	}
	return unresolved
}

func recordLine(result routesourcing.RecordResult) string {
	var line strings.Builder
	fmt.Fprintf(&line, "record: identity=%s outcome=%s", result.Identity, result.Outcome)
	if result.RouteID != uuid.Nil {
		fmt.Fprintf(&line, " route_id=%s", result.RouteID)
	}
	if result.Revision > 0 {
		fmt.Fprintf(&line, " revision_number=%d", result.Revision)
	}
	if result.Omission != nil {
		fmt.Fprintf(&line, " omission=%s", omissionReason(result.Omission))
		var conflict *syncedroute.OmissionError
		if errors.As(result.Omission, &conflict) && conflict.Conflict != nil {
			fmt.Fprintf(&line, " conflict_route_id=%s", conflict.Conflict.RouteID)
		}
	}
	if result.Err != nil {
		fmt.Fprintf(&line, " problem=%s", problemCategory(result.Err))
	}
	return line.String()
}

type category struct {
	err  error
	name string
}

// problemCategories name operational errors without their details, which can
// carry provider or database text.
var problemCategories = []category{
	{osmapi.ErrRelationGone, "relation_gone"},
	{osmapi.ErrRelationNotFound, "relation_not_found"},
	{osmapi.ErrUnavailable, "osm_unavailable"},
	{mdt25.ErrUnavailable, "elevation_service_unavailable"},
	{publication.ErrRetirementPending, "retirement_pending"},
	{staging.ErrRetirementPending, "retirement_pending"},
	{publication.ErrConflict, "conflict"},
	{context.Canceled, "canceled"},
	{context.DeadlineExceeded, "canceled"},
	{syncedroute.ErrStorageFailure, "storage_failure"},
	{staging.ErrRegistryFailure, "target_registry_failure"},
}

var omissionCategories = []category{
	{derive.ErrElevationUnavailable, "elevation_unavailable"},
	{derive.ErrInsufficientEvaluationPoints, "insufficient_evaluation_points"},
	{derive.ErrDurationOutOfRange, "duration_out_of_range"},
	{syncedroute.ErrWithdrawn, "withdrawn"},
	{publication.ErrSyncBlocked, "sync_blocked"},
}

func problemCategory(err error) string {
	return categorize(err, problemCategories, "error")
}

func omissionReason(err error) string {
	var source *osmapi.Omission
	var catalog *syncedroute.OmissionError
	switch {
	case errors.As(err, &source):
		return string(source.Reason)
	case errors.As(err, &catalog):
		return string(catalog.Reason)
	}
	return categorize(err, omissionCategories, "unclassified")
}

func categorize(err error, categories []category, fallback string) string {
	for _, c := range categories {
		if errors.Is(err, c.err) {
			return c.name
		}
	}
	return fallback
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route sync-routes --source osm

Synchronizes the reviewed list of OpenStreetMap hiking relations with their
IGN MDT25 elevation: adds, changes or withdraws the synced routes. A fixed
list never proves an absence; losing the admitted reference withdraws a route.
One run per source at a time. --source xunta [--dataset NNNN] is not
available yet. Requires DATABASE_URL and access to the OSM API and IGN WCS.

Flags:
  --source string    route source: osm
  --dataset string   four-digit Xunta dataset; requires --source xunta
`)
}
