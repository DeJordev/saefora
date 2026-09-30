package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

var (
	errMissingWithdrawReason = errors.New("--reason is required")
	errBlankWithdrawReason   = errors.New("--reason must not be blank")
)

var withdrawFailures = []safeFailure{
	{publication.ErrInvalidInput, 2, "invalid route withdrawal input"},
	{publication.ErrNotFound, 2, "route revision not found"},
	{publication.ErrWrongState, 2, "route revision is not public and cannot be withdrawn"},
	{publication.ErrConflict, 2, "public revision changed; inspect the route before retrying"},
	{publication.ErrCorruptData, 1, "stored route publication data is corrupt"},
}

// runWithdraw withdraws the route's public revision, recording the actor and
// the administrative reason at the current instant, then retires that
// revision's forecast target references. A committed withdrawal whose
// retirement stays pending is a success with a warning; repeating the command
// resumes it. The reason is stored in the audit and never echoed.
func runWithdraw(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newDecisionFlagSet("withdraw")
	var reason string
	fs.set.StringVar(&reason, "reason", "", "administrative reason recorded with the withdrawal")
	target, err := fs.parse(args)
	if err == nil {
		err = checkWithdrawReason(reason)
	}
	if err != nil {
		return reportArgError(stdout, stderr, err, printWithdrawHelp)
	}
	return withServices(ctx, stderr, connect, func(svc services) int {
		result, err := svc.publication.Withdraw(ctx, publication.WithdrawInput{
			RouteID: target.routeID, RevisionNumber: target.revision, Actor: fs.actor, Reason: reason,
		})
		if err != nil && !errors.Is(err, publication.ErrRetirementPending) {
			return reportFailure(stderr, err, withdrawFailures, "could not withdraw route; repeat the command to confirm or retry")
		}
		printWithdrawal(stdout, result)
		if err != nil {
			fmt.Fprintln(stderr, "warning: forecast target retirement of the withdrawn revision is pending; repeat the command to retry")
		}
		return 0
	})
}

func checkWithdrawReason(reason string) error {
	switch {
	case reason == "":
		return errMissingWithdrawReason
	case strings.TrimSpace(reason) == "":
		return errBlankWithdrawReason
	default:
		return nil
	}
}

// printWithdrawal writes a committed withdrawal without private data.
func printWithdrawal(w io.Writer, result publication.WithdrawResult) {
	retirement := "pending"
	if result.Retired {
		retirement = "retired"
	}
	fmt.Fprintf(w, "route_id: %s\nrevision_number: %d\nstate: withdrawn\ndecision_id: %d\ntarget_retirement: %s\n",
		result.RouteID, result.RevisionNumber, result.Decision.ID, retirement)
}
