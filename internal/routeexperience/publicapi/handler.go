package publicapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

const cacheControlNoStore = "no-store"

// evaluationBudget bounds route, evaluation, projection and signing work. The
// transport's write deadline separately bounds delivering the response.
const evaluationBudget = 5 * time.Second

// Evaluator evaluates the current publication of one route; evaluate.UseCase
// implements it.
type Evaluator interface {
	Evaluate(ctx context.Context, routeID uuid.UUID) (routeexperience.RouteEvaluation, error)
}

// Outcome classifies a successful answer for the transport. An error instead
// of an outcome means the transport's generic 500, or nothing at all for a
// caller that has gone.
type Outcome int

const (
	// Evaluated carries a projected, signed response.
	Evaluated Outcome = iota + 1
	// RouteNotFound means the route has no eligible publication, whatever
	// the reason.
	RouteNotFound
	// PublicationUnstable means the publication changed again during the
	// single retry; a later request may succeed.
	PublicationUnstable
)

// Handler presents route evaluations: it bounds the work, signs the
// evaluated publication and projects the pair onto the public contract.
type Handler struct {
	evaluator Evaluator
	signer    publicationtoken.Signer
	logger    *slog.Logger
}

// NewHandler returns a Handler that evaluates through evaluator, signs with
// signer and logs the failures it decides through logger.
func NewHandler(evaluator Evaluator, signer publicationtoken.Signer, logger *slog.Logger) Handler {
	return Handler{evaluator: evaluator, signer: signer, logger: logger}
}

// Evaluate answers routeID's evaluation within five seconds, or the caller's
// earlier deadline. It returns a response only for Evaluated, and only if the
// work was not interrupted after it completed. It logs an unstable
// publication and a temporary meteorological failure once, without causes or
// identities; the transport logs returned errors.
func (h Handler) Evaluate(ctx context.Context, routeID uuid.UUID) (Outcome, api.RouteEvaluationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, evaluationBudget)
	defer cancel()

	evaluation, err := h.evaluator.Evaluate(ctx, routeID)
	switch {
	case errors.Is(err, routeexperience.ErrRouteUnavailable):
		return RouteNotFound, api.RouteEvaluationResponse{}, nil
	case errors.Is(err, routeexperience.ErrPublicationChanged):
		h.logger.Warn("route publication changed during evaluation retry")
		return PublicationUnstable, api.RouteEvaluationResponse{}, nil
	case err != nil:
		return 0, api.RouteEvaluationResponse{}, err
	}

	response, err := h.present(evaluation)
	if err != nil {
		return 0, api.RouteEvaluationResponse{}, err
	}
	if err := interrupted(ctx); err != nil {
		return 0, api.RouteEvaluationResponse{}, err
	}
	if evaluation.Evaluation.Status == routeexperience.StatusTemporaryFailure {
		h.logger.Error("route forecast evaluation temporarily failed")
	}
	return Evaluated, response, nil
}

// GetRouteEvaluation answers the generated route evaluation operation from
// Evaluate: 200 with the evaluated pair, the documented 404 or 503, or an
// error for the transport's generic 500 or a disconnected caller.
func (h Handler) GetRouteEvaluation(ctx context.Context, request api.GetRouteEvaluationRequestObject) (api.GetRouteEvaluationResponseObject, error) {
	outcome, response, err := h.Evaluate(ctx, request.RouteId)
	if err != nil {
		return nil, err
	}
	switch outcome {
	case Evaluated:
		return api.GetRouteEvaluation200JSONResponse{
			Body:    response,
			Headers: api.GetRouteEvaluation200ResponseHeaders{CacheControl: cacheControlNoStore},
		}, nil
	case RouteNotFound:
		return api.GetRouteEvaluation404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{
			Body:    api.ApiError{Code: api.ApiErrorCodeNotFound},
			Headers: api.NotFoundResponseHeaders{CacheControl: cacheControlNoStore},
		}}, nil
	case PublicationUnstable:
		return api.GetRouteEvaluation503JSONResponse{
			Body:    api.UnavailableHealth{Status: api.Unavailable},
			Headers: api.GetRouteEvaluation503ResponseHeaders{CacheControl: cacheControlNoStore},
		}, nil
	default:
		return nil, fmt.Errorf("unknown route evaluation outcome %d", outcome)
	}
}

func (h Handler) present(evaluation routeexperience.RouteEvaluation) (api.RouteEvaluationResponse, error) {
	token, err := h.signer.Token(evaluation.Route.ID, evaluation.RevisionID)
	if err != nil {
		return api.RouteEvaluationResponse{}, fmt.Errorf("sign route publication: %w", err)
	}
	return Response(evaluation, token)
}

// interrupted reports a cancelled caller or an expired deadline, so completed
// work is not answered after either.
func interrupted(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("route evaluation interrupted: %w", err)
	}
	return nil
}
