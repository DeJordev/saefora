package adminapp

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

var liftSyncBlockFailures = []safeFailure{
	{publication.ErrInvalidInput, 2, "invalid republication block lift input"},
	{publication.ErrNotFound, 2, "route revision not found"},
	{publication.ErrNoSyncBlock, 2, "route revision has no manual republication block"},
	{publication.ErrCorruptData, 1, "stored route publication data is corrupt"},
}

func runLiftSyncBlock(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newDecisionFlagSet("lift-sync-block")
	var reason string
	fs.set.StringVar(&reason, "reason", "", "administrative reason recorded with the lift")
	target, err := fs.parse(args)
	if err == nil {
		err = checkWithdrawReason(reason)
	}
	if err != nil {
		return reportArgError(stdout, stderr, err, printLiftSyncBlockHelp)
	}
	return withServices(ctx, stderr, connect, func(svc services) int {
		result, err := svc.publication.LiftSyncBlock(ctx, publication.LiftSyncBlockInput{
			RouteID: target.routeID, RevisionNumber: target.revision, Actor: fs.actor, Reason: reason,
		})
		if err != nil {
			return reportFailure(stderr, err, liftSyncBlockFailures, "could not lift republication block; repeat the command to confirm or retry")
		}
		fmt.Fprintf(stdout, "route_id: %s\nrevision_number: %d\nsync_block: lifted\nlifted_at: %s\nlifted_through_revision: %d\n",
			result.RouteID, result.RevisionNumber, result.LiftedAt.UTC().Format(time.RFC3339Nano), result.ThroughRevision)
		return 0
	})
}
