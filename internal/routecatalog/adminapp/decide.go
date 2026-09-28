package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

const decisionFallback = "could not record editorial decision; inspect the revision before retrying"

var decisionFailures = []safeFailure{
	{review.ErrInvalidInput, 2, "invalid editorial decision input"},
	{review.ErrNotFound, 2, "route revision not found"},
	{review.ErrWrongState, 2, "route revision state does not allow this decision"},
	{review.ErrPublished, 2, "route revision is published"},
	{review.ErrConsumed, 2, "route revision was resolved into another route"},
	{review.ErrConflict, 2, "a conflicting editorial decision is already recorded; inspect the revision before retrying"},
	{review.ErrCorruptData, 1, "stored route revision data is corrupt"},
}

// runValidate rechecks every gate for a draft at the current UTC instant
// and freezes it as validated, optionally with a manual boundary finding.
func runValidate(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newDecisionFlagSet("validate")
	var findingPath string
	fs.set.StringVar(&findingPath, "finding", "", "local JSON manual boundary finding")
	target, err := fs.parse(args)
	if err != nil {
		return reportArgError(stdout, stderr, err, printValidateHelp)
	}
	in := review.ValidateInput{RouteID: target.routeID, RevisionNumber: target.revision, Actor: fs.actor}
	if findingPath != "" {
		if in.ManualFinding, err = readManualFinding(findingPath); err != nil {
			fmt.Fprintf(stderr, "error: --finding: %v\n", err)
			return 2
		}
	}
	return decide(ctx, stdout, stderr, connect, func(svc services) (review.Result, error) {
		in.DecidedAt = svc.now().UTC()
		return svc.review.Validate(ctx, in)
	})
}

// runApprove rechecks a validated revision and its stored finding at the
// current UTC instant and approves it privately; nothing is published.
func runApprove(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newDecisionFlagSet("approve")
	target, err := fs.parse(args)
	if err != nil {
		return reportArgError(stdout, stderr, err, printApproveHelp)
	}
	return decide(ctx, stdout, stderr, connect, func(svc services) (review.Result, error) {
		return svc.review.Approve(ctx, review.ApproveInput{
			RouteID: target.routeID, RevisionNumber: target.revision, Actor: fs.actor, DecidedAt: svc.now().UTC(),
		})
	})
}

// decide opens the database, records one decision and reports its outcome.
// Blockers go to stderr with status 2, so stdout carries only committed
// decisions.
func decide(
	ctx context.Context,
	stdout, stderr io.Writer,
	connect connectFunc,
	record func(services) (review.Result, error),
) int {
	return withServices(ctx, stderr, connect, func(svc services) int {
		result, err := record(svc)
		return reportDecision(stdout, stderr, result, err)
	})
}

func reportDecision(stdout, stderr io.Writer, result review.Result, err error) int {
	var blocked *review.BlockedError
	if errors.As(err, &blocked) {
		fmt.Fprintln(stderr, "error: route revision has unresolved blockers; no decision was recorded")
		writeBlockers(stderr, blocked.Blockers)
		return 2
	}
	if err != nil {
		return reportFailure(stderr, err, decisionFailures, decisionFallback)
	}
	fmt.Fprintf(stdout, "route_id: %s\nrevision_number: %d\nstate: %s\ndecision_id: %d\n",
		result.RouteID, result.RevisionNumber, escapeControlCharacters(string(result.State)), result.DecisionID)
	return 0
}
