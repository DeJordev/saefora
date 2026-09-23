package adminapp

import (
	"fmt"
	"io"
)

func printForecastHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin forecast <command>

Commands:
  target register --source-capability <s> --source-reference <s> --latitude <f> --longitude <f>
  target list [--state active|all]
  target deactivate --source-capability <s> --source-reference <s>
  target reactivate --source-capability <s> --source-reference <s>
  point --latitude <f> --longitude <f>
  status

Run 'admin forecast target <command> --help' for a command's flags.
`)
}

func printPointHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin forecast point --latitude <f> --longitude <f>

Shows the current WRF 1 km forecast for the normalized 500 m cell.
Requires DATABASE_URL and METEOSIX_API_KEY.

Flags:
  --latitude float    WGS 84 latitude, between -90 and 90
  --longitude float   WGS 84 longitude, between -180 and 180
`)
}

func printStatusHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin forecast status

Prints the persisted monitored-ingestion status: observed and promoted runs,
the last completed and last successful sync with safe counts, any newer sync
whose outcome was not recorded, and archive gaps. Requires DATABASE_URL.
`)
}

func printTargetHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin forecast target <command>

Commands:
  register --source-capability <s> --source-reference <s> --latitude <f> --longitude <f>
  list [--state active|all]
  deactivate --source-capability <s> --source-reference <s>
  reactivate --source-capability <s> --source-reference <s>
`)
}

func printTargetRegisterHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin forecast target register --source-capability <s> --source-reference <s> --latitude <f> --longitude <f>

Idempotently registers a forecast target for one source reference. Repeating
the same source/coordinate pair returns the same association.

Flags:
  --source-capability string   owning capability registering this target
  --source-reference string    capability-scoped identifier for this target
  --latitude float             WGS 84 latitude, between -90 and 90
  --longitude float            WGS 84 longitude, between -180 and 180
`)
}

func printTargetListHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin forecast target list [--state active|all]

Lists known forecast target references.

Flags:
  --state string   which references to list: "active" (default) or "all"
`)
}

func printTargetDeactivateHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin forecast target deactivate --source-capability <s> --source-reference <s>

Idempotently closes the reference's current association. An already-inactive
reference is left unchanged. To change coordinate, use register instead.

Flags:
  --source-capability string   owning capability that registered this target
  --source-reference string    capability-scoped identifier for this target
`)
}

func printTargetReactivateHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: admin forecast target reactivate --source-capability <s> --source-reference <s>

Idempotently reopens the reference at its last registered coordinate. An
already-active reference is left unchanged. To change coordinate, use
register instead.

Flags:
  --source-capability string   owning capability that registered this target
  --source-reference string    capability-scoped identifier for this target
`)
}
