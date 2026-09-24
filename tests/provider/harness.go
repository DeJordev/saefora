// Package provider holds the opt-in live MeteoSIX smoke. The harness checks
// that the real service still satisfies the assumptions the fixture-backed
// boundary encodes: authentication, WRF 1 km selection, UTC instants, one
// model run, the approved core fields, effective geometry and solar days.
//
// Only the `live`-tagged test calls the real provider, and only when a person
// has exported METEOSIX_API_KEY locally. No Make target or workflow runs it.
// The untagged tests drive the same harness against a loopback server so
// skip, assertion and redaction behaviour stays inside the normal gate.
//
// Every observable output is the allowlisted Summary plus a Failure built from
// fixed text, safe error kinds and counts. Neither ever carries the key, a
// URL, a header, a coordinate or provider response bytes.
package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
)

const (
	// KeyVariable names the environment variable holding the MeteoSIX key.
	KeyVariable = "METEOSIX_API_KEY"
	// SkipMessage is the exact reason reported when no key is configured.
	SkipMessage = "METEOSIX_API_KEY not set; live MeteoSIX smoke skipped"

	maxEffectiveOffsetMetres = 1000
)

// ReferencePoint is Praza do Obradoiro, Santiago de Compostela: a fixed public
// place, never user input. The summary still reports only its distance to the
// provider's effective grid point, never its coordinates.
var ReferencePoint = forecast.Point{Longitude: -8.5446, Latitude: 42.8806}

// approvedSourceFields are the eight WRF 1 km fields the numeric adapter
// requests. The smoke fails when the provider answers any of them with
// neither a value nor a classified absence.
var approvedSourceFields = []string{
	"temperature", "precipitation_amount", "wind", "relative_humidity",
	"cloud_area_fraction", "air_pressure_at_sea_level", "snow_level", "sky_state",
}

// Outcome is the terminal result of one smoke run.
type Outcome string

const (
	// OutcomePass means every hard assertion held.
	OutcomePass Outcome = "pass"
	// OutcomeFail means the provider failed or an assertion did not hold.
	OutcomeFail Outcome = "fail"
	// OutcomeSkipped means no key was configured and no request was made.
	OutcomeSkipped Outcome = "skipped"
)

// Endpoints are the two MeteoSIX operations the smoke calls.
type Endpoints struct {
	Numeric string
	Solar   string
}

// Options injects every effect of one run so the offline tests can replace
// the environment, the provider and the clock.
type Options struct {
	Lookup     func(string) (string, bool)
	Endpoints  Endpoints
	HTTPClient *http.Client
	Now        func() time.Time
}

// Result is the safe, reportable output of one run. Failure is empty unless
// Outcome is OutcomeFail.
type Result struct {
	Outcome Outcome
	Summary Summary
	Failure string
}

// Run executes one smoke: it skips without a key; otherwise it performs one
// numeric and one solar request for ReferencePoint through the production
// adapters and applies the hard assertions. Both requests run even when the
// first fails, so one run reports the state of both operations.
func Run(ctx context.Context, options Options) Result {
	key, ok := options.Lookup(KeyVariable)
	if !ok || strings.TrimSpace(key) == "" {
		return Result{Outcome: OutcomeSkipped, Summary: Summary{Outcome: OutcomeSkipped}}
	}

	started := options.Now()
	summary := Summary{NumericStatus: statusNotRun, SolarStatus: statusNotRun}
	client, err := meteosix.NewClient(options.Endpoints.Numeric, options.Endpoints.Solar, options.HTTPClient, config.APIKey(key))
	if err != nil {
		return finish(summary, []string{"client configuration rejected: " + providerStatus(err)}, started, options.Now)
	}

	var failures []string
	numeric, err := meteosix.NewNumericProvider(client).FetchNumeric(ctx, ReferencePoint)
	summary.NumericStatus = providerStatus(err)
	if err != nil {
		failures = append(failures, "numeric request failed: "+summary.NumericStatus)
	} else {
		failures = append(failures, checkNumeric(numeric, &summary)...)
	}

	today := civilDate(started)
	tomorrow := civilDate(started.AddDate(0, 0, 1))
	days, absences, err := meteosix.NewSolarProvider(client).FetchSolar(ctx, ReferencePoint, today, tomorrow)
	summary.SolarStatus = providerStatus(err)
	if err != nil {
		failures = append(failures, "solar request failed: "+summary.SolarStatus)
	} else {
		failures = append(failures, checkSolar(days, absences, []forecast.CivilDate{today, tomorrow}, &summary)...)
	}

	summary.Retries = client.Retries()
	return finish(summary, failures, started, options.Now)
}

func finish(summary Summary, failures []string, started time.Time, now func() time.Time) Result {
	summary.Duration = now().Sub(started)
	if len(failures) > 0 {
		summary.Outcome = OutcomeFail
		return Result{Outcome: OutcomeFail, Summary: summary, Failure: strings.Join(failures, "; ")}
	}
	summary.Outcome = OutcomePass
	return Result{Outcome: OutcomePass, Summary: summary}
}

// providerStatus renders an adapter error as a safe status. A ProviderError
// contributes only its kind and HTTP status; any other adapter error is a
// normalization or response-shape failure and its text, which may quote
// provider content, is deliberately dropped.
func providerStatus(err error) string {
	if err == nil {
		return "ok"
	}
	var providerErr *meteosix.ProviderError
	if !errors.As(err, &providerErr) {
		return "failed:normalization"
	}
	if providerErr.StatusCode != 0 {
		return fmt.Sprintf("failed:%s/%d", providerErr.Kind, providerErr.StatusCode)
	}
	return "failed:" + string(providerErr.Kind)
}

// checkSolar requires every requested day to be a solar day or a
// source-absent day; a rejected day or an unserved point is provider drift.
func checkSolar(days []forecast.SolarDay, absences []forecast.SolarAbsence, requested []forecast.CivilDate, summary *Summary) []string {
	summary.SolarDays = len(days)
	summary.SolarAbsences = len(absences)

	var failures []string
	explained := make(map[forecast.CivilDate]bool, len(requested))
	for _, day := range days {
		explained[day.Date] = true
	}
	for _, absence := range absences {
		switch absence.Cause {
		case forecast.CauseSourceAbsent:
			explained[absence.Date] = true
		case forecast.CauseTargetError:
			return append(failures, "solar target_error: "+absence.Detail)
		default:
			failures = append(failures, fmt.Sprintf("solar %s (%s)", absence.Cause, absence.Detail))
			explained[absence.Date] = true
		}
	}
	for _, date := range requested {
		if !explained[date] {
			failures = append(failures, fmt.Sprintf("solar day %04d-%02d-%02d missing", date.Year, date.Month, date.Day))
		}
	}
	return failures
}

func civilDate(instant time.Time) forecast.CivilDate {
	utc := instant.UTC()
	return forecast.CivilDate{Year: utc.Year(), Month: utc.Month(), Day: utc.Day()}
}
