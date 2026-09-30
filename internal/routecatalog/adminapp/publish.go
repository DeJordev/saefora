package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

var publishFailures = []safeFailure{
	{staging.ErrInvalidInput, 2, "invalid route publication input"},
	{publication.ErrInvalidInput, 2, "invalid route publication input"},
	{staging.ErrNotFound, 2, "route revision not found"},
	{publication.ErrNotFound, 2, "route revision not found"},
	{staging.ErrWrongState, 2, "route revision cannot be published in its current state"},
	{staging.ErrClosed, 2, "route revision staging is closed"},
	{staging.ErrPermissionExpired, 2, "route publication permission has expired"},
	{publication.ErrPermissionExpired, 2, "route publication permission has expired"},
	{publication.ErrStagingClosed, 2, "route revision staging is closed"},
	{publication.ErrWrongState, 2, "route revision cannot be published in its current state"},
	// Staging succeeded before promotion found the conflict, so the operator
	// learns that the revision's targets stay registered.
	{publication.ErrConflict, 2, "route publication state changed during publication; this revision's forecast targets remain staged privately"},
	{staging.ErrCorruptData, 1, "stored route target staging data is corrupt"},
	{publication.ErrCorruptData, 1, "stored route publication data is corrupt"},
}

// runPublish observes the route, stages the approved revision's targets and
// publishes it: first publication, replacement or restoration. A repeated
// command confirms the original decision without restaging it and resumes
// any pending retirement of the replaced revision's references.
func runPublish(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newDecisionFlagSet("publish")
	target, err := fs.parse(args)
	if err != nil {
		return reportArgError(stdout, stderr, err, printPublishHelp)
	}
	return withServices(ctx, stderr, connect, func(svc services) int {
		observed, err := svc.publication.Observe(ctx, target.routeID)
		if err != nil {
			return reportFailure(stderr, err, publishFailures, "could not read route publication state; repeat the command to retry")
		}
		_, err = svc.staging.Stage(ctx, staging.StageInput{RouteID: target.routeID, RevisionNumber: target.revision})
		if err != nil && !errors.Is(err, staging.ErrPublished) {
			return reportFailure(stderr, err, publishFailures, "could not stage route targets; repeat the command to retry")
		}
		result, err := svc.publication.Promote(ctx, publication.PromoteInput{
			RouteID: target.routeID, RevisionNumber: target.revision, Actor: fs.actor, Observed: observed,
		})
		if err != nil && !errors.Is(err, publication.ErrRetirementPending) {
			return reportFailure(stderr, err, publishFailures, "could not publish route; repeat the command to confirm or retry")
		}
		printPublication(stdout, result)
		if err != nil {
			fmt.Fprintln(stderr, "warning: forecast target retirement of the replaced revision is pending; repeat the command to retry")
		}
		return 0
	})
}

// printPublication writes a committed publication without private data.
func printPublication(w io.Writer, result publication.Result) {
	fmt.Fprintf(w, "route_id: %s\nrevision_number: %d\nstate: published\ndecision_id: %d\n", result.RouteID, result.RevisionNumber, result.Decision.ID)
	for _, stagedTarget := range result.Targets {
		fmt.Fprintf(w, "target_revision_id: %d\n", stagedTarget.TargetRevision)
	}
	if result.Replaced == nil {
		return
	}
	fmt.Fprintf(w, "replaced_revision_number: %d\nreplaced_target_retirement: %s\n", result.Replaced.RevisionNumber, retirementLabel(result.Replaced.Retired))
}

// retirementLabel names the state of a revision's forecast target retirement.
func retirementLabel(retired bool) string {
	if retired {
		return "retired"
	}
	return "pending"
}
