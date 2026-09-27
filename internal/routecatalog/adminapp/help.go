package adminapp

import (
	"fmt"
	"io"
)

func printRouteHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin route <command>

Commands:
  import     --gpx <file> --source <description>
  inspect    --route-id <UUID> --revision <number>
  edit       --route-id <UUID> --revision <number> --file <path.json>
  readiness  --route-id <UUID> --revision <number>
  duplicates --route-id <UUID> --revision <number>
  resolve-duplicate --route-id <UUID> --revision <number> --actor <name> --decision <path.json>

Run 'admin route <command> --help' for a command's flags.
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
