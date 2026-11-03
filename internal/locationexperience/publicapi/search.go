package publicapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// errSearchFailed replaces an unexpected search error, whose cause may name
// the text or an upstream request, so no private detail is returned.
var errSearchFailed = errors.New("geographic name search failed")

// Searcher runs one bounded geographic-name search; search.Searcher
// implements it.
type Searcher interface {
	Search(ctx context.Context, text locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error)
}

// SearchHandler answers the generated geographic-name search operation. Its
// copies share the injected limit, which a composition also shares with
// name resolution, so it constructs both from one searchlimit.New value.
type SearchHandler struct {
	searcher Searcher
	limit    searchlimit.Limit
	logger   *slog.Logger
	// now reads the clock that times recorded searches; tests fix it.
	now func() time.Time
}

// NewSearchHandler returns a SearchHandler that searches through searcher
// within limit and logs the searches it completes through logger. A zero
// limit admits nothing, so every valid search is answered as busy.
func NewSearchHandler(searcher Searcher, limit searchlimit.Limit, logger *slog.Logger) SearchHandler {
	return SearchHandler{searcher: searcher, limit: limit, logger: logger, now: time.Now}
}

// SearchGeographicNames validates the text before any effect, then admits
// the search without waiting, or refuses it as busy, and holds its slot
// through search and projection. It answers 200 for zero to ten admitted
// results, possibly incomplete, and 503 source_unavailable for a search
// that failed without any. It returns an error, for the transport's generic
// 500, for a defect or for the caller's cancellation or deadline, which
// prevail over any later outcome, busy included. The search's own budget is
// the searcher's; no enclosing timeout is added here.
func (h SearchHandler) SearchGeographicNames(ctx context.Context, request api.SearchGeographicNamesRequestObject) (api.SearchGeographicNamesResponseObject, error) {
	if request.Body == nil {
		return searchInvalid(), nil
	}
	text, err := locationexperience.ParseSearchText(request.Body.Text)
	if err != nil {
		return searchInvalid(), nil
	}
	var response api.SearchGeographicNamesResponseObject
	err = h.limit.Do(ctx, func(ctx context.Context) error {
		response, err = h.search(ctx, text)
		return err
	})
	if stop := searchInterrupted(ctx); stop != nil {
		return nil, stop
	}
	if errors.Is(err, searchlimit.ErrBusy) {
		return searchUnavailable(api.GeographicNameSearchApiErrorCodeBusy), nil
	}
	if err != nil {
		return nil, err
	}
	return response, nil
}

// search records only the searches it completes: an abandoned caller, a
// defect or a refusal before searching yields no location.search record,
// and the transport logs returned errors.
func (h SearchHandler) search(ctx context.Context, text locationexperience.SearchText) (api.SearchGeographicNamesResponseObject, error) {
	started := h.now()
	result, err := h.searcher.Search(ctx, text)
	elapsed := h.now().Sub(started)
	if stop := searchInterrupted(ctx); stop != nil {
		return nil, stop
	}
	switch {
	case errors.Is(err, locationexperience.ErrSearchUnavailable):
		h.record(ctx, slog.LevelWarn, "unavailable", 0, result.Diagnostics, elapsed)
		return searchUnavailable(api.GeographicNameSearchApiErrorCodeSourceUnavailable), nil
	case err != nil:
		return nil, errSearchFailed
	}
	body, err := SearchResponse(result)
	if err != nil {
		return nil, fmt.Errorf("present geographic name search: %w", err)
	}
	if stop := searchInterrupted(ctx); stop != nil {
		return nil, stop
	}
	outcome := "ok"
	if len(body.Results) == 0 {
		outcome = "empty"
	}
	h.record(ctx, slog.LevelInfo, outcome, len(body.Results), result.Diagnostics, elapsed)
	return api.SearchGeographicNames200JSONResponse{Body: body,
		Headers: api.SearchGeographicNames200ResponseHeaders{CacheControl: cacheControlNoStore}}, nil
}

// record logs one completed search with aggregate counts only; it never
// carries the text, an identifier, a name or a coordinate.
func (h SearchHandler) record(ctx context.Context, level slog.Level, outcome string, results int,
	diagnostics locationexperience.SearchDiagnostics, elapsed time.Duration,
) {
	h.logger.LogAttrs(ctx, level, "location.search",
		slog.String("outcome", outcome), slog.Int("results", results),
		slog.Int("lookups", diagnostics.Lookups), slog.Int("lookup_failures", diagnostics.LookupFailures),
		slog.Int("join_mismatches", diagnostics.JoinMismatches), slog.Int64("duration_ms", elapsed.Milliseconds()))
}

func searchInvalid() api.SearchGeographicNames400JSONResponse {
	return api.SearchGeographicNames400JSONResponse{
		Body:    api.GeographicNameSearchApiError{Code: api.GeographicNameSearchApiErrorCodeInvalidRequest},
		Headers: api.SearchGeographicNames400ResponseHeaders{CacheControl: cacheControlNoStore}}
}

func searchUnavailable(code api.GeographicNameSearchApiErrorCode) api.SearchGeographicNames503JSONResponse {
	return api.SearchGeographicNames503JSONResponse{Body: api.GeographicNameSearchApiError{Code: code},
		Headers: api.SearchGeographicNames503ResponseHeaders{CacheControl: cacheControlNoStore}}
}

// searchInterrupted reports the caller's cancellation or deadline, so no
// outcome is answered after either.
func searchInterrupted(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("geographic name search interrupted: %w", err)
	}
	return nil
}
