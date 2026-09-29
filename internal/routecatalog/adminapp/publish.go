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
	{publication.ErrConflict, 2, "another route revision is already public; this revision's forecast targets remain staged privately"},
	{staging.ErrCorruptData, 1, "stored route target staging data is corrupt"},
	{publication.ErrCorruptData, 1, "stored route publication data is corrupt"},
}

// runPublish stages approved targets and publishes the first revision. A
// repeated command confirms the original decision without restaging it.
func runPublish(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newDecisionFlagSet("publish")
	target, err := fs.parse(args)
	if err != nil {
		return reportArgError(stdout, stderr, err, printPublishHelp)
	}
	return withServices(ctx, stderr, connect, func(svc services) int {
		_, err := svc.staging.Stage(ctx, staging.StageInput{RouteID: target.routeID, RevisionNumber: target.revision})
		if err != nil && !errors.Is(err, staging.ErrPublished) {
			return reportFailure(stderr, err, publishFailures, "could not stage route targets; repeat the command to retry")
		}
		result, err := svc.publication.Promote(ctx, publication.PromoteInput{
			RouteID: target.routeID, RevisionNumber: target.revision, Actor: fs.actor,
		})
		if err != nil {
			return reportFailure(stderr, err, publishFailures, "could not publish route; repeat the command to confirm or retry")
		}
		fmt.Fprintf(stdout, "route_id: %s\nrevision_number: %d\nstate: published\ndecision_id: %d\n", result.RouteID, result.RevisionNumber, result.Decision.ID)
		for _, stagedTarget := range result.Targets {
			fmt.Fprintf(stdout, "target_revision_id: %d\n", stagedTarget.TargetRevision)
		}
		return 0
	})
}
