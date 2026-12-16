package adminapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
	xuntaapi "github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

func notesByIdentity(capture routesourcing.Capture) map[syncedroute.Identity][]string {
	notes := make(map[syncedroute.Identity][]string)
	for _, entry := range capture.Records {
		notes[entry.Record.Identity] = append(notes[entry.Record.Identity], entry.Notes...)
	}
	return notes
}

var reportedOutcomes = []routesourcing.Outcome{
	routesourcing.Added, routesourcing.Changed, routesourcing.Unchanged, routesourcing.Withdrawn,
	routesourcing.Discarded, routesourcing.Omitted, routesourcing.Failed,
}

// printReport writes one scope with safe categories only and returns how many
// of its results need a repeat. Each capture note follows its first record.
func printReport(w io.Writer, report routesourcing.ScopeReport, notes map[syncedroute.Identity][]string) unresolved {
	fmt.Fprintf(w, "source: %s\n", report.Scope.Provider)
	if report.Scope.Dataset != "" {
		fmt.Fprintf(w, "dataset: %s\n", report.Scope.Dataset)
	}
	fmt.Fprintf(w, "complete: %t\n", report.Complete)
	if report.Incomplete != nil {
		fmt.Fprintf(w, "incomplete: %s\n", categorize(report.Incomplete, incompleteCategories, "unclassified"))
	}
	if report.AbsenceDisabled {
		fmt.Fprintln(w, "absence_withdrawals: disabled_by_max_new")
	}
	counts := make(map[routesourcing.Outcome]int, len(reportedOutcomes))
	var pending unresolved
	for _, result := range report.Records {
		fmt.Fprintln(w, recordLine(result))
		for _, note := range notes[result.Identity] {
			fmt.Fprintf(w, "note: identity=%s text=%q\n", result.Identity, note)
		}
		delete(notes, result.Identity)
		counts[result.Outcome]++
		if result.Outcome == routesourcing.Failed || result.Err != nil {
			pending.records++
		}
	}
	for _, outcome := range reportedOutcomes {
		fmt.Fprintf(w, "%s: %d\n", outcome, counts[outcome])
	}
	if report.Err != nil {
		fmt.Fprintf(w, "scope_error: %s\n", problemCategory(report.Err))
		pending.scopes++
	}
	return pending
}

func recordLine(result routesourcing.RecordResult) string {
	var line strings.Builder
	fmt.Fprintf(&line, "record: identity=%s outcome=%s", result.Identity, result.Outcome)
	if result.RouteID != uuid.Nil {
		fmt.Fprintf(&line, " route_id=%s", result.RouteID)
	}
	if result.Revision > 0 {
		fmt.Fprintf(&line, " revision_number=%d", result.Revision)
	}
	if result.Omission != nil {
		fmt.Fprintf(&line, " omission=%s", omissionReason(result.Omission))
		var conflict *syncedroute.OmissionError
		if errors.As(result.Omission, &conflict) && conflict.Conflict != nil {
			fmt.Fprintf(&line, " conflict_route_id=%s", conflict.Conflict.RouteID)
		}
	}
	if result.Err != nil {
		fmt.Fprintf(&line, " problem=%s", problemCategory(result.Err))
	}
	return line.String()
}

type category struct {
	err  error
	name string
}

// problemCategories name operational errors without their details, which can
// carry provider or database text.
var problemCategories = []category{
	{osmapi.ErrRelationGone, "relation_gone"},
	{osmapi.ErrRelationNotFound, "relation_not_found"},
	{osmapi.ErrUnavailable, "osm_unavailable"},
	{osmapi.ErrInventoryUnavailable, "osm_inventory_unavailable"},
	{mdt25.ErrUnavailable, "elevation_service_unavailable"},
	{publication.ErrRetirementPending, "retirement_pending"},
	{staging.ErrRetirementPending, "retirement_pending"},
	{publication.ErrConflict, "conflict"},
	{context.Canceled, "canceled"},
	{context.DeadlineExceeded, "canceled"},
	{syncedroute.ErrStorageFailure, "storage_failure"},
	{staging.ErrRegistryFailure, "target_registry_failure"},
}

var omissionCategories = []category{
	{derive.ErrElevationUnavailable, "elevation_unavailable"},
	{derive.ErrInsufficientEvaluationPoints, "insufficient_evaluation_points"},
	{derive.ErrDurationOutOfRange, "duration_out_of_range"},
	{syncedroute.ErrWithdrawn, "withdrawn"},
	{publication.ErrSyncBlocked, "sync_blocked"},
	{routesourcing.ErrDeferredNewRoute, "deferred_max_new"},
	{routesourcing.ErrAbsenceDisabled, "absence_disabled_by_max_new"},
	{xuntaapi.ErrInvalidTrack, "invalid_track"},
	{xuntaapi.ErrDiscontinuousTrack, "discontinuous_track"},
	{xuntaapi.ErrUnverifiedLength, "unverified_length"},
	{xuntaapi.ErrLengthOutOfRange, "length_out_of_range"},
	{routesourcing.ErrInventoryDiscrepancy, "inventory_discrepancy"},
}

// incompleteCategories name why a readable inventory cannot prove an absence.
var incompleteCategories = []category{
	{osmapi.ErrIncompleteInventory, "inventory_incomplete"},
	{routesourcing.ErrInventoryDrop, "inventory_drop"},
}

func problemCategory(err error) string {
	return categorize(err, problemCategories, "error")
}

func omissionReason(err error) string {
	var source *osmapi.Omission
	var catalog *syncedroute.OmissionError
	switch {
	case errors.As(err, &source):
		return string(source.Reason)
	case errors.As(err, &catalog):
		return string(catalog.Reason)
	}
	return categorize(err, omissionCategories, "unclassified")
}

func categorize(err error, categories []category, fallback string) string {
	for _, c := range categories {
		if errors.Is(err, c.err) {
			return c.name
		}
	}
	return fallback
}
