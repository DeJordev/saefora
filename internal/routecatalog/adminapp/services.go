package adminapp

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

// services is the set of route-catalog use cases one command may operate.
// Every service shares the single database resource that the command's
// connectFunc opened, and now supplies decision and evaluation instants.
type services struct {
	drafts draftService
	now    func() time.Time
}

// connectFunc opens the command's database resource and returns the services
// bound to it with the function that releases it.
type connectFunc func(ctx context.Context) (services, func(), error)

type draftService interface {
	Import(ctx context.Context, input drafts.ImportInput) (drafts.ImportResult, error)
	Get(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.Draft, error)
}
