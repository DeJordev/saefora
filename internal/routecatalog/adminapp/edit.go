package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

var errMissingEditFile = errors.New("--file is required")

var editFailures = []safeFailure{
	{drafts.ErrNotFound, 2, "route revision not found"},
	{drafts.ErrInvalidRevisionNumber, 2, "route revision not found"},
	{drafts.ErrNotEditable, 2, "route revision is not editable in its current state"},
	{drafts.ErrBlankSource, 2, drafts.ErrBlankSource.Error()},
	{drafts.ErrBlankField, 2, drafts.ErrBlankField.Error()},
	{drafts.ErrInvalidStatus, 2, drafts.ErrInvalidStatus.Error()},
	{drafts.ErrInvalidPointCount, 2, drafts.ErrInvalidPointCount.Error()},
	{drafts.ErrInvalidPointOrder, 2, drafts.ErrInvalidPointOrder.Error()},
	{drafts.ErrPointIndexOutOfRange, 2, drafts.ErrPointIndexOutOfRange.Error()},
	{drafts.ErrInvalidAltitude, 2, drafts.ErrInvalidAltitude.Error()},
	{drafts.ErrInvalidAscent, 2, drafts.ErrInvalidAscent.Error()},
	{drafts.ErrInvalidDuration, 2, drafts.ErrInvalidDuration.Error()},
}

// runEdit applies one partial editorial update. A draft is edited in place;
// validated or approved content yields a new linked draft, whose identity is
// reported. No editorial value is printed.
func runEdit(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newRevisionFlagSet("edit")
	var path string
	fs.set.StringVar(&path, "file", "", "local JSON editorial patch")
	target, err := fs.parse(args)
	if err == nil && path == "" {
		err = errMissingEditFile
	}
	if err != nil {
		return reportArgError(stdout, stderr, err, printEditHelp)
	}

	input, err := readEditPatch(path)
	if err != nil {
		fmt.Fprintf(stderr, "error: --file: %v\n", err)
		return 2
	}
	input.RouteID, input.RevisionNumber = target.routeID, target.revision

	svc, closeDB, err := connect(ctx)
	if err != nil {
		return handleConnectError(stderr, err)
	}
	defer closeDB()

	draft, err := svc.drafts.Edit(ctx, input)
	if err != nil {
		return reportFailure(stderr, err, editFailures, "could not save route edit")
	}
	fmt.Fprintf(stdout, "route_id: %s\nrevision_id: %d\nrevision_number: %d\nstate: draft\n",
		draft.RouteID, draft.RevisionID, draft.RevisionNumber)
	return 0
}
