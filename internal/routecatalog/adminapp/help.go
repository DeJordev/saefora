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
