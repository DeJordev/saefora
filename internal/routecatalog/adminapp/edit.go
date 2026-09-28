package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

var errMissingEditFile = errors.New("--file is required")

var editFailures = append([]safeFailure{
	{drafts.ErrNotFound, 2, "route revision not found"},
	{drafts.ErrInvalidRevisionNumber, 2, "route revision not found"},
	{drafts.ErrNotEditable, 2, "route revision is not editable in its current state"},
}, editorialRuleFailures(
	drafts.ErrBlankSource, drafts.ErrBlankField, drafts.ErrInvalidStatus,
	drafts.ErrInvalidPointCount, drafts.ErrInvalidPointOrder, drafts.ErrPointIndexOutOfRange,
	drafts.ErrInvalidAltitude, drafts.ErrInvalidAscent, drafts.ErrInvalidDuration,
)...)

// editorialRuleFailures reports each drafts rule violation with its own
// message, which is a fixed sentinel text that never quotes a value.
func editorialRuleFailures(rules ...error) []safeFailure {
	failures := make([]safeFailure, len(rules))
	for i, rule := range rules {
		failures[i] = safeFailure{rule, 2, rule.Error()}
	}
	return failures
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

	return withServices(ctx, stderr, connect, func(svc services) int {
		draft, err := svc.drafts.Edit(ctx, input)
		if err != nil {
			return reportFailure(stderr, err, editFailures, "could not save route edit")
		}
		fmt.Fprintf(stdout, "route_id: %s\nrevision_id: %d\nrevision_number: %d\nstate: draft\n",
			draft.RouteID, draft.RevisionID, draft.RevisionNumber)
		return 0
	})
}
