package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

var (
	errInspectMissingFlags  = errors.New("--route-id and --revision are required")
	errInvalidRouteIDUUID   = errors.New("invalid route-id UUID")
	errInvalidInspectRevNum = errors.New("revision number must be between 1 and 2147483647")
)

type inspectArgs struct {
	routeID  uuid.UUID
	revision int
}

func runInspect(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
	connect connectFunc,
) int {
	parsed, err := parseInspectArgs(args)
	if err != nil {
		return reportInspectArgError(stdout, stderr, err)
	}

	return executeInspect(ctx, stdout, stderr, connect, parsed.routeID, parsed.revision)
}

func parseInspectArgs(args []string) (inspectArgs, error) {
	fs := flag.NewFlagSet("admin route inspect", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var routeIDStr, revStr string
	fs.StringVar(&routeIDStr, "route-id", "", "route UUID")
	fs.StringVar(&revStr, "revision", "", "revision number")

	if err := fs.Parse(args); err != nil {
		return inspectArgs{}, err
	}
	if fs.NArg() > 0 {
		return inspectArgs{}, errPositionalArgs
	}
	if routeIDStr == "" || revStr == "" {
		return inspectArgs{}, errInspectMissingFlags
	}

	routeID, err := uuid.Parse(routeIDStr)
	if err != nil {
		return inspectArgs{}, errInvalidRouteIDUUID
	}

	revNum, err := strconv.ParseInt(revStr, 10, 64)
	if err != nil || revNum <= 0 || revNum > math.MaxInt32 {
		return inspectArgs{}, errInvalidInspectRevNum
	}

	return inspectArgs{routeID: routeID, revision: int(revNum)}, nil
}

func reportInspectArgError(stdout, stderr io.Writer, err error) int {
	if errors.Is(err, flag.ErrHelp) {
		printInspectHelp(stdout)
		return 0
	}
	if errors.Is(err, errInvalidRouteIDUUID) || errors.Is(err, errInvalidInspectRevNum) {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	fmt.Fprintf(stderr, "error: %v\n", err)
	printInspectHelp(stderr)
	return 2
}

func executeInspect(
	ctx context.Context,
	stdout, stderr io.Writer,
	connect connectFunc,
	routeID uuid.UUID,
	revision int,
) int {
	uc, closeDB, err := connect(ctx)
	if err != nil {
		return handleConnectError(stderr, err)
	}
	defer closeDB()

	draft, err := uc.Get(ctx, routeID, revision)
	if err != nil {
		return handleInspectError(stderr, err)
	}

	writeDraftSummary(stdout, draft)
	return 0
}

func handleInspectError(stderr io.Writer, err error) int {
	if errors.Is(err, drafts.ErrNotFound) {
		fmt.Fprintf(stderr, "error: %v\n", drafts.ErrNotFound)
		return 2
	}
	if errors.Is(err, drafts.ErrInvalidRevisionNumber) {
		fmt.Fprintf(stderr, "error: %v\n", drafts.ErrInvalidRevisionNumber)
		return 2
	}
	fmt.Fprintf(stderr, "error: could not read route draft\n")
	return 1
}

func writeDraftSummary(w io.Writer, draft drafts.Draft) {
	fmt.Fprintf(w, "route_id: %s\n", draft.RouteID)
	fmt.Fprintf(w, "revision_id: %d\n", draft.RevisionID)
	fmt.Fprintf(w, "revision_number: %d\n", draft.RevisionNumber)
	fmt.Fprintf(w, "status: draft\n")
	fmt.Fprintf(w, "source: %s\n", escapeControlCharacters(draft.Source))
	fmt.Fprintf(w, "distance_m: %.1f\n", draft.DistanceMeters)
	if draft.CalculatedAscentMeters != nil {
		fmt.Fprintf(w, "calculated_ascent_m: %.1f\n", *draft.CalculatedAscentMeters)
	} else {
		fmt.Fprintf(w, "calculated_ascent_m: absent\n")
	}
	fmt.Fprintf(w, "track_points: %d\n", len(draft.Track))
	fmt.Fprintf(w, "created_at: %s\n", draft.CreatedAt.UTC().Format(time.RFC3339))
}

func escapeControlCharacters(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}
