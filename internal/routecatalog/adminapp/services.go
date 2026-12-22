package adminapp

import (
	"context"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/reconcile"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/territory"
)

// services is the set of route-catalog use cases one command may operate.
// Every service shares the single database resource that the command's
// connectFunc opened, and now supplies decision and evaluation instants.
type services struct {
	drafts      draftService
	readiness   readinessService
	duplicates  duplicateService
	review      reviewService
	staging     stagingService
	publication publicationService
	reconcile   reconcileService
	territory   territoryService
	now         func() time.Time
}

type stagingService interface {
	Stage(ctx context.Context, input staging.StageInput) (staging.Result, error)
}

type publicationService interface {
	Observe(ctx context.Context, routeID uuid.UUID) (publication.RouteState, error)
	Promote(ctx context.Context, input publication.PromoteInput) (publication.Result, error)
	Withdraw(ctx context.Context, input publication.WithdrawInput) (publication.WithdrawResult, error)
	LiftSyncBlock(ctx context.Context, input publication.LiftSyncBlockInput) (publication.LiftSyncBlockResult, error)
}

type reconcileService interface {
	Run(ctx context.Context, limit int) (reconcile.Report, error)
}

type territoryService interface {
	Assign(ctx context.Context, limit int) (territory.Report, error)
}

// connectFunc opens the command's database resource and returns the services
// bound to it with the function that releases it.
type connectFunc func(ctx context.Context) (services, func(), error)

// withServices opens the command's database resource, runs command with its
// services and releases the resource. A connection failure is reported and
// command never runs.
func withServices(ctx context.Context, stderr io.Writer, connect connectFunc, command func(services) int) int {
	svc, closeDB, err := connect(ctx)
	if err != nil {
		return handleConnectError(stderr, err)
	}
	defer closeDB()
	return command(svc)
}

type draftService interface {
	Import(ctx context.Context, input drafts.ImportInput) (drafts.ImportResult, error)
	Get(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.Draft, error)
	Edit(ctx context.Context, input drafts.EditInput) (drafts.Draft, error)
}

type readinessService interface {
	ValidateReadiness(ctx context.Context, input readiness.Input) (readiness.Report, error)
}

type duplicateService interface {
	Detect(ctx context.Context, routeID uuid.UUID, revisionNumber int) (duplicates.DetectionReport, error)
	Resolve(ctx context.Context, input duplicates.ResolutionInput) (duplicates.ResolutionResult, error)
}

type reviewService interface {
	Validate(ctx context.Context, in review.ValidateInput) (review.Result, error)
	Approve(ctx context.Context, in review.ApproveInput) (review.Result, error)
	Reject(ctx context.Context, in review.RejectInput) (review.Result, error)
	Correct(ctx context.Context, in review.CorrectInput) (review.Correction, error)
}
