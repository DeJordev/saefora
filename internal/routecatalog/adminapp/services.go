package adminapp

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

// services is the set of route-catalog use cases one command may operate.
// Every service shares the single database resource that the command's
// connectFunc opened, and now supplies decision and evaluation instants.
type services struct {
	drafts     draftService
	readiness  readinessService
	duplicates duplicateService
	now        func() time.Time
}

// connectFunc opens the command's database resource and returns the services
// bound to it with the function that releases it.
type connectFunc func(ctx context.Context) (services, func(), error)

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
