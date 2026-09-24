// Package adminapp implements the "admin forecast" command surface over
// forecast-core's tested use cases (targets.TargetRegistry and
// operations.StatusReader). cmd/admin stays a thin dispatcher; this package
// owns forecast-specific argument parsing, database resource lifecycle and
// safe output formatting.
package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	"github.com/DeJordev/saefora/internal/forecast/targets"
)

// Exit statuses: help exits 0, invalid arguments or configuration exit 2,
// and operational failure exits 1.
const (
	exitSuccess = 0
	exitFailure = 1
	exitUsage   = 2
)

// connectFunc opens the resources a target subcommand needs and returns a
// registry plus a function that releases them, or a safe configuration error.
// Run supplies connectPostgresRegistry; tests substitute a database-free
// fake.
type connectFunc func() (targets.TargetRegistry, func(), error)

// connectors holds the connection seam of each command family. Only the
// invoked command connects, so an invocation opens at most one pool.
type connectors struct {
	targets connectFunc
	status  connectStatusFunc
	point   connectPointFunc
}

// Run executes an "admin forecast" invocation and returns the process exit
// status. args holds everything after "forecast" (cmd/admin strips that
// token before calling Run) — e.g. ["target", "list", "--state", "all"].
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return dispatchContext(ctx, args, stdout, stderr, connectors{targets: connectPostgresRegistry, status: connectPostgresStatus,
		point: func(ctx context.Context) (pointQueryer, func(), error) {
			return connectPostgresPoint(ctx, meteosix.OfficialNumericEndpoint, meteosix.OfficialSolarEndpoint, &http.Client{Timeout: 30 * time.Second})
		}})
}

func dispatch(args []string, stdout, stderr io.Writer, connect connectors) int {
	return dispatchContext(context.Background(), args, stdout, stderr, connect)
}

func dispatchContext(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectors) int {
	if len(args) == 0 || args[0] == "--help" {
		printForecastHelp(stdout)
		return exitSuccess
	}
	if args[0] == "status" {
		return runStatus(ctx, args[1:], stdout, stderr, connect.status)
	}
	if args[0] == "point" {
		return runPoint(ctx, args[1:], stdout, stderr, connect.point)
	}
	if args[0] != "target" {
		fmt.Fprintf(stderr, "error: unsupported forecast command %q\n", args[0])
		printForecastHelp(stderr)
		return exitUsage
	}
	return dispatchTarget(ctx, args[1:], stdout, stderr, connect.targets)
}

func dispatchTarget(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	if len(args) == 0 || args[0] == "--help" {
		printTargetHelp(stdout)
		return exitSuccess
	}

	switch args[0] {
	case "register":
		return runTargetRegister(ctx, args[1:], stdout, stderr, connect)
	case "list":
		return runTargetList(ctx, args[1:], stdout, stderr, connect)
	case "deactivate":
		return runTargetDeactivate(ctx, args[1:], stdout, stderr, connect)
	case "reactivate":
		return runTargetReactivate(ctx, args[1:], stdout, stderr, connect)
	default:
		fmt.Fprintf(stderr, "error: unsupported forecast target command %q\n", args[0])
		printTargetHelp(stderr)
		return exitUsage
	}
}

func runTargetRegister(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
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
	ref, err := registry.Register(ctx, *sourceCapability, *sourceReference, point)
	if err != nil {
		return reportTargetError(stderr, err)
	}

	fmt.Fprintln(stdout, formatReference(ref))
	return exitSuccess
}

func runTargetList(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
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

	refs, err := registry.List(ctx, includeInactive)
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

// lifecycleFunc is a targets.TargetRegistry provenance-only lifecycle
// method (Deactivate or Reactivate) called as a method expression, with the
// receiver as its first argument.
type lifecycleFunc func(registry targets.TargetRegistry, ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error)

// runTargetLifecycleCommand implements the shared shape of deactivate and
// reactivate: both take only --source-capability/--source-reference and
// differ solely in which TargetRegistry method they call and their help
// text.
func runTargetLifecycleCommand(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc, fsName string, printHelp func(io.Writer), act lifecycleFunc) int {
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

	ref, err := act(registry, ctx, *sourceCapability, *sourceReference)
	if err != nil {
		return reportTargetError(stderr, err)
	}

	fmt.Fprintln(stdout, formatReference(ref))
	return exitSuccess
}

func runTargetDeactivate(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	return runTargetLifecycleCommand(ctx, args, stdout, stderr, connect, "forecast target deactivate", printTargetDeactivateHelp, targets.TargetRegistry.Deactivate)
}

func runTargetReactivate(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	return runTargetLifecycleCommand(ctx, args, stdout, stderr, connect, "forecast target reactivate", printTargetReactivateHelp, targets.TargetRegistry.Reactivate)
}

// parseState maps the --state flag to TargetRegistry.List's includeInactive
// parameter, whose supported values are active and all.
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
func connectOrReportError(connect connectFunc, stderr io.Writer) (registry targets.TargetRegistry, closeRegistry func(), status int, handled bool) {
	registry, closeRegistry, err := connect()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return nil, nil, exitUsage, true
	}
	return registry, closeRegistry, exitSuccess, false
}

// reportTargetError classifies a targets.TargetRegistry failure into the
// documented exit statuses. A validation rejection and an unknown-reference
// rejection are both safe caller-input problems shown verbatim (neither can
// carry a credential or connection string); any other error (including a
// rare concurrent-move conflict from Register) is a database/operational
// failure and is never shown verbatim, so a raw connection string or
// internal detail cannot reach stderr.
func reportTargetError(stderr io.Writer, err error) int {
	var validationErr forecast.TargetValidationError
	isSafeCallerInputError := errors.As(err, &validationErr) || errors.Is(err, forecast.ErrTargetReferenceNotFound)
	if isSafeCallerInputError {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	}
	fmt.Fprintln(stderr, "error: forecast target operation failed")
	return exitFailure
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
