package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

var (
	errMissingReason = errors.New("--reason is required at least once")
	errBlankReason   = errors.New("--reason must not be blank")
)

// reasonList collects repeated --reason values in command-line order.
type reasonList []string

func (r *reasonList) String() string { return fmt.Sprintf("%d reasons", len(*r)) }

func (r *reasonList) Set(value string) error {
	*r = append(*r, value)
	return nil
}

// runReject records ordered, actionable reasons against a draft or validated
// revision at the current UTC instant. Reasons are never echoed.
func runReject(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newDecisionFlagSet("reject")
	var reasons reasonList
	fs.set.Var(&reasons, "reason", "actionable rejection reason (repeatable)")
	target, err := fs.parse(args)
	if err == nil {
		err = checkReasons(reasons)
	}
	if err != nil {
		return reportArgError(stdout, stderr, err, printRejectHelp)
	}
	return decide(ctx, stdout, stderr, connect, func(svc services) (review.Result, error) {
		return svc.review.Reject(ctx, review.RejectInput{
			RouteID: target.routeID, RevisionNumber: target.revision, Actor: fs.actor,
			DecidedAt: svc.now().UTC(), Reasons: reasons,
		})
	})
}

func checkReasons(reasons reasonList) error {
	if len(reasons) == 0 {
		return errMissingReason
	}
	for _, reason := range reasons {
		if strings.TrimSpace(reason) == "" {
			return errBlankReason
		}
	}
	return nil
}

// runCorrect prepares a new private draft from a rejected revision, leaving
// the rejected revision and its decision intact.
func runCorrect(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	target, err := newRevisionFlagSet("correct").parse(args)
	if err != nil {
		return reportArgError(stdout, stderr, err, printCorrectHelp)
	}

	svc, closeDB, err := connect(ctx)
	if err != nil {
		return handleConnectError(stderr, err)
	}
	defer closeDB()

	correction, err := svc.review.Correct(ctx, review.CorrectInput{RouteID: target.routeID, RevisionNumber: target.revision})
	if err != nil {
		return reportFailure(stderr, err, decisionFailures, "could not prepare the correction draft; inspect the route before retrying")
	}
	fmt.Fprintf(stdout, "route_id: %s\nsource_revision_number: %d\nrevision_number: %d\nstate: draft\n",
		correction.RouteID, correction.SourceRevisionNumber, correction.RevisionNumber)
	return 0
}
