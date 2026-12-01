package observationhistory

import "time"

// ComparisonSeries contains the reference for a parameter measured in one unit.
type ComparisonSeries struct {
	Parameter         string
	Unit              string
	ContributingYears int
	SeasonalMedian    *float64
	Years             []ComparisonYear
}

// ComparisonYear describes the same calendar date and its seasonal window.
// ExactDate is absent when the requested calendar date does not exist that year.
type ComparisonYear struct {
	Year           int
	ExactDate      *time.Time
	ExactValue     *float64
	ValidDays      int
	SeasonalMedian *float64
}
