package publicapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/consultationbudget"
	"github.com/DeJordev/saefora/internal/locationexperience/providerlimit"
)

const cacheControlNoStore = "no-store"

// evaluationSlots bounds the consultations one Handler runs at once.
const evaluationSlots = 16

// Evaluator consults one confirmed coordinate within the shared eight-second
// consultation budget; evaluate.UseCase implements it.
type Evaluator interface {
	Evaluate(ctx context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error)
}

// Handler answers the generated location evaluation operation. Its copies
// share one admission limit of sixteen concurrent consultations, so a
// composition constructs it once.
type Handler struct {
	evaluator  Evaluator
	slots      chan struct{}
	logger     *slog.Logger
	withBudget func(context.Context, time.Duration) (context.Context, context.CancelFunc)
	project    func(locationexperience.LocationEvaluation) (api.LocationEvaluationResponse, error)
}

// NewHandler returns a Handler that consults through evaluator and logs the
// outcomes it decides through logger.
func NewHandler(evaluator Evaluator, logger *slog.Logger) Handler {
	return Handler{evaluator: evaluator, slots: make(chan struct{}, evaluationSlots), logger: logger,
		withBudget: consultationbudget.WithTimeout, project: Response}
}

// EvaluateLocation validates the request before any effect, then admits it
// without waiting, or refuses it as busy, and holds its slot through
// consultation and projection. It answers 200 for every meteorological
// outcome and the documented 400, 422 or 503 refusals; a consultation refused
// by the numeric provider limit is busy, not a temporary failure, unless its
// budget expired first. It returns an error, for the transport's generic 500,
// for a defect or for the caller's cancellation or deadline, which prevail
// over any later outcome. One budget spans consultation and projection; the
// evaluator reuses that same deadline.
func (h Handler) EvaluateLocation(ctx context.Context, request api.EvaluateLocationRequestObject) (api.EvaluateLocationResponseObject, error) {
	consultation, ok := consultationOf(request.Body)
	if !ok {
		return invalidRequest(), nil
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		return unavailable(api.LocationApiErrorCodeBusy), nil
	}
	bounded, cancel := h.withBudget(ctx, 8*time.Second)
	defer cancel()
	return h.consult(ctx, bounded, consultation)
}

// consult logs only the outcomes it answers; the transport logs returned
// errors, and nothing is logged for a caller that has gone.
func (h Handler) consult(ctx, bounded context.Context, request locationexperience.Request) (api.EvaluateLocationResponseObject, error) {
	evaluation, err := h.evaluator.Evaluate(bounded, request)
	if stop := interrupted(ctx); stop != nil {
		return nil, stop
	}
	switch {
	case errors.Is(err, locationexperience.ErrInvalidRequest):
		return invalidRequest(), nil
	case errors.Is(err, locationexperience.ErrOutsideGalicia):
		return api.EvaluateLocation422JSONResponse{Body: api.LocationApiError{Code: api.LocationApiErrorCodeOutsideGalicia},
			Headers: api.EvaluateLocation422ResponseHeaders{CacheControl: cacheControlNoStore}}, nil
	case errors.Is(err, locationexperience.ErrEligibilityUnavailable):
		h.logger.Warn("location eligibility unavailable")
		return unavailable(api.LocationApiErrorCodeEligibilityUnavailable), nil
	case err != nil:
		return nil, fmt.Errorf("consult location: %w", err)
	}
	return h.present(ctx, bounded, evaluation)
}

func (h Handler) present(ctx, bounded context.Context, evaluation locationexperience.LocationEvaluation) (api.EvaluateLocationResponseObject, error) {
	if bounded.Err() != nil {
		evaluation.Evaluation = locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure}
	}
	if errors.Is(evaluation.Evaluation.Cause, providerlimit.ErrBusy) {
		return unavailable(api.LocationApiErrorCodeBusy), nil
	}
	response, err := h.project(evaluation)
	if stop := interrupted(ctx); stop != nil {
		return nil, stop
	}
	if bounded.Err() != nil {
		evaluation.Evaluation = locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure}
		response, err = Response(evaluation)
	}
	if err != nil {
		return nil, err
	}
	if evaluation.Evaluation.Status == locationexperience.StatusTemporaryFailure {
		h.logger.Error("location forecast evaluation temporarily failed")
	}
	return api.EvaluateLocation200JSONResponse{Body: response,
		Headers: api.EvaluateLocation200ResponseHeaders{CacheControl: cacheControlNoStore}}, nil
}

// consultationOf reports whether body carries a supported duration and finite
// in-range WGS 84 axes, mirroring the contract the transport validates.
func consultationOf(body *api.LocationEvaluationRequest) (locationexperience.Request, bool) {
	if body == nil {
		return locationexperience.Request{}, false
	}
	request := locationexperience.Request{
		Selected: hiking.Coordinate{Latitude: body.Latitude, Longitude: body.Longitude},
		Duration: locationexperience.DurationHours(body.DurationHours),
	}
	return request, request.Duration.Valid() && inRange(body.Latitude, 90) && inRange(body.Longitude, 180)
}

// inRange is false for NaN, because every comparison with NaN is false.
func inRange(value, limit float64) bool {
	return value >= -limit && value <= limit
}

func invalidRequest() api.EvaluateLocation400JSONResponse {
	return api.EvaluateLocation400JSONResponse{Body: api.LocationApiError{Code: api.LocationApiErrorCodeInvalidRequest},
		Headers: api.EvaluateLocation400ResponseHeaders{CacheControl: cacheControlNoStore}}
}

func unavailable(code api.LocationApiErrorCode) api.EvaluateLocation503JSONResponse {
	return api.EvaluateLocation503JSONResponse{Body: api.LocationApiError{Code: code},
		Headers: api.EvaluateLocation503ResponseHeaders{CacheControl: cacheControlNoStore}}
}

// interrupted reports the caller's cancellation or deadline, so no outcome is
// answered after either.
func interrupted(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("location evaluation interrupted: %w", err)
	}
	return nil
}
