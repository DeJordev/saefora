package health

import (
	"context"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
)

const (
	cacheControlNoStore = "no-store"
	readinessTimeout    = 2 * time.Second
)

// Handler implements the generated strict health endpoint interface.
type Handler struct {
	service Service
}

// NewHandler creates a strict health handler using checker for readiness.
func NewHandler(checker DependencyChecker) Handler {
	return Handler{service: NewService(checker)}
}

// GetLiveness reports that the API process is running without checking dependencies.
func (Handler) GetLiveness(context.Context, api.GetLivenessRequestObject) (api.GetLivenessResponseObject, error) {
	return api.GetLiveness200JSONResponse{
		Body: api.LiveHealth{Status: api.Live},
		Headers: api.GetLiveness200ResponseHeaders{
			CacheControl: cacheControlNoStore,
		},
	}, nil
}

// GetReadiness reports whether required dependencies are ready within two seconds.
func (h Handler) GetReadiness(ctx context.Context, _ api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	ctx, cancel := context.WithTimeout(ctx, readinessTimeout)
	defer cancel()

	if err := h.service.Ready(ctx); err != nil {
		return api.GetReadiness503JSONResponse{
			Body: api.UnavailableHealth{Status: api.Unavailable},
			Headers: api.GetReadiness503ResponseHeaders{
				CacheControl: cacheControlNoStore,
			},
		}, nil
	}

	return api.GetReadiness200JSONResponse{
		Body: api.ReadyHealth{Status: api.Ready},
		Headers: api.GetReadiness200ResponseHeaders{
			CacheControl: cacheControlNoStore,
		},
	}, nil
}
