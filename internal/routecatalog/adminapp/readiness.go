package adminapp

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

var readinessFailures = []safeFailure{
	{readiness.ErrNotFound, 2, "route revision not found"},
	{readiness.ErrInvalidInput, 2, "invalid readiness request"},
	{readiness.ErrCorruptData, 1, "stored route revision data is corrupt"},
	{readiness.ErrSnapshotUnavailable, 1, "could not read route revision"},
	{readiness.ErrGeographyUnavailable, 1, "geographic assessment failed"},
}

// runReadiness reports a revision's current editorial and geographic
// blockers without changing its state. A blocked report is a successful read.
func runReadiness(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	target, err := newRevisionFlagSet("readiness").parse(args)
	if err != nil {
		return reportArgError(stdout, stderr, err, printReadinessHelp)
	}

	svc, closeDB, err := connect(ctx)
	if err != nil {
		return handleConnectError(stderr, err)
	}
	defer closeDB()

	report, err := svc.readiness.ValidateReadiness(ctx, readiness.Input{
		RouteID:        target.routeID,
		RevisionNumber: target.revision,
		EvaluatedAt:    svc.now().UTC(),
	})
	if err != nil {
		return reportFailure(stderr, err, readinessFailures, "could not assess route readiness")
	}
	writeReadinessReport(stdout, report)
	return 0
}

func writeReadinessReport(w io.Writer, report readiness.Report) {
	fmt.Fprintf(w, "route_id: %s\n", report.RouteID)
	fmt.Fprintf(w, "revision_number: %d\n", report.RevisionNumber)
	fmt.Fprintf(w, "ready: %t\n", report.Ready)
	fmt.Fprintf(w, "evaluated_at: %s\n", report.EvaluatedAt.UTC().Format(time.RFC3339))
	writeOptionalLabel(w, "geographic_status", string(report.GeographicStatus))
	writeOptionalLabel(w, "geographic_reason", string(report.GeographicReason))
	writeOptionalLabel(w, "boundary_edition", report.BoundaryEdition)
	writeOptionalLabel(w, "track_identity", report.TrackIdentity)
	writeOptionalLabel(w, "affected", report.Affected)
	writeBlockers(w, report.Blockers)
}

// writeBlockers prints every blocker's safe field, code and message.
func writeBlockers(w io.Writer, blockers []readiness.Blocker) {
	if len(blockers) == 0 {
		fmt.Fprintln(w, "blockers: none")
		return
	}
	for _, b := range blockers {
		fmt.Fprintf(w, "blocker: field=%s code=%s message=%s\n",
			escapeControlCharacters(b.Field), escapeControlCharacters(b.Code), escapeControlCharacters(b.Message))
	}
}

func writeOptionalLabel(w io.Writer, label, value string) {
	if value == "" {
		value = "absent"
	}
	fmt.Fprintf(w, "%s: %s\n", label, escapeControlCharacters(value))
}
