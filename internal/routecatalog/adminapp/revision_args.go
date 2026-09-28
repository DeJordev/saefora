package adminapp

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

var (
	errMissingRevisionFlags = errors.New("--route-id and --revision are required")
	errMissingActor         = errors.New("--actor is required")
	errBlankActor           = errors.New("--actor must not be blank")
)

// revisionTarget identifies the exact route revision a command acts on.
type revisionTarget struct {
	routeID  uuid.UUID
	revision int
}

// revisionFlagSet is a command flag set that always addresses one revision.
// Commands register their own flags on set before parsing.
type revisionFlagSet struct {
	set      *flag.FlagSet
	routeID  string
	revision string

	requiresActor bool
	actor         string
}

func newRevisionFlagSet(command string) *revisionFlagSet {
	fs := &revisionFlagSet{set: flag.NewFlagSet("admin route "+command, flag.ContinueOnError)}
	fs.set.SetOutput(io.Discard)
	fs.set.StringVar(&fs.routeID, "route-id", "", "route UUID")
	fs.set.StringVar(&fs.revision, "revision", "", "revision number")
	return fs
}

// newDecisionFlagSet is a revision flag set that also requires the nonblank
// --actor recorded with an audited decision.
func newDecisionFlagSet(command string) *revisionFlagSet {
	fs := newRevisionFlagSet(command)
	fs.requiresActor = true
	fs.set.StringVar(&fs.actor, "actor", "", "editor recorded with the decision")
	return fs
}

// parse parses args and returns the addressed revision. Command-specific
// flags are validated by the caller afterwards.
func (fs *revisionFlagSet) parse(args []string) (revisionTarget, error) {
	if err := fs.set.Parse(args); err != nil {
		return revisionTarget{}, err
	}
	if fs.set.NArg() > 0 {
		return revisionTarget{}, errPositionalArgs
	}
	if fs.routeID == "" || fs.revision == "" {
		return revisionTarget{}, errMissingRevisionFlags
	}
	routeID, err := uuid.Parse(fs.routeID)
	if err != nil {
		return revisionTarget{}, errInvalidRouteIDUUID
	}
	number, err := strconv.ParseInt(fs.revision, 10, 64)
	if err != nil || number <= 0 || number > math.MaxInt32 {
		return revisionTarget{}, errInvalidRevisionNumber
	}
	if err := fs.checkActor(); err != nil {
		return revisionTarget{}, err
	}
	return revisionTarget{routeID: routeID, revision: int(number)}, nil
}

func (fs *revisionFlagSet) checkActor() error {
	switch {
	case !fs.requiresActor:
		return nil
	case fs.actor == "":
		return errMissingActor
	case strings.TrimSpace(fs.actor) == "":
		return errBlankActor
	default:
		return nil
	}
}

// reportArgError prints requested help to stdout with status 0, or the error
// and the command's usage to stderr with status 2.
func reportArgError(stdout, stderr io.Writer, err error, help func(io.Writer)) int {
	if errors.Is(err, flag.ErrHelp) {
		help(stdout)
		return 0
	}
	fmt.Fprintf(stderr, "error: %s\n", escapeControlCharacters(err.Error()))
	help(stderr)
	return 2
}
