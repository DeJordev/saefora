package publicapi

import (
	"context"
	"errors"
	"fmt"

	api "github.com/DeJordev/saefora/internal/generated"
	history "github.com/DeJordev/saefora/internal/observationhistory"
	types "github.com/oapi-codegen/runtime/types"
)

// GetObservationComparisons returns the daily archive's references for one station and date.
func (h Handler) GetObservationComparisons(ctx context.Context, req api.GetObservationComparisonsRequestObject) (api.GetObservationComparisonsResponseObject, error) {
	if h.archive == nil {
		return nil, errors.New("observation archive is not composed")
	}
	if req.StationId <= 0 || req.Date.Year() < 1 {
		return invalidComparisonRequest(), nil
	}
	rows, err := h.archive.Comparisons(ctx, req.StationId, req.Date.Time)
	switch {
	case errors.Is(err, history.ErrUnknownStation), errors.Is(err, history.ErrDateNotArchived):
		return invalidComparisonRequest(), nil
	case err != nil:
		return nil, fmt.Errorf("read observation comparisons: %w", err)
	}
	items := make([]api.ObservationComparisonSeries, 0, len(rows))
	for _, series := range rows {
		items = append(items, api.ObservationComparisonSeries{
			Parameter: series.Parameter, Unit: series.Unit, ContributingYears: series.ContributingYears,
			SeasonalMedian: series.SeasonalMedian, Years: projectComparisonYears(series.Years),
		})
	}
	return api.GetObservationComparisons200JSONResponse{Series: items}, nil
}

func invalidComparisonRequest() api.GetObservationComparisons400JSONResponse {
	return api.GetObservationComparisons400JSONResponse{InvalidRequestJSONResponse: invalidRequest().InvalidRequestJSONResponse}
}

func projectComparisonYears(years []history.ComparisonYear) []api.ObservationComparisonYear {
	items := make([]api.ObservationComparisonYear, 0, len(years))
	for _, year := range years {
		item := api.ObservationComparisonYear{
			Year: year.Year, ExactValue: year.ExactValue, ValidDays: year.ValidDays, SeasonalMedian: year.SeasonalMedian,
		}
		if year.ExactDate != nil {
			item.ExactDate = &types.Date{Time: *year.ExactDate}
		}
		items = append(items, item)
	}
	return items
}
