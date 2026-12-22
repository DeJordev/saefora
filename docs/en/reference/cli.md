# CLI reference

[Galego](../../reference/cli.md)

Run commands from the repository root with `go run ./cmd/admin` or `go run ./cmd/worker`. Every command level supports `--help` without connecting to PostgreSQL.

| Command after `go run ./cmd/` | Arguments | Requires |
|---|---|---|
| `admin forecast target register` | `--source-capability <s> --source-reference <s> --latitude <f> --longitude <f>` | `DATABASE_URL` |
| `admin forecast target list` | `[--state active\|all]`; defaults to `active` | `DATABASE_URL` |
| `admin forecast target deactivate` | `--source-capability <s> --source-reference <s>` | `DATABASE_URL` |
| `admin forecast target reactivate` | `--source-capability <s> --source-reference <s>` | `DATABASE_URL` |
| `admin forecast point` | `--latitude <f> --longitude <f>` | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `admin forecast status` | None | `DATABASE_URL` |
| `admin hiking evaluate` | `--duration <1-12> --target-revision <id>[@<altitude>]` repeated 1–5 times | `DATABASE_URL` |
| `admin hiking evaluate` | `--duration <1-12> --latitude <f> --longitude <f> [--altitude <m>]` | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `admin route import` | `--gpx <file> --source <description>` | `DATABASE_URL` |
| `admin route inspect` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
| `admin route edit` | `--route-id <UUID> --revision <number> --file <path.json>` | `DATABASE_URL` |
| `admin route readiness` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
| `admin route duplicates` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
| `admin route resolve-duplicate` | `--route-id <UUID> --revision <number> --actor <name> --decision <path.json>` | `DATABASE_URL` |
| `admin route validate` | `--route-id <UUID> --revision <number> --actor <name> [--finding <path.json>]` | `DATABASE_URL` |
| `admin route approve` | `--route-id <UUID> --revision <number> --actor <name>` | `DATABASE_URL` |
| `admin route reject` | `--route-id <UUID> --revision <number> --actor <name>` plus one or more `--reason <text>` | `DATABASE_URL` |
| `admin route correct` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
| `admin route publish` | `--route-id <UUID> --revision <number> --actor <name>` | `DATABASE_URL` |
| `admin route withdraw` | `--route-id <UUID> --revision <number> --actor <name> --reason <text>` | `DATABASE_URL` |
| `admin route lift-sync-block` | `--route-id <UUID> --revision <number> --actor <name> --reason <text>` | `DATABASE_URL` |
| `admin route reconcile` | `[--limit <number>]` | `DATABASE_URL` |
| `admin route sync-routes` | `[--source osm\|xunta] [--dataset <NNNN>] [--max-new <N>]` | `DATABASE_URL`, network access to Xunta open data, Overpass API, OSM API, and IGN WCS |
| `worker forecast sync` | None | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `worker forecast prune` | None | `DATABASE_URL` |
| `worker observations sync` | None | `DATABASE_URL` |

`--latitude` and `--longitude` take WGS 84 decimal degrees (`[-90, 90]` and `[-180, 180]`). `--source-capability` names the origin and `--source-reference` names the item within it. Repeating `register` with the same reference and coordinate is idempotent; changing the coordinate opens a new revision. `deactivate` and `reactivate` are also idempotent. `list --state all` includes inactive references.

## Status and output

`admin forecast target` prints one reference per line to stdout; when empty, `list` prints `no forecast targets found`. `status` prints `run:`, `last_completed:`, `last_successful:`, `archive_gaps:`, and the latest `prune` (plus `unfinished:` and `last_successful_prune:` when present). Run pointers distinguish `observed` from `promoted`, using `-` when absent. Jobs include outcome, safe failure category, UTC timestamps, and counters (including retries and gaps).

`point` prints `outcome`, model/grid, run, horizon, and cell center, followed by `effective_point`, `value`, `absence`, `solar`, and `solar_absence` as available. Possible outcomes are `cache_hit`, `cache_filled`, `uncached_no_run`, `uncached_stale_run`, and `uncached_solar_failed`.

`admin hiking evaluate` evaluates 1–5 monitored target revisions in the order supplied. You can repeat a revision with different altitudes; each occurrence counts as its own point. `--duration` takes integer hours; optional altitude is a finite value in meters between `-500` and `9000` (unknown if omitted). It reads only the promoted 1 km WRF run and does not need `METEOSIX_API_KEY`. Output is meant for humans, not scripts: policy, model, grid, run, age, requested and effective points, and per-window indicators, limiting condition, absences, and warnings (UTC timestamps, values with units). An empty horizon prints `no_horizon` or `horizon_shorter_than_duration`.

With coordinates, the query is ephemeral and the input is never stored. Output shows `cell_center` (the normalized cell center), never `requested` or the raw input coordinate. Any response containing numeric values is evaluated even if uncached. No values exits `1` with `no_usable_run`; values without fitting windows exits `0` with the empty-horizon reason. Both input modes are mutually exclusive, and coordinates require `METEOSIX_API_KEY` (never printed or logged).

In this command, `unknown_target_revision` exits `2` and `no_promoted_run` exits `1`. Operational failures exit `1` with a safe message, never exposing the database URL or input coordinate.

`admin route import` creates a private draft from a local GPX file (max 10 MiB) and a non-empty source description. On success it writes `route_id` (UUID), `revision_id` (internal), and `revision_number` (`1`) to stdout. It never prints GPX data, coordinates, or public links.

`admin route inspect` reads an exact draft revision by UUID and positive `INTEGER` revision number. It prints `route_id`, `revision_id`, `revision_number`, `status: draft`, the single-line control-escaped source description, distance in meters, ascent (or `absent`), point count, and UTC creation timestamp. It omits GPX, coordinates, private permission evidence, and public links.

For `import` and `inspect`, an oversized GPX (> 10 MiB), read error, invalid GPX, bad flags, or missing draft exits `2` without leaking local paths or GPX content. Missing or invalid `DATABASE_URL` exits `2`; connection or persistence failures exit `1` without SQL or PostgreSQL details.

`sync`, `prune`, and `point` write a JSON operational summary to stderr; help and requested output go to stdout, and errors go to stderr. Summaries never include keys or authenticated URLs. Exit codes: `0` success or help, `2` invalid arguments or config, `1` operational failure. Under `go run`, Go may also print `exit status N` to stderr; for automation, compile the binary and check its exit code directly.

See [environment variables](environment.md) and [controlled values](schema.md#controlled-values).

The live MeteoSIX check is manual and separate from CI: `go test -count=1 -tags=live ./tests/provider/...`. Without `METEOSIX_API_KEY`, it skips before making any network call and never prints the key or authenticated URL.

## Editorial route review

Editorial `admin route` commands act on an exact revision (`--route-id` and `--revision`). None of them publish the route: an approved revision stays private and `current_public_revision_id` does not move. No raw SQL or `METEOSIX_API_KEY` is needed.

`resolve-duplicate`, `validate`, `approve`, and `reject` record an audited decision with `--actor` (non-empty, not whitespace-only) and a UTC timestamp captured once per invocation. Commands never retry automatically: if a connection drops and you are unsure what landed, check with `inspect` or `readiness` first, since each call is a new request with its own timestamp. `reject` preserves the order of `--reason` flags (none may be empty).

### JSON files

`--file`, `--decision`, and `--finding` read a regular local file up to 1 MiB holding one JSON object (no stdin or inline JSON). Missing, unreadable, oversized, malformed, or trailing-data files exit `2`. Unknown keys or wrong types exit `2` naming only the key. Errors never print file paths or contents. Dates use RFC 3339 with explicit offset (for example `2026-09-27T09:00:00+02:00`) and are stored in UTC.

The `edit` file is a partial update: omitted keys keep their stored value and `null` clears an optional field. Empty objects are rejected.

| Keys | Value |
|---|---|
| `source` | Non-empty string; `null` not allowed. |
| `name_gl`, `short_description_gl`, `name_es`, `short_description_es`, `author`, `rights_description`, `public_attribution`, `permission_evidence_reference`, `editorial_ascent_source` | String or `null`. |
| `rights_basis` | `license`, `express_permission`, or `null`. |
| `rights_review_status`, `access_review_status` | `pending`, `permitted`, `denied`, or `null`. |
| `rights_reviewed_at`, `access_reviewed_at`, `permission_expires_at` | RFC 3339 timestamp or `null`. |
| `intended_duration_minutes` | Positive integer or `null`. |
| `editorial_ascent_meters` | Finite non-negative number or `null`, always paired with its source. |
| `spanish_reviewed` | Boolean; `null` not allowed. |
| `points` | Ordered list of `{"gpx_index": n, "editorial_altitude": {"altitude_meters": m, "source": "..."}}`; `editorial_altitude` is optional. |

`points` replaces the whole selection (`gpx_index` starts at `0`; `[]` clears it). `spanish_reviewed` marks only the already-saved Spanish copy: if the same file edits `name_es` or `short_description_es`, Spanish review reverts to pending and must be marked in a later edit. Indices, point order, and allowed values are checked on save.

Editing a draft updates the same revision number. Editing a validated, approved, published, or last-published withdrawn revision creates a new linked draft and leaves the original frozen (stdout prints the new number). Rejected revisions are corrected with `correct`. The public revision never changes until another one is published.

The `resolve-duplicate` file carries `kind`, `candidate_route_ids`, and `candidate_revision_ids` copied from the full `duplicates` report. `kind: "existing_route"` adds `target_route_id` (must appear in the candidates) and omits `reason`. `kind: "distinct_identity"` adds a non-empty `reason` and omits `target_route_id`. Source route/revision, actor, and timestamp always come from the command. If candidates changed in the meantime, it exits `2` and asks you to re-run `duplicates`. Revisions with no candidates need no resolution.

The `--finding` file requires `boundary_edition`, `track_identity`, `affected`, `reviewer`, `reviewed_at`, `evidence`, `rationale`, and `whole_route_in_galicia`. Copy the first three from `readiness` for that same revision. `reviewed_at` is the human review date (separate from the decision timestamp). `validate` accepts only an affirmative, complete, matching finding for a track inside the 40 m review band; a finding cannot override a clear exit outside Galicia, and stale or unnecessary findings block validation. `approve` re-checks the stored finding and takes no file.

### Output and privacy

Successful output goes to stdout as `label: value` lines:

- **`edit`**: `route_id`, `revision_id`, `revision_number`, and `state: draft`.
- **`readiness`**: `route_id`, `revision_number`, `ready`, `evaluated_at`, `geographic_status`, `geographic_reason`, `boundary_edition`, `track_identity`, and `affected` (`absent` when missing). Followed by one `blocker: field=... code=... message=...` line per blocker, or `blockers: none`. Reports with blockers still exit `0` and change no state.
- **`duplicates`**: one `candidate:` line per matching route in stable order (UUID, `kind=exact|likely`, `published`, `revision_ids`, `revision_numbers`), or `candidates: none`. Incomplete or failed searches exit `1`, never an empty list. Searches become incomplete only when more than 100 revisions of other routes can match (within 100 m and up to 15% length difference); non-matching neighbors do not count.
- **`resolve-duplicate`**: `decision_id` and `decision`. `existing_route` adds the new private route/revision and origin (`source_route_id`, `source_revision_number`); `distinct_identity` prints the retained route and revision.
- **`validate`, `approve`, and `reject`**: `route_id`, `revision_number`, `state`, and `decision_id`.
- **`correct`**: `route_id`, `source_revision_number`, the new draft's `revision_number`, and `state: draft`.

When `validate` or `approve` hits blockers, stderr gets `route revision has unresolved blockers; no decision was recorded` plus every blocker, exiting `2` without recording a decision.

Commands never print raw GPX, geometry, permission-evidence references, finding evidence/rationale, rejection reasons, distinct-identity rationale, private titles, or audit history (raw or encoded). Dynamic values are escaped so control characters cannot forge lines.

Exit codes:

- **0**: succeeded or help.
- **2**: invalid input or config, missing revision, disallowed transition, stale candidate set, conflict with a stored decision, or fixable editorial blocker.
- **1**: operational failure (database, geographic check, duplicate search, or corrupt stored data).

Missing or malformed `DATABASE_URL` exits `2`; connection failures with a valid URL exit `1`.

### Example: reject and correct

IDs are illustrative; `$ROUTE` is the UUID printed by `import`.

```text
$ admin route reject --route-id $ROUTE --revision 1 --actor editor \
    --reason "Missing public attribution" --reason "Recheck access"
route_id: 3f6c1a0e-5b7d-4c2a-9e8f-1a2b3c4d5e6f
revision_number: 1
state: rejected
decision_id: 12

$ admin route correct --route-id $ROUTE --revision 1
route_id: 3f6c1a0e-5b7d-4c2a-9e8f-1a2b3c4d5e6f
source_revision_number: 1
revision_number: 2
state: draft

$ admin route edit --route-id $ROUTE --revision 2 --file attribution.json
$ admin route validate --route-id $ROUTE --revision 2 --actor editor
$ admin route approve --route-id $ROUTE --revision 2 --actor reviewer
```

Revision 1 stays rejected with its reasons. Revision 2 goes through all checks again before becoming approved and private.

### Publishing, replacing, and restoring

`admin route publish` registers the 3–5 forecast targets of an approved revision and publishes it only once all are ready. It requires `--route-id`, `--revision`, and non-empty `--actor`, with no `METEOSIX_API_KEY` or live provider calls. Revisions that are only validated, rejected, have expired permission, or have a closed staging record cannot be published.

The same command handles first publication, replacing the public revision with a newer approved one, and restoring a withdrawn route under the same UUID. To fix a live route, edit its public revision (creating a new draft), validate, and approve: the previous revision keeps serving while the new targets prepare. A withdrawn route only returns via a newly approved revision; withdrawn or superseded revisions cannot be republished.

The command reads public state before preparing targets. If another decision changes it in the meantime, it exits `2` without changing public state and leaves the new revision's targets prepared privately (stated in the error). Re-run against the new state.

On success it prints `route_id`, `revision_number`, `state: published`, `decision_id`, and one `target_revision_id` per point in editorial order. Replacements and restorations add `replaced_revision_number` and `replaced_target_retirement` (`retired` or `pending`). It then retires the old revision's forecast references without touching shared coordinates used by the new revision. If any retirement fails, publication stands, exit code is `0`, output shows `pending`, and stderr warns; repeating the command retries only pending retirements.

GPX, coordinates, and private evidence are never printed. Repeating the command for the same live revision returns the original decision (even with another actor). Failures before commit print no success; partial target preparation stays recoverable and the prior public state remains intact. Re-run to finish or detect a lost commit response. Disallowed transitions or conflicts exit `2`; operational failures or corrupt data exit `1`.

```text
$ admin route publish --route-id $ROUTE --revision 2 --actor editor
route_id: <UUID>
revision_number: 2
state: published
decision_id: <id>
target_revision_id: <id>
target_revision_id: <id>
target_revision_id: <id>
replaced_revision_number: 1
replaced_target_retirement: retired
```

### Withdrawal

`admin route withdraw` removes a route from the public catalog. It requires `--route-id`, `--revision`, non-empty `--actor`, and non-empty `--reason`. `--actor` may not start with `sync:` (reserved for sources; exits `2` unchanged). The revision must be the route's current public revision; otherwise (or if never public or missing) it exits `2`. Expired permission does not block withdrawal, and no `METEOSIX_API_KEY` is needed.

Once committed, the route stops appearing in future public reads while retaining its ID, public revision, history, and forecast archive. Other revisions stay untouched. It then retires that revision's forecast references without affecting other revisions, routes, or capabilities sharing coordinates. If retirement fails, withdrawal stands, exit code is `0`, output shows `target_retirement: pending`, and stderr warns.

Repeating a manual withdrawal (even with a different actor or reason) returns the original decision and resumes only pending retirements. Restoring requires publishing a newly approved revision via `admin route publish`.

If the route has a source identity, the same transaction sets a republish block so no synced revision can publish while active. Repeating withdrawal does not duplicate the block, and manual routes are never blocked. If the source already withdrew the revision, it exits `2` (source withdrawals allow later synced restorations).

On success it prints `route_id`, `revision_number`, `state: withdrawn`, `decision_id`, and `target_retirement` (`retired` or `pending`). The reason goes only to the audit log, never stdout (nor GPX, coordinates, or private evidence). Operational failures exit `1` with a safe retry message.

```text
$ admin route withdraw --route-id $ROUTE --revision 2 --actor editor \
    --reason "Permission withdrawn by author"
route_id: <UUID>
revision_number: 2
state: withdrawn
decision_id: <id>
target_retirement: retired
```

### Lifting a republish block

`admin route lift-sync-block` takes `--route-id`, the `--revision` that caused the block, an `--actor` without the `sync:` prefix, and a `--reason`. It logs actor, reason, and timestamp in the audit trail without changing route visibility. Repeating it returns the original lift (even with another actor or reason). Synced revisions admitted before the lift remain blocked.

Exit `0` confirms and prints `route_id`, `revision_number`, `sync_block: lifted`, `lifted_at` (UTC), and `lifted_through_revision` (highest revision number at lift time). Missing block, wrong revision, or invalid flags exit `2`; operational failures exit `1`. Help works offline.

### Reconciliation

`admin route reconcile [--limit <number>]` runs one bounded pass (manual or scheduled), with no daemon, immediate retry, or `METEOSIX_API_KEY`. `--limit` is a decimal integer from `1` to `100` (default `100`); anything outside exits `2` before opening PostgreSQL.

A route stops being eligible the moment its permission expires (`permission_expires_at <= now`), without waiting for this command. `reconcile` only **records** that expiry (`route_permission_expiries`, no actor) and retires its forecast references without touching the public pointer, history, or archive. Already withdrawn or superseded revisions are not recorded as expired.

Within the same pass and budget, it closes privately staged drafts with expired permission and resumes pending retirements (expiry, cancellation, withdrawal, or replacement) using one captured timestamp. Context cancellation stops the pass while preserving completed work. It handles up to `--limit` distinct revisions (never twice) from one shared queue (never-attempted first, then oldest attempt). Attempts are recorded before acting so one failure never blocks the queue; if recording the attempt fails, the pass stops. Only that revision's own references are retired.

Output prints one line per processed revision plus totals:

```text
$ admin route reconcile --limit 10
revision: route_id=<UUID> revision_number=2 category=public_expiry expiry_recorded=true target_retirement=retired
revision: route_id=<UUID> revision_number=1 category=released expiry_recorded=false target_retirement=pending problem=retirement_pending
limit: 10
limit_reached: false
processed: 2
expiries_recorded: 1
retired: 1
pending: 1
failed: 0
```

`category` is `public_expiry`, `private_expiry`, `cancelled`, or `released` (withdrawn or replaced). `expiry_recorded` is true when this pass saved the expiry or closure. `target_retirement` is `retired` or `pending`; `problem` appears only for safe failures (`retirement_pending`, `storage_failure`, or `failure`). Totals can overlap.

The same command then assigns the missing concellos of public revisions, with a separate budget of `--limit` revisions. A revision belongs to every concello holding at least 10 % of its length, or only to the longest one when none does. When revisions were pending it prints `territory_pending` and `territory_assigned`. A route without a concello stays published; a failure returns `1` and the next pass retries.

Exit `0`: empty queue or all attempted work finished (`limit_reached: true` is not an error; run another pass). Exit `1`: any failure or pending retirement (stderr counts them), or database error/cancellation; completed work stays saved and reruns resume without duplicates. Never prints permission evidence, GPX, coordinates, reasons, or registry references.

### Route sync

`admin route sync-routes [--source osm|xunta] [--dataset NNNN] [--max-new N]` fetches open sources and applies them to the catalog using IGN's MDT25 WCS elevation data. Without `--source`, it runs Xunta then OSM; a failure in one source or dataset does not stop the next.

- `--source xunta` fetches metadata pages and KMZ files for datasets `0004`, `0049`, `0076`, `0255`, `0256`, `0258`, `0259`, `0390`, and `0391` in that order (by stage code inside each). A stage publishes only if its length is within 85%–115% (inclusive) of the official length pinned from caminodesantiago.gal; missing official length skips as `unverified_length`, out of band skips as `length_out_of_range`. Duplicates in later datasets skip as `duplicate`. Only `0049`, `0256`, and `0390` list stages on their page: when page and KMZ agree, the scope is `complete: true` and missing known stages are withdrawn (or discarded if never public). Other datasets or unrecognized pages add/update routes without withdrawing on absence. Failed fetches or invalid geometries keep the current revision.
- `--source osm` queries Overpass (`overpass-api.de`) for `type=route` relations with `route=hiking` or `foot` inside Galicia, then downloads from the official OSM API (ascending ID) those carrying a single `PR-G`, `GR`, or `SL-G` ref. Both APIs receive `User-Agent: saefora/1.0 (+https://github.com/DeJordev/saefora)` (`overpass-api.de` returns `406` without contact info). The inventory is `complete: true` if there is no `remark`, it starts with the Galicia area, its final count matches with no duplicate IDs, its database is at most 48 h old, and it holds at least 80% of the last archived complete inventory. Otherwise it prints `incomplete: inventory_incomplete` or `incomplete: inventory_drop`, still updates received relations, and skips absence withdrawals. With a complete inventory and no `--max-new`, missing synced routes are checked on the OSM API: `410` or `404` withdraws; dropped ref withdraws; still admitted skips as `inventory_discrepancy`; lookup error counts as failed. Downloaded relations losing their admitted ref are withdrawn (or discarded if never public); failed downloads keep their current revision.

`--dataset` requires `--source xunta`. `--max-new N` (`1`–`10000`) caps newly admitted routes across the run: known routes still update, and extra valid new routes skip as `deferred_max_new` without failing. Setting `--max-new` disables absence withdrawals (`absence_withdrawals: disabled_by_max_new`, `absence_disabled_by_max_new`, and OSM skips absence checks). Invalid combinations exit `2` before opening PostgreSQL.

Only one sync per source and dataset runs at a time. Each scope holds a lock during fetch and apply; if another process holds it, that scope is skipped with a stderr notice and the command moves on.

Output prints scope metadata, one line per identity, capture notes, and totals:

```text
$ admin route sync-routes --source osm
source: osm
complete: true
record: identity=osm:relation/5434597 outcome=added route_id=<UUID> revision_number=1
note: identity=osm:relation/5434597 text="pruned dangling way 1474358700 (6.7 m)"
added: 1
changed: 0
unchanged: 0
withdrawn: 0
discarded: 0
omitted: 0
failed: 0
```

`outcome` is `added`, `changed`, `unchanged`, `withdrawn`, `discarded`, `omitted`, or `failed`. `omission` gives the reason (`ref_not_admitted`, `missing_name`, `invalid_track`, `discontinuous_track`, `unverified_length`, `length_out_of_range`, `elevation_unavailable`, `deferred_max_new`, `absence_disabled_by_max_new`, `inventory_discrepancy`, `duplicate` with `conflict_route_id`, `withdrawn`, or `sync_blocked`). `problem` uses safe categories only (`relation_gone`, `relation_not_found`, `osm_unavailable`, `osm_inventory_unavailable`, `elevation_service_unavailable`, `retirement_pending`, `conflict`, `canceled`, `storage_failure`, `target_registry_failure`, or `error`). Notes record capture adjustments such as pruned dangling ways or joined consecutive segments. Each Xunta scope adds `dataset`, and `scope_error` appears on scope failure (Xunta errors report `error`).

Exit `0`: no failures or pending work (omissions are not errors). Exit `1`: any failed record or pending retirement, scope failure, concurrent sync lock, database error, or cancellation before starting a source (the last stderr line counts pending entries and scopes, e.g. `error: 1 scopes failed; repeat the command to retry`). Reruns retry safely without duplicating routes; unchanged sources report `unchanged`. Exit `2`: invalid flags or missing/invalid `DATABASE_URL`.

### Example: boundary review and duplicate

```text
$ admin route readiness --route-id $ROUTE --revision 1
...
geographic_status: needs_review
geographic_reason: boundary_uncertain
boundary_edition: cnig-2026-07-28
track_identity: <track hash>
affected: <affected segment or point>
blocker: field=geography code=boundary_uncertain message=...

$ admin route validate --route-id $ROUTE --revision 1 --actor editor \
    --finding finding.json

$ admin route duplicates --route-id $ROUTE --revision 1
route_id: 3f6c1a0e-5b7d-4c2a-9e8f-1a2b3c4d5e6f
revision_number: 1
candidate: route_id=9d0e... kind=exact published=false revision_ids=41 revision_numbers=1

$ admin route resolve-duplicate --route-id $ROUTE --revision 1 \
    --actor editor --decision duplicate.json
decision_id: 7
decision: distinct_identity
route_id: 3f6c1a0e-5b7d-4c2a-9e8f-1a2b3c4d5e6f
revision_number: 1
```

`finding.json` copies `boundary_edition`, `track_identity`, and `affected` from the report and adds the human review:

```json
{"boundary_edition": "cnig-2026-07-28", "track_identity": "<track hash>",
 "affected": "<affected segment or point>", "reviewer": "reviewer",
 "reviewed_at": "2026-09-27T09:00:00+02:00", "evidence": "<internal ref>",
 "rationale": "<rationale>", "whole_route_in_galicia": true}
```

`duplicate.json` copies the full candidate set from the report:

```json
{"kind": "distinct_identity", "candidate_route_ids": ["9d0e..."],
 "candidate_revision_ids": [41], "reason": "<rationale>"}
```

## Observation archive

`worker observations sync` uses `DATABASE_URL` and needs no MeteoGalicia credentials. After running migrations, schedule it once a day. The first run requests the current year and the ten previous years through yesterday (UTC); later runs resume from each station's last successful day with a 30-day overlap to pick up revisions. Only one process runs at a time; on failure it exits with an error while keeping already completed batches.

Hourly details load on demand when a day opens in the explorer. The API needs outbound access to MeteoGalicia's public hourly endpoint for windows not yet archived. The daily sync enforces a 90-day retention on raw responses, including hourly ones.

Back to the [reference index](README.md).
