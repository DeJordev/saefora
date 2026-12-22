package adminapp

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"

	"github.com/DeJordev/saefora/internal/routecatalog/reconcile"
)

var errInvalidLimit = fmt.Errorf("--limit must be an integer from 1 to %d", reconcile.MaxBatch)

// runReconcile runs one bounded reconciliation pass: it records the permission
// expiry of public revisions and retries unfinished forecast target
// retirement, sharing one budget of distinct revisions. The report lists every
// processed revision with safe categories only. The pass then assigns the
// missing concellos of public revisions under a budget of the same size. A pass
// whose attempted work failed or is still pending exits 1 so that a scheduler
// can repeat it; reaching the limit alone does not.
func runReconcile(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	limit, err := parseReconcileArgs(args)
	if err != nil {
		return reportArgError(stdout, stderr, err, printReconcileHelp)
	}
	return withServices(ctx, stderr, connect, func(svc services) int {
		status := reconcileRevisions(ctx, svc.reconcile, limit, stdout, stderr)
		return max(status, assignTerritory(ctx, svc.territory, limit, stdout, stderr))
	})
}

func reconcileRevisions(ctx context.Context, svc reconcileService, limit int, stdout, stderr io.Writer) int {
	report, err := svc.Run(ctx, limit)
	printReconciliation(stdout, report, limit)
	switch {
	case err != nil:
		fmt.Fprintln(stderr, "error: reconciliation stopped before finishing; repeat the command to resume")
		return 1
	case report.Unresolved():
		c := report.Counts()
		fmt.Fprintf(stderr, "error: %d revisions failed or have pending forecast target retirement; repeat the command to retry\n", c.Pending+c.Failed)
		return 1
	}
	return 0
}

// assignTerritory reports only a pass that had revisions to assign. A failure
// leaves those routes published without territory until a later pass.
func assignTerritory(ctx context.Context, svc territoryService, limit int, stdout, stderr io.Writer) int {
	report, err := svc.Assign(ctx, limit)
	if report.Pending > 0 {
		fmt.Fprintf(stdout, "territory_pending: %d\nterritory_assigned: %d\n", report.Pending, report.Assigned)
	}
	if err != nil {
		fmt.Fprintln(stderr, "error: concello assignment failed; repeat the command to retry")
		return 1
	}
	return 0
}

// parseReconcileArgs returns the requested limit, defaulting to the maximum.
func parseReconcileArgs(args []string) (int, error) {
	set := flag.NewFlagSet("admin route reconcile", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	raw := strconv.Itoa(reconcile.MaxBatch)
	set.StringVar(&raw, "limit", raw, "maximum revisions to process")
	if err := set.Parse(args); err != nil {
		return 0, err
	}
	if set.NArg() > 0 {
		return 0, errPositionalArgs
	}
	limit, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || limit < 1 || limit > reconcile.MaxBatch {
		return 0, errInvalidLimit
	}
	return int(limit), nil
}

// printReconciliation writes every processed revision and the counts without
// permission evidence, coordinates, reasons or registry references.
func printReconciliation(w io.Writer, report reconcile.Report, limit int) {
	for _, out := range report.Outcomes {
		fmt.Fprintf(w, "revision: route_id=%s revision_number=%d category=%s expiry_recorded=%t target_retirement=%s",
			out.RouteID, out.RevisionNumber, out.Category, out.ExpiryRecorded, retirementLabel(out.Retired))
		if out.Problem != reconcile.NoProblem {
			fmt.Fprintf(w, " problem=%s", out.Problem)
		}
		fmt.Fprintln(w)
	}
	c := report.Counts()
	fmt.Fprintf(w, "limit: %d\nlimit_reached: %t\nprocessed: %d\nexpiries_recorded: %d\nretired: %d\npending: %d\nfailed: %d\n",
		limit, c.Processed >= limit, c.Processed, c.ExpiriesRecorded, c.Retired, c.Pending, c.Failed)
}
