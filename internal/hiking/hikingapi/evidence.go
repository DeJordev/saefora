// Package hikingapi presents hiking candidate windows through the generated
// public API contract, for every consumer that evaluates points: a route or a
// single location.
//
// The projection copies evaluator evidence without reclassifying, reordering
// or merging it: its indicators, known observations, absences and
// informational snow evidence. Evidence refers to points by their 0-based
// evaluation position; the public windows refer to them by the order the
// consumer supplies. Instants are projected in UTC and empty collections
// encode as [] rather than null. Evidence that breaks a domain invariant
// yields ErrProjection and no windows, never a partial list.
//
// This is the only package under internal/hiking that imports generated API
// types.
package hikingapi

import (
	"errors"
	"fmt"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
)

// ErrProjection means hiking evidence breaks an invariant the public contract
// relies on. The wrapped detail names no private identity.
var ErrProjection = errors.New("hiking evaluation cannot be projected")

// Windows returns the public form of windows, in their order. pointOrders
// holds the public order of the point at each evaluation position; evidence
// referring to a position outside it is incoherent. Neither input is changed.
func Windows(windows []hiking.Window, pointOrders []int) ([]api.CandidateWindow, error) {
	return mapAll(windows, orders(pointOrders).window)
}

func defect(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrProjection, fmt.Sprintf(format, args...))
}

// encoded reports a union variant that could not be encoded, such as one
// holding a non-finite number.
func encoded(err error) error {
	if err != nil {
		return defect("encode evaluation: %v", err)
	}
	return nil
}

// mapAll projects every item in order and never returns a nil slice, so an
// empty list encodes as [] rather than null.
func mapAll[S, T any](items []S, project func(S) (T, error)) ([]T, error) {
	projected := make([]T, 0, len(items))
	for _, item := range items {
		value, err := project(item)
		if err != nil {
			return nil, err
		}
		projected = append(projected, value)
	}
	return projected, nil
}

// orders holds the public point orders in evaluation position order.
type orders []int

// order returns the public order of the point at an evaluation position.
func (m orders) order(position int) (int, error) {
	if position < 0 || position >= len(m) {
		return 0, defect("evidence refers to point position %d of %d", position, len(m))
	}
	return m[position], nil
}

// indicatorOrder is the evaluator's fixed indicator order within a window.
var indicatorOrder = [...]hiking.Indicator{
	hiking.IndicatorPrecipitation, hiking.IndicatorWind, hiking.IndicatorTemperature, hiking.IndicatorDaylight,
}

func (m orders) window(w hiking.Window) (api.CandidateWindow, error) {
	category := api.WindowCategory(w.Category)
	limited := category == api.WindowCategoryMixed || category == api.WindowCategoryUnfavorable
	if !category.Valid() || limited != (w.LimitingCondition != nil) {
		return api.CandidateWindow{}, defect("window category %q disagrees with its limiting condition", w.Category)
	}
	if len(w.Indicators) != len(indicatorOrder) {
		return api.CandidateWindow{}, defect("window has %d indicators", len(w.Indicators))
	}
	indicators, err := mapAll(w.Indicators, m.indicator)
	if err != nil {
		return api.CandidateWindow{}, err
	}
	for i, indicator := range w.Indicators {
		if indicator.Indicator != indicatorOrder[i] {
			return api.CandidateWindow{}, defect("indicator %d is %q", i, indicator.Indicator)
		}
	}
	if err := nextDateDaylight(w); err != nil {
		return api.CandidateWindow{}, err
	}
	limiting, err := m.optionalObservation(w.LimitingCondition)
	if err != nil {
		return api.CandidateWindow{}, err
	}
	window := api.CandidateWindow{Start: w.Start.UTC(), End: w.End.UTC(), Category: category, Indicators: indicators, LimitingCondition: limiting}
	return m.snowEvidence(window, w)
}

// nextDateDaylight requires every daylight observation of w to carry both
// solar times, except the evaluator's one known case without a solar day: an
// unfavourable observation at the window end, which falls on a later UTC
// date than the start.
func nextDateDaylight(w hiking.Window) error {
	observations := []*hiking.ConditionObservation{w.LimitingCondition}
	for _, indicator := range w.Indicators {
		observations = append(observations, indicator.WorstObservation)
	}
	for _, o := range observations {
		if o != nil && o.Indicator == hiking.IndicatorDaylight && !solarTimesCoherent(w, *o) {
			return defect("daylight observation without solar times outside a window reaching the next UTC date")
		}
	}
	return nil
}

// solarTimesCoherent reports whether daylight observation o carries both
// solar times or is the next-UTC-date case of w without them.
func solarTimesCoherent(w hiking.Window, o hiking.ConditionObservation) bool {
	if o.Sunrise != nil || o.Sunset != nil {
		return o.Sunrise != nil && o.Sunset != nil
	}
	return o.Category == hiking.CategoryUnfavorable && o.Instant.Equal(w.End) && utcDate(w.End).After(utcDate(w.Start))
}

// utcDate returns the start of instant's UTC date.
func utcDate(instant time.Time) time.Time {
	return instant.UTC().Truncate(24 * time.Hour)
}

// snowEvidence adds a window's informational snow evidence to projected.
func (m orders) snowEvidence(projected api.CandidateWindow, w hiking.Window) (api.CandidateWindow, error) {
	var err error
	if projected.SnowAbsences, err = mapAll(w.SnowAbsences, m.snowAbsence); err != nil {
		return api.CandidateWindow{}, err
	}
	if projected.SnowReadings, err = mapAll(w.SnowReadings, m.snowReading); err != nil {
		return api.CandidateWindow{}, err
	}
	if projected.Warnings, err = mapAll(w.Warnings, m.windowWarning); err != nil {
		return api.CandidateWindow{}, err
	}
	return projected, nil
}

func (m orders) snowAbsence(a hiking.ConditionAbsence) (api.SnowLevelAbsence, error) {
	order, cause, err := m.absenceCommon(a)
	if err != nil || a.Indicator != hiking.IndicatorSnowLevel {
		return api.SnowLevelAbsence{}, errors.Join(err, defect("snow absence of %q", a.Indicator))
	}
	return api.SnowLevelAbsence{Indicator: api.SnowLevelAbsenceIndicatorSnowLevel, PointOrder: order, Instant: a.Instant.UTC(), Cause: cause}, nil
}

func (m orders) snowReading(r hiking.SnowReading) (api.SnowReading, error) {
	order, err := m.order(r.PointOrder)
	return api.SnowReading{PointOrder: order, Instant: r.Instant.UTC(), LevelMeters: r.Level}, err
}

func (m orders) windowWarning(w hiking.WindowWarning) (api.WindowWarning, error) {
	order, err := m.order(w.PointOrder)
	if err == nil && w.Code != hiking.WarningSnowLevelNearPoint {
		err = defect("window warning %q", w.Code)
	}
	return api.WindowWarning{Code: api.SnowLevelNearPoint, PointOrder: order, Instant: w.Instant.UTC(), LowestLevelMeters: w.LowestLevel}, err
}

func (m orders) indicator(r hiking.IndicatorResult) (api.ConditionIndicator, error) {
	category := api.WindowCategory(r.Category)
	if !category.Valid() {
		return api.ConditionIndicator{}, defect("indicator category %q", r.Category)
	}
	var worstKnown *api.KnownCategory
	if r.WorstKnown != nil {
		known := api.KnownCategory(*r.WorstKnown)
		if !known.Valid() {
			return api.ConditionIndicator{}, defect("worst known category %q", known)
		}
		worstKnown = &known
	}
	worst, err := m.optionalObservation(r.WorstObservation)
	if err != nil {
		return api.ConditionIndicator{}, err
	}
	absences, err := mapAll(r.Absences, m.absence)
	return api.ConditionIndicator{
		Indicator: api.ConditionIndicatorIndicator(r.Indicator), Category: category,
		WorstKnown: worstKnown, WorstObservation: worst, Absences: absences,
	}, err
}

func (m orders) optionalObservation(o *hiking.ConditionObservation) (*api.ConditionObservation, error) {
	if o == nil {
		return nil, nil
	}
	projected, err := m.observation(*o)
	if err != nil {
		return nil, err
	}
	return &projected, nil
}

// observation projects known evidence. Its required numeric or solar values
// must be present; a missing one is a defect, not an absent forecast.
func (m orders) observation(o hiking.ConditionObservation) (api.ConditionObservation, error) {
	var projected api.ConditionObservation
	category := api.KnownCategory(o.Category)
	order, err := m.order(o.PointOrder)
	if err != nil || !category.Valid() {
		return projected, errors.Join(err, defect("observation category %q", o.Category))
	}
	instant := o.Instant.UTC()
	if o.Indicator == hiking.IndicatorDaylight {
		daylight := api.DaylightObservation{Indicator: api.DaylightObservationIndicatorDaylight, Category: category, PointOrder: order, Instant: instant}
		if o.Sunrise != nil && o.Sunset != nil {
			sunrise, sunset := o.Sunrise.UTC(), o.Sunset.UTC()
			daylight.Sunrise, daylight.Sunset = &sunrise, &sunset
		}
		return projected, encoded(projected.FromDaylightObservation(daylight))
	}
	if o.Value == nil {
		return projected, defect("%s observation without a value", o.Indicator)
	}
	switch o.Indicator {
	case hiking.IndicatorPrecipitation:
		err = projected.FromPrecipitationObservation(api.PrecipitationObservation{Indicator: api.PrecipitationObservationIndicatorPrecipitation,
			Category: category, PointOrder: order, Instant: instant, Value: *o.Value})
	case hiking.IndicatorWind:
		err = projected.FromWindObservation(api.WindObservation{Indicator: api.WindObservationIndicatorWind,
			Category: category, PointOrder: order, Instant: instant, Value: *o.Value, WindDirectionDegrees: o.WindDirection})
	case hiking.IndicatorTemperature:
		err = projected.FromTemperatureObservation(api.TemperatureObservation{Indicator: api.TemperatureObservationIndicatorTemperature,
			Category: category, PointOrder: order, Instant: instant, Value: *o.Value})
	default:
		return projected, defect("observation of %q", o.Indicator)
	}
	return projected, encoded(err)
}

func (m orders) absenceCommon(a hiking.ConditionAbsence) (int, api.AbsenceCause, error) {
	cause := api.AbsenceCause(a.Cause)
	order, err := m.order(a.PointOrder)
	if err == nil && !cause.Valid() {
		err = defect("absence cause %q", a.Cause)
	}
	return order, cause, err
}

func (m orders) absence(a hiking.ConditionAbsence) (api.ConditionAbsence, error) {
	var projected api.ConditionAbsence
	order, cause, err := m.absenceCommon(a)
	if err != nil {
		return projected, err
	}
	instant := a.Instant.UTC()
	switch a.Indicator {
	case hiking.IndicatorPrecipitation:
		err = projected.FromPrecipitationAbsence(api.PrecipitationAbsence{Indicator: api.PrecipitationAbsenceIndicatorPrecipitation, PointOrder: order, Instant: instant, Cause: cause})
	case hiking.IndicatorWind:
		err = projected.FromWindAbsence(api.WindAbsence{Indicator: api.WindAbsenceIndicatorWind, PointOrder: order, Instant: instant, Cause: cause})
	case hiking.IndicatorTemperature:
		err = projected.FromTemperatureAbsence(api.TemperatureAbsence{Indicator: api.TemperatureAbsenceIndicatorTemperature, PointOrder: order, Instant: instant, Cause: cause})
	case hiking.IndicatorSnowLevel:
		err = projected.FromSnowLevelAbsence(api.SnowLevelAbsence{Indicator: api.SnowLevelAbsenceIndicatorSnowLevel, PointOrder: order, Instant: instant, Cause: cause})
	case hiking.IndicatorDaylight:
		date, dateErr := civilDate(a.SolarDate)
		if dateErr != nil {
			return projected, dateErr
		}
		err = projected.FromDaylightAbsence(api.DaylightAbsence{Indicator: api.DaylightAbsenceIndicatorDaylight, PointOrder: order, SolarDate: date, Cause: cause})
	default:
		return projected, defect("absence of %q", a.Indicator)
	}
	return projected, encoded(err)
}

// civilDate returns date as midnight UTC, rejecting an impossible date.
func civilDate(date hiking.CivilDate) (openapi_types.Date, error) {
	t := time.Date(date.Year, date.Month, date.Day, 0, 0, 0, 0, time.UTC)
	if date.Year < 1 || t.Month() != date.Month || t.Day() != date.Day {
		return openapi_types.Date{}, defect("invalid solar date")
	}
	return openapi_types.Date{Time: t}, nil
}
