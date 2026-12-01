package postgres

import (
	"context"
	"fmt"
	"time"

	history "github.com/DeJordev/saefora/internal/observationhistory"
)

// The primary key supports one bounded range read per reference year. All
// dates are UTC and an annual window belongs to the year of its center. A year
// is listed only once its center is archived, so a date the source has not yet
// reached is never reported as a missing measurement.
const comparisonQuery = `
WITH station AS (
	SELECT id, synced_through, COALESCE($2::date <= synced_through, false) AS archived
	FROM observation_stations WHERE id = $1
), centers AS (
	SELECT year,
	       CASE WHEN EXTRACT(MONTH FROM $2::date) = 2 AND EXTRACT(DAY FROM $2::date) = 29
	            THEN make_date(year, 3, 1) - 1
	            ELSE make_date(year, EXTRACT(MONTH FROM $2::date)::integer, EXTRACT(DAY FROM $2::date)::integer)
	       END AS center,
	       id, synced_through
	FROM station
	CROSS JOIN LATERAL generate_series(
		EXTRACT(YEAR FROM (SELECT min(day) FROM observation_daily WHERE station_id = station.id))::integer,
		EXTRACT(YEAR FROM synced_through)::integer
	) AS years(year)
	WHERE archived AND year <> EXTRACT(YEAR FROM $2::date)
), windows AS (
	SELECT *, CASE WHEN EXTRACT(DAY FROM center) = EXTRACT(DAY FROM $2::date)
	               THEN center END AS exact_date
	FROM centers
	WHERE center <= synced_through
), annual AS (
	SELECT w.year, d.parameter, d.unit,
	       count(*)::integer AS days,
	       max(d.value) FILTER (WHERE d.day = w.exact_date) AS exact_value,
	       percentile_cont(0.5) WITHIN GROUP (ORDER BY d.value) AS median
	FROM windows w
	JOIN observation_daily d ON d.station_id = w.id
		AND d.day BETWEEN w.center - 15 AND least(w.center + 15, w.synced_through)
	WHERE d.quality = 1 AND d.value IS NOT NULL AND EXTRACT(YEAR FROM d.day) <> EXTRACT(YEAR FROM $2::date)
	GROUP BY w.year, d.parameter, d.unit
), reference AS (
	SELECT parameter, unit, count(*)::integer AS contributing_years,
	       CASE WHEN count(*) >= 3 THEN percentile_cont(0.5) WITHIN GROUP (ORDER BY median) END AS median
	FROM annual GROUP BY parameter, unit
), result AS (
	SELECT r.parameter, r.unit, r.contributing_years, r.median AS reference_median,
	       w.year, w.exact_date, a.exact_value, coalesce(a.days, 0) AS days, a.median AS annual_median
	FROM reference r CROSS JOIN windows w
	LEFT JOIN annual a ON a.parameter = r.parameter AND a.unit = r.unit AND a.year = w.year
)
SELECT s.archived, r.parameter, r.unit, r.contributing_years, r.reference_median,
       r.year, r.exact_date, r.exact_value, r.days, r.annual_median
FROM station s LEFT JOIN result r ON true
ORDER BY r.parameter, r.unit, r.year`

type comparisonRow struct {
	archived   bool
	parameter  *string
	unit       *string
	years      *int
	median     *float64
	year       *int
	exactDate  *time.Time
	exactValue *float64
	days       *int
	annual     *float64
}

// Comparisons reads exact-date and seasonal reference values from the daily archive.
func (a Archive) Comparisons(ctx context.Context, id int32, date time.Time) ([]history.ComparisonSeries, error) {
	rows, err := a.pool.Query(ctx, comparisonQuery, id, date)
	if err != nil {
		return nil, fmt.Errorf("query station comparisons: %w", err)
	}
	defer rows.Close()

	var series []history.ComparisonSeries
	found := false
	for rows.Next() {
		found = true
		var row comparisonRow
		if err := rows.Scan(&row.archived, &row.parameter, &row.unit, &row.years, &row.median,
			&row.year, &row.exactDate, &row.exactValue, &row.days, &row.annual); err != nil {
			return nil, fmt.Errorf("read station comparison: %w", err)
		}
		if !row.archived {
			return nil, history.ErrDateNotArchived
		}
		if row.parameter != nil {
			series = row.appendTo(series)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read station comparisons: %w", err)
	}
	if !found {
		return nil, history.ErrUnknownStation
	}
	return series, nil
}

func (row comparisonRow) appendTo(series []history.ComparisonSeries) []history.ComparisonSeries {
	parameter, unit := *row.parameter, *row.unit
	if len(series) == 0 || series[len(series)-1].Parameter != parameter || series[len(series)-1].Unit != unit {
		series = append(series, history.ComparisonSeries{
			Parameter: parameter, Unit: unit, ContributingYears: *row.years, SeasonalMedian: row.median,
		})
	}
	last := &series[len(series)-1]
	last.Years = append(last.Years, history.ComparisonYear{
		Year: *row.year, ExactDate: row.exactDate, ExactValue: row.exactValue, ValidDays: *row.days, SeasonalMedian: row.annual,
	})
	return series
}
