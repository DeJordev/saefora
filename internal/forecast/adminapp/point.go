package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

// errInvalidDatabaseURL reports operator configuration that pgxpool cannot
// parse. It names the variable, never its content, and exits like a missing
// variable.
var errInvalidDatabaseURL = errors.New("DATABASE_URL is not a valid PostgreSQL connection string")

type pointQueryer interface {
	Query(context.Context, forecast.Point) (pointquery.Result, error)
}

type connectPointFunc func(context.Context) (pointQueryer, func(), error)

// RunWithProvider keeps provider endpoints injectable for fixture-backed
// process tests while production has no provider URL flags or environment.
func RunWithProvider(ctx context.Context, args []string, stdout, stderr io.Writer, numericURL, solarURL string, client *http.Client) int {
	return dispatchContext(ctx, args, stdout, stderr, connectors{
		targets: connectPostgresRegistry,
		status:  connectPostgresStatus,
		point: func(ctx context.Context) (pointQueryer, func(), error) {
			return connectPostgresPoint(ctx, numericURL, solarURL, client)
		},
	})
}

func connectPostgresPoint(ctx context.Context, numericURL, solarURL string, client *http.Client) (pointQueryer, func(), error) {
	cfg, err := config.LoadProvider()
	if err != nil {
		return nil, nil, err
	}
	provider, err := meteosix.NewClient(numericURL, solarURL, client, cfg.APIKey)
	if err != nil {
		return nil, nil, errors.New("forecast provider configuration failed")
	}
	pool, err := pgxpool.New(ctx, cfg.URL)
	if err != nil {
		client.CloseIdleConnections()
		return nil, nil, errInvalidDatabaseURL
	}
	query := pointquery.NewService(
		forecastpostgres.NewPointGridNormalizer(pool),
		meteosix.NewNumericProvider(provider),
		meteosix.NewSolarProvider(provider),
		forecastpostgres.NewOperationalStore(pool),
		forecastpostgres.NewPointCacheStore(pool),
		time.Now,
	)
	return query, func() { pool.Close(); client.CloseIdleConnections() }, nil
}

func runPoint(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectPointFunc) int {
	fs := flag.NewFlagSet("forecast point", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	latitude := fs.Float64("latitude", math.NaN(), "WGS 84 latitude")
	longitude := fs.Float64("longitude", math.NaN(), "WGS 84 longitude")
	if status, handled := parsePointFlags(fs, args, stdout, stderr); handled {
		return status
	}
	input := forecast.Point{Latitude: *latitude, Longitude: *longitude}
	if err := forecast.ValidatePointInput(input); err != nil {
		fmt.Fprintln(stderr, "error: latitude and longitude must be valid WGS 84 coordinates")
		printPointHelp(stderr)
		return exitUsage
	}

	query, closeQuery, err := connect(ctx)
	if err != nil {
		return reportPointConnectError(stderr, err)
	}
	defer closeQuery()

	started := time.Now()
	result, err := query.Query(ctx, input)
	if err != nil && ctx.Err() != nil {
		err = errors.Join(err, ctx.Err())
	}
	logPointOutcome(stderr, result.Summary, time.Since(started), err)
	if err != nil {
		return reportPointQueryError(stderr, err)
	}
	writePointResult(stdout, result)
	return exitSuccess
}

// reportPointConnectError names a missing variable or malformed database
// URL as a usage error and reports any other setup failure generically.
func reportPointConnectError(stderr io.Writer, err error) int {
	var missing config.MissingVariableError
	if errors.As(err, &missing) || errors.Is(err, errInvalidDatabaseURL) {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	}
	fmt.Fprintln(stderr, "error: configure forecast provider and database")
	return exitFailure
}

// reportPointQueryError reports an unprojectable point as a usage error and
// any other query failure without its cause.
func reportPointQueryError(stderr io.Writer, err error) int {
	if errors.Is(err, forecast.ErrInvalidPoint) {
		fmt.Fprintln(stderr, "error: forecast point cannot be normalized")
		return exitUsage
	}
	fmt.Fprintln(stderr, "error: forecast point query failed")
	return exitFailure
}

func parsePointFlags(fs *flag.FlagSet, args []string, stdout, stderr io.Writer) (int, bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printPointHelp(stdout)
			return exitSuccess, true
		}
		fmt.Fprintln(stderr, "error: invalid forecast point flags")
		printPointHelp(stderr)
		return exitUsage, true
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(stderr, "error: unexpected argument")
		printPointHelp(stderr)
		return exitUsage, true
	}
	return exitSuccess, false
}

// valueHorizon renders the earliest..latest valid instant of values, or "-"
// when there are none.
func valueHorizon(values []forecast.NumericValue) string {
	if len(values) == 0 {
		return "-"
	}
	first, last := values[0].ValidInstant, values[0].ValidInstant
	for _, value := range values[1:] {
		if value.ValidInstant.Before(first) {
			first = value.ValidInstant
		}
		if value.ValidInstant.After(last) {
			last = value.ValidInstant
		}
	}
	return formatInstant(first) + ".." + formatInstant(last)
}

func logPointOutcome(w io.Writer, summary pointquery.Summary, duration time.Duration, err error) {
	attrs := []any{
		"outcome", summary.Outcome, "model", summary.Model, "grid", summary.Grid,
		"numeric_values", summary.NumericValues, "numeric_absences", summary.NumericAbsences,
		"solar_days", summary.SolarDays, "solar_absences", summary.SolarAbsences,
		"observed_run_advanced", summary.ObservedRunAdvanced, "gap_recorded", summary.GapRecorded,
		"duration_ms", duration.Milliseconds(),
	}
	if !summary.ModelRun.IsZero() {
		attrs = append(attrs, "model_run", summary.ModelRun.UTC().Format(time.RFC3339))
	}
	if err != nil {
		attrs = append(attrs, "failure_category", pointFailureCategory(err))
	}
	slog.New(slog.NewJSONHandler(w, nil)).Info("forecast point finished", attrs...)
}

func pointFailureCategory(err error) string {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "canceled"
	}
	var operation interface{ Operation() string }
	if errors.As(err, &operation) {
		return operation.Operation()
	}
	return "query"
}

func writePointResult(w io.Writer, result pointquery.Result) {
	horizon := valueHorizon(result.Values)
	run := "-"
	if !result.ModelRun.IsZero() {
		run = formatInstant(result.ModelRun)
	}
	fmt.Fprintf(w, "outcome: %s\nmodel: %s/%s run=%s horizon=%s\ncell_center: %.6f,%.6f\n",
		result.Summary.Outcome, result.Model, result.Grid, run, horizon,
		result.Center.Latitude, result.Center.Longitude)
	seen := make(map[forecast.CanonicalVariable]bool)
	for _, value := range result.Values {
		if !seen[value.Variable] {
			fmt.Fprintf(w, "effective_point: %s %.6f,%.6f\n", value.Variable, value.EffectivePoint.Latitude, value.EffectivePoint.Longitude)
			seen[value.Variable] = true
		}
		fmt.Fprintf(w, "value: %s %s %s=%.6g\n", value.Variable, formatInstant(value.ValidInstant), value.Unit, value.Value)
	}
	for _, absence := range result.Absences {
		fmt.Fprintf(w, "absence: %s %s cause=%s detail=%s\n", absence.SourceField, formatInstant(absence.ValidInstant), absence.Cause, absence.Detail)
	}
	for _, day := range result.SolarDays {
		fmt.Fprintf(w, "solar: %04d-%02d-%02d sunrise=%s noon=%s sunset=%s\n", day.Date.Year, day.Date.Month, day.Date.Day,
			formatInstant(day.Sunrise), formatInstant(day.SolarNoon), formatInstant(day.Sunset))
	}
	for _, absence := range result.SolarAbsences {
		fmt.Fprintf(w, "solar_absence: %04d-%02d-%02d cause=%s detail=%s\n", absence.Date.Year, absence.Date.Month, absence.Date.Day, absence.Cause, absence.Detail)
	}
}
