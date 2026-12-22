package publicapi

import (
	"context"
	"errors"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// ListRoutes answers one page of eligible route summaries, the documented
// 400 for an invalid limit, area or cursor, or an error for the transport's
// generic 500.
func (h Handler) ListRoutes(ctx context.Context, request api.ListRoutesRequestObject) (api.ListRoutesResponseObject, error) {
	listRequest, ok := listRequestOf(request.Params)
	if !ok {
		return invalidListRequest(), nil
	}
	ctx, cancel := context.WithTimeout(ctx, routeReadTimeout)
	defer cancel()
	page, err := h.list.List(ctx, listRequest)
	if errors.Is(err, publicroute.ErrInvalidRequest) {
		return invalidListRequest(), nil
	}
	if err != nil {
		return nil, err
	}
	body, err := routeList(page)
	if err != nil {
		return nil, err
	}
	return api.ListRoutes200JSONResponse{
		Body:    body,
		Headers: api.ListRoutes200ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

// listRequestOf converts the bound parameters, rejecting a bbox that is not
// exactly four numbers; the use case validates everything else. An absent
// maximum duration stays nil, meaning no duration filter.
func listRequestOf(params api.ListRoutesParams) (publicroute.ListRequest, bool) {
	request := publicroute.ListRequest{Limit: params.Limit, Cursor: params.Cursor}
	if params.MaxDurationMinutes != nil {
		minutes := int(*params.MaxDurationMinutes)
		request.MaxDurationMinutes = &minutes
	}
	if params.Bbox == nil {
		return request, true
	}
	box := *params.Bbox
	if len(box) != 4 {
		return publicroute.ListRequest{}, false
	}
	request.Area = &publicroute.Area{West: box[0], South: box[1], East: box[2], North: box[3]}
	return request, true
}

func invalidListRequest() api.ListRoutes400JSONResponse {
	return api.ListRoutes400JSONResponse{InvalidRequestJSONResponse: api.InvalidRequestJSONResponse{
		Body:    api.ApiError{Code: api.ApiErrorCodeInvalidRequest},
		Headers: api.InvalidRequestResponseHeaders{CacheControl: cacheControlNoStore},
	}}
}

func routeList(page publicroute.Page) (api.RouteList, error) {
	items := make([]api.RouteSummary, len(page.Items))
	for i, summary := range page.Items {
		item, err := routeSummary(summary)
		if err != nil {
			return api.RouteList{}, err
		}
		items[i] = item
	}
	return api.RouteList{Items: items, NextCursor: page.NextCursor}, nil
}

// routeSummary is the list view of a route in the variant its origin names.
func routeSummary(s publicroute.Summary) (api.RouteSummary, error) {
	var summary api.RouteSummary
	bbox := []float64{s.Extent.West, s.Extent.South, s.Extent.East, s.Extent.North}
	if s.Synced != nil {
		err := summary.FromSyncedRouteSummary(api.SyncedRouteSummary{
			Id:                      s.ID,
			Origin:                  api.SyncedRouteSummaryOriginSynced,
			Name:                    sourceName(s.Synced.Name),
			DisplayName:             s.Synced.DisplayName,
			Camino:                  camino(s.Synced.Camino),
			ShortDescription:        sourceDescription(s.Synced.DescriptionGL),
			DistanceMeters:          s.DistanceMeters,
			AscentMeters:            s.AscentMeters,
			IntendedDurationMinutes: s.IntendedDurationMinutes,
			Bbox:                    bbox,
		})
		return summary, encoded(err)
	}
	err := summary.FromManualRouteSummary(api.ManualRouteSummary{
		Id:                      s.ID,
		Origin:                  api.ManualRouteSummaryOriginManual,
		Name:                    localizedText(s.Name),
		ShortDescription:        localizedText(s.ShortDescription),
		DistanceMeters:          s.DistanceMeters,
		AscentMeters:            s.AscentMeters,
		IntendedDurationMinutes: s.IntendedDurationMinutes,
		Bbox:                    bbox,
	})
	return summary, encoded(err)
}
