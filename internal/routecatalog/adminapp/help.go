package adminapp

import (
	"fmt"
	"io"
)

func printRouteHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route <command>

Commands:
  import             --gpx <file> --source <description>
  inspect            --route-id <UUID> --revision <number>
  edit               --route-id <UUID> --revision <number> --file <path.json>
  readiness          --route-id <UUID> --revision <number>
  duplicates         --route-id <UUID> --revision <number>
  resolve-duplicate  --route-id <UUID> --revision <number> --actor <name> --decision <path.json>
  validate           --route-id <UUID> --revision <number> --actor <name> [--finding <path.json>]
  approve            --route-id <UUID> --revision <number> --actor <name>
  reject             --route-id <UUID> --revision <number> --actor <name> --reason <text>...
  correct            --route-id <UUID> --revision <number>
  publish            --route-id <UUID> --revision <number> --actor <name>
  withdraw           --route-id <UUID> --revision <number> --actor <name> --reason <text>
  lift-sync-block    --route-id <UUID> --revision <number> --actor <name> --reason <text>
  reconcile          [--limit <number>]
  sync-routes        [--source osm|xunta] [--dataset NNNN] [--max-new N]

Approval never publishes a route. Run 'admin route <command> --help' for a
command's flags.
`)
}

func printPublishHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route publish --route-id <UUID> --revision <number> --actor <name>

Stages the approved revision's ordered forecast targets, then publishes it:
first publication, replacement of the public revision, or restoration of a
withdrawn route. The old public revision stays usable until the switch. A
repeat confirms the original decision and retries pending retirement of the
replaced revision's forecast targets. Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      revision number (positive integer)
  --actor string      editor recorded with the decision
`)
}

func printWithdrawHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route withdraw --route-id <UUID> --revision <number> --actor <name> --reason <text>

Withdraws the route's public revision: the route stops being public at once
and keeps its identity, history and forecast archive. The revision must be the
current public one. Its forecast target references are then retired; when that
stays incomplete the withdrawal stands and the command reports the retirement
as pending. A repeat returns the original decision and retries only pending
references. Restoring the route needs a new approved revision published with
'admin route publish'. The reason is stored in the audit and never printed.
Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      public revision number (positive integer)
  --actor string      editor recorded with the decision
  --reason string     administrative reason recorded with the decision
`)
}

func printLiftSyncBlockHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route lift-sync-block --route-id <UUID> --revision <number> --actor <name> --reason <text>

Lifts the manual republication block on the named withdrawal. The command
leaves route visibility unchanged. A repeat confirms the original lift.
Sync revisions already admitted at the time of the lift cannot be published.
The actor and reason are recorded privately. Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      blocked withdrawal's revision number (positive integer)
  --actor string      editor recorded with the lift (the sync: prefix is reserved)
  --reason string     administrative reason recorded with the lift
`)
}

func printReconcileHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route reconcile [--limit <number>]

Runs one bounded pass, manually or from an external scheduler. It records the
permission expiry of public routes, closes private stagings whose permission
expired and retries forecast target retirement still pending after an expiry,
a cancellation, a withdrawal or a replacement. A route is already hidden at
its expiry instant; this only records it and retires its references. The pass
processes each revision at most once and stops at the limit, which does not
mean nothing is left: run it again. It prints one line per processed revision
and the counts, never permission evidence or coordinates. It then assigns
missing concellos to public revisions under a separate --limit budget,
reporting territory_pending and territory_assigned when any were pending. Exit
status 1 means a revision failed, its retirement is still pending or concello
assignment failed; repeat the command. Requires DATABASE_URL.

Flags:
  --limit int   maximum revisions to process, from 1 to 100 (default 100)
`)
}

func printImportHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route import --gpx <file> --source <description>

Imports one private route draft from a local GPX file.
Requires DATABASE_URL.

Flags:
  --gpx string      path to the local GPX file (max 10 MiB)
  --source string   editorial source or provenance description
`)
}

func printInspectHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route inspect --route-id <UUID> --revision <number>

Inspects a private route draft revision.
Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      revision number (positive integer)
`)
}

func printReadinessHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route readiness --route-id <UUID> --revision <number>

Reports a private revision's current editorial and geographic blockers,
evaluated now, without changing its state. A blocked report exits 0.
Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      revision number (positive integer)
`)
}

func printEditHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route edit --route-id <UUID> --revision <number> --file <path.json>

Applies one partial editorial update from a local JSON object (max 1 MiB).
Omitted keys keep their value and null clears an optional field. A draft is
edited in place; a validated or approved revision yields a new linked draft.
Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      revision number (positive integer)
  --file string       path to the local JSON editorial patch
`)
}

func printDuplicatesHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route duplicates --route-id <UUID> --revision <number>

Lists every exact and likely duplicate candidate of a revision with its
route, matching revision ids and numbers, kind and publication marker.
Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      revision number (positive integer)
`)
}

func printResolveDuplicateHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route resolve-duplicate --route-id <UUID> --revision <number> --actor <name> --decision <path.json>

Records a duplicate decision for the complete candidate set that
'admin route duplicates' reported, at the current UTC time. The JSON file
(max 1 MiB) holds kind, candidate_route_ids, candidate_revision_ids and
either target_route_id (existing_route) or reason (distinct_identity).
Requires DATABASE_URL.

Flags:
  --route-id string   source route UUID
  --revision int      source revision number (positive integer)
  --actor string      editor recorded with the decision
  --decision string   path to the local JSON duplicate decision
`)
}

func printValidateHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route validate --route-id <UUID> --revision <number> --actor <name> [--finding <path.json>]

Rechecks every editorial, geographic and duplicate gate for a draft at the
current UTC time and freezes it as validated. A route in the boundary review
band needs --finding: a local JSON file (max 1 MiB) with boundary_edition,
track_identity and affected from 'admin route readiness', plus reviewer,
reviewed_at, evidence, rationale and whole_route_in_galicia.
Blockers exit 2 and record nothing. Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      revision number (positive integer)
  --actor string      editor recorded with the decision
  --finding string    optional path to a local JSON manual boundary finding
`)
}

func printApproveHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route approve --route-id <UUID> --revision <number> --actor <name>

Rechecks a validated revision and its stored boundary finding at the current
UTC time and approves it privately. Approval does not publish the route.
Blockers exit 2 and record nothing. Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      revision number (positive integer)
  --actor string      editor recorded with the decision
`)
}

func printRejectHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route reject --route-id <UUID> --revision <number> --actor <name> --reason <text> [--reason <text>...]

Rejects a draft or validated revision at the current UTC time with one or
more actionable reasons, kept in the given order and never printed. The
rejected revision stays intact; use 'admin route correct' to continue.
Requires DATABASE_URL.

Flags:
  --route-id string   route UUID
  --revision int      revision number (positive integer)
  --actor string      editor recorded with the decision
  --reason string     actionable rejection reason (repeatable)
`)
}

func printCorrectHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route correct --route-id <UUID> --revision <number>

Prepares a new private draft from a rejected revision's content. The
rejected revision and its decision stay unchanged. Requires DATABASE_URL.

Flags:
  --route-id string   rejected revision's route UUID
  --revision int      rejected revision number (positive integer)
`)
}
