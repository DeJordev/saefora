package health

import (
	"context"
	"encoding/json"
	"net/http"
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

// NewHTTPHandler adapts a generated strict handler to the API HTTP routes.
func NewHTTPHandler(handler api.StrictServerInterface) http.Handler {
	strictHandler := api.NewStrictHandlerWithOptions(handler, nil, api.StrictHTTPServerOptions{
		ResponseErrorHandlerFunc: writeInternalError,
	})
	return api.Handler(strictHandler)
}

func writeInternalError(w http.ResponseWriter, _ *http.Request, _ error) {
	w.Header().Set("Cache-Control", cacheControlNoStore)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(api.ErrorHealth{Status: api.Error})
}
