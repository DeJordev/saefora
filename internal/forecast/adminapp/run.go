// Package adminapp implements the "admin forecast" command surface over
// forecast-core's tested domain use cases (forecast.TargetRegistry). cmd/admin
// stays a thin dispatcher; this package owns forecast-specific argument
// parsing, database resource lifecycle and safe output formatting.
package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

// Exit statuses, matching SPEC.md's admin command-shell convention: help
// exits 0, invalid arguments or configuration exit 2, operational failure
// exits 1.
const (
	exitSuccess = 0
	exitFailure = 1
	exitUsage   = 2
)

// connectFunc opens the resources a target subcommand needs and returns a
// registry plus a function that releases them, or a safe configuration error.
// Run supplies connectPostgresRegistry; tests substitute a database-free
// fake.
type connectFunc func() (forecast.TargetRegistry, func(), error)

// Run executes an "admin forecast" invocation and returns the process exit
// status. args holds everything after "forecast" (cmd/admin strips that
// token before calling Run) — e.g. ["target", "list", "--state", "all"].
func Run(args []string, stdout, stderr io.Writer) int {
	return dispatch(args, stdout, stderr, connectPostgresRegistry)
}

func dispatch(args []string, stdout, stderr io.Writer, connect connectFunc) int {
	if len(args) == 0 || args[0] == "--help" {
		printForecastHelp(stdout)
		return exitSuccess
	}
	if args[0] != "target" {
		fmt.Fprintf(stderr, "error: unsupported forecast command %q\n", args[0])
		printForecastHelp(stderr)
		return exitUsage
	}

	targetArgs := args[1:]
	if len(targetArgs) == 0 || targetArgs[0] == "--help" {
		printTargetHelp(stdout)
		return exitSuccess
	}

	switch targetArgs[0] {
	case "register":
		return runTargetRegister(targetArgs[1:], stdout, stderr, connect)
	case "list":
		return runTargetList(targetArgs[1:], stdout, stderr, connect)
	case "deactivate":
		return runTargetDeactivate(targetArgs[1:], stdout, stderr, connect)
	case "reactivate":
		return runTargetReactivate(targetArgs[1:], stdout, stderr, connect)
	default:
		fmt.Fprintf(stderr, "error: unsupported forecast target command %q\n", targetArgs[0])
		printTargetHelp(stderr)
		return exitUsage
	}
}

func runTargetRegister(args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := flag.NewFlagSet("forecast target register", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	sourceCapability := fs.String("source-capability", "", "owning capability registering this target")
	sourceReference := fs.String("source-reference", "", "capability-scoped identifier for this target")
	latitude := fs.Float64("latitude", math.NaN(), "WGS 84 latitude")
	longitude := fs.Float64("longitude", math.NaN(), "WGS 84 longitude")

	if status, handled := parseFlags(fs, args, stdout, stderr, printTargetRegisterHelp); handled {
		return status
	}

	registry, closeRegistry, status, handled := connectOrReportError(connect, stderr)
	if handled {
		return status
	}
	defer closeRegistry()

	point := forecast.Point{Latitude: *latitude, Longitude: *longitude}
	ref, err := registry.Register(context.Background(), *sourceCapability, *sourceReference, point)
	if err != nil {
		return reportTargetError(stderr, err)
	}

	fmt.Fprintln(stdout, formatReference(ref))
	return exitSuccess
}

func runTargetList(args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := flag.NewFlagSet("forecast target list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	state := fs.String("state", "active", `which references to list: "active" or "all"`)

	if status, handled := parseFlags(fs, args, stdout, stderr, printTargetListHelp); handled {
		return status
	}

	includeInactive, err := parseState(*state)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		printTargetListHelp(stderr)
		return exitUsage
	}

	registry, closeRegistry, status, handled := connectOrReportError(connect, stderr)
	if handled {
		return status
	}
	defer closeRegistry()

	refs, err := registry.List(context.Background(), includeInactive)
	if err != nil {
		return reportTargetError(stderr, err)
	}

	if len(refs) == 0 {
		fmt.Fprintln(stdout, "no forecast targets found")
		return exitSuccess
	}
	for _, ref := range refs {
		fmt.Fprintln(stdout, formatReference(ref))
	}
	return exitSuccess
}

// lifecycleFunc invokes a forecast.TargetRegistry provenance-only lifecycle
// method (Deactivate or Reactivate).
type lifecycleFunc func(ctx context.Context, registry forecast.TargetRegistry, sourceCapability, sourceReference string) (forecast.TargetReference, error)

// runTargetLifecycleCommand implements the shared shape of deactivate and
// reactivate: both take only --source-capability/--source-reference and
// differ solely in which TargetRegistry method they call and their help
// text.
func runTargetLifecycleCommand(args []string, stdout, stderr io.Writer, connect connectFunc, fsName string, printHelp func(io.Writer), act lifecycleFunc) int {
	fs := flag.NewFlagSet(fsName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	sourceCapability := fs.String("source-capability", "", "owning capability that registered this target")
	sourceReference := fs.String("source-reference", "", "capability-scoped identifier for this target")

	if status, handled := parseFlags(fs, args, stdout, stderr, printHelp); handled {
		return status
	}

	registry, closeRegistry, status, handled := connectOrReportError(connect, stderr)
	if handled {
		return status
	}
	defer closeRegistry()

	ref, err := act(context.Background(), registry, *sourceCapability, *sourceReference)
	if err != nil {
		return reportTargetError(stderr, err)
	}

	fmt.Fprintln(stdout, formatReference(ref))
	return exitSuccess
}

func runTargetDeactivate(args []string, stdout, stderr io.Writer, connect connectFunc) int {
	return runTargetLifecycleCommand(args, stdout, stderr, connect, "forecast target deactivate", printTargetDeactivateHelp,
		func(ctx context.Context, registry forecast.TargetRegistry, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
			return registry.Deactivate(ctx, sourceCapability, sourceReference)
		})
}

func runTargetReactivate(args []string, stdout, stderr io.Writer, connect connectFunc) int {
	return runTargetLifecycleCommand(args, stdout, stderr, connect, "forecast target reactivate", printTargetReactivateHelp,
		func(ctx context.Context, registry forecast.TargetRegistry, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
			return registry.Reactivate(ctx, sourceCapability, sourceReference)
		})
}

// parseState maps the --state flag to TargetRegistry.List's includeInactive
// parameter, the only two documented values (SPEC.md).
func parseState(state string) (includeInactive bool, err error) {
	switch state {
	case "active":
		return false, nil
	case "all":
		return true, nil
	default:
		return false, fmt.Errorf("--state must be %q or %q, got %q", "active", "all", state)
	}
}

// parseFlags parses args with fs, then rejects any leftover positional
// argument (every documented forecast target command takes flags only).
// --help maps to a successful help print; any other parse failure or
// leftover argument maps to a usage error. handled reports whether the
// caller should return status immediately without proceeding.
func parseFlags(fs *flag.FlagSet, args []string, stdout, stderr io.Writer, printHelp func(io.Writer)) (status int, handled bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(stdout)
			return exitSuccess, true
		}
		fmt.Fprintf(stderr, "error: %v\n", err)
		printHelp(stderr)
		return exitUsage, true
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "error: unexpected argument %q\n", fs.Arg(0))
		printHelp(stderr)
		return exitUsage, true
	}
	return exitSuccess, false
}

// connectOrReportError opens a registry via connect, reporting a usage error
// and leaving registry/closeRegistry nil on failure. handled mirrors
// parseFlags's early-return idiom.
func connectOrReportError(connect connectFunc, stderr io.Writer) (registry forecast.TargetRegistry, closeRegistry func(), status int, handled bool) {
	registry, closeRegistry, err := connect()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return nil, nil, exitUsage, true
	}
	return registry, closeRegistry, exitSuccess, false
}

// reportTargetError classifies a forecast.TargetRegistry failure into the
// documented exit statuses. A validation rejection and an unknown-reference
// rejection are both safe caller-input problems shown verbatim (neither can
// carry a credential or connection string); any other error (including a
// rare concurrent-move conflict from Register) is a database/operational
// failure and is never shown verbatim, so a raw connection string or
// internal detail cannot reach stderr.
func reportTargetError(stderr io.Writer, err error) int {
	var validationErr forecast.TargetValidationError
	switch {
	case errors.As(err, &validationErr):
		fmt.Fprintf(stderr, "error: %v\n", validationErr)
		return exitUsage
	case errors.Is(err, forecast.ErrTargetReferenceNotFound):
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	default:
		fmt.Fprintln(stderr, "error: forecast target operation failed")
		return exitFailure
	}
}

// formatReference renders one reference as a single safe, human-readable
// line: no field here is a credential or connection detail.
func formatReference(ref forecast.TargetReference) string {
	state := "inactive"
	if ref.Active() {
		state = "active"
	}
	validUntil := "-"
	if ref.ValidUntil != nil {
		validUntil = ref.ValidUntil.UTC().Format(time.RFC3339)
	}
	return fmt.Sprintf(
		"%s %s/%s revision=%d point=%f,%f valid_from=%s valid_until=%s",
		state, ref.SourceCapability, ref.SourceReference, ref.Revision,
		ref.Point.Latitude, ref.Point.Longitude,
		ref.ValidFrom.UTC().Format(time.RFC3339), validUntil,
	)
}

// connectPostgresRegistry is the production connectFunc: it loads
// database-only configuration and opens a PostgreSQL pool, never a
// MeteoSIX credential. On failure it returns a safe error that never
// contains DATABASE_URL's content.
func connectPostgresRegistry() (forecast.TargetRegistry, func(), error) {
	cfg, err := config.LoadDatabase()
	if err != nil {
		return nil, nil, err
	}

	pool, err := pgxpool.New(context.Background(), cfg.URL)
	if err != nil {
		return nil, nil, errors.New("connect to the forecast database: invalid configuration")
	}

	return forecastpostgres.NewTargetRegistry(pool), pool.Close, nil
}
