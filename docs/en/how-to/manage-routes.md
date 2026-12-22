# Manage the editorial route lifecycle

[Galego](../../how-to/manage-routes.md)

Run from the repository root with a migrated database and `DATABASE_URL` exported ([local environment](local-environment.md); commands never load `.env` or require `METEOSIX_API_KEY`). Exact flags, JSON fields, and exit codes live in the [CLI reference](../reference/cli.md).

## Import and prepare a revision

Import only tracks with documented provenance:

```sh
go run ./cmd/admin route import --gpx "$GPX_FILE" --source "$ROUTE_SOURCE"
```

Save `route_id` and `revision_number` into `ROUTE_ID` and `ROUTE_REVISION` (importing never publishes). Inspect, apply a partial JSON edit, and check blockers and duplicates:

```sh
go run ./cmd/admin route inspect --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
go run ./cmd/admin route edit --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --file "$EDITORIAL_FILE"
go run ./cmd/admin route readiness --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
go run ./cmd/admin route duplicates --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
```

The JSON supplies Galician copy, duration, reviewed rights and access, attribution, and 3–5 ordered GPX indices (0-based; `points` replaces the full list; omitted keys stay intact). `readiness` exits `0` even with blockers: check `ready` and `blocker` lines.

If duplicate candidates appear, resolve them using the full reported candidate set:

```sh
go run ./cmd/admin route resolve-duplicate --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR" --decision "$DUPLICATE_DECISION_FILE"
```

If resolution creates a revision on another route, continue with the returned ID and revision number.

## Validate, approve, and publish

```sh
go run ./cmd/admin route validate --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR"
go run ./cmd/admin route approve --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$REVIEW_ACTOR"
go run ./cmd/admin route publish --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR"
```

On the boundary review band, `validate` also requires `--finding "$BOUNDARY_FINDING_FILE"` tied to that revision's report (clear exits outside Galicia cannot be overridden). Confirm `state: published` afterward. On uncertain outcomes, inspect before rerunning. If `publish` fails before swapping, the prior public revision stays live; if it commits with pending target retirement, run `reconcile`.

## Correct, replace, or restore

Editing a frozen or published revision forks a new draft (continue with the printed revision number). For rejected revisions:

```sh
go run ./cmd/admin route correct --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
```

Restoring a withdrawn route follows the same cycle: never reuse old approvals.

## Withdraw and reconcile pending work

```sh
go run ./cmd/admin route withdraw --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR" --reason "$WITHDRAWAL_REASON"
go run ./cmd/admin route reconcile --limit 10
```

`withdraw` requires the current public revision. Exit `0` with `target_retirement: pending` means withdrawal committed while references remain to retire. Rerun `reconcile` after exit `1`, `pending > 0`, or `failed > 0`. Never delete history with raw SQL.

## Lift a republish block

If manually withdrawing a sourced route set a block:

```sh
go run ./cmd/admin route lift-sync-block --route-id "$ROUTE_ID" --revision "$WITHDRAWN_REVISION" --actor "$EDITOR_ACTOR" --reason "$LIFT_REASON"
```

The route stays withdrawn until a newer synced revision is admitted after the lift.

## Sync conflicts and capture outcomes

When a synced entry matches another route's full track, it is skipped with the conflicting UUID, matching revisions, and match kind (live public revisions win, including manual ones). Closed never-published synced revisions and source-withdrawn routes do not block new identities (such as a recreated OSM relation), though they remain visible in editorial search. Manual withdrawals and active sync blocks still block. Writes serialize to prevent races.

The coordinator runs Xunta then OSM. Absence withdrawals require a verified complete inventory, individual absence proof, and matching live revision. Never-published routes are discarded without setting a block. Test this flow locally against synthetic captures:

```sh
make test-integration RUN=TestRouteSourcingCapture
```

## Sync routes from open sources

Syncs the 9 Xunta Camino stage datasets and Galician `PR-G`, `GR`, and `SL-G` hiking relations from OpenStreetMap (needs outbound access to Xunta open data, Overpass, OSM API, and IGN WCS):

```sh
go run ./cmd/admin route sync-routes
```

Use `--source xunta` (optionally `--dataset NNNN`), `--source osm`, or `--max-new N` to grow in batches without enabling absence withdrawals:

```sh
go run ./cmd/admin route sync-routes --source xunta --max-new 3
```

Known routes still update; excess new routes report `deferred_max_new`. Each new route adds 4–5 forecast targets (December 2026 measurements: ~2 s per target; 87 routes / 364 targets finished `worker forecast sync` in 12 min). Trigger forecast sync shortly after a new model run publishes to avoid `run_identity` collisions (see [run and read a forecast sync](run-sync.md)). If Overpass returns `osm_inventory_unavailable`, wait a few minutes and retry.

Xunta stages publish only within 85%–115% of pinned official length; currently only `0049`, `0256`, and `0390` support absence withdrawal when page and KMZ match. On exit `1`, inspect `problem`/`scope_error` and rerun safely. See [route sync](../reference/cli.md#route-sync).

## Check public visibility

```sh
curl -i "$API_BASE_URL/api/v1/routes/$ROUTE_ID"
curl -i "$API_BASE_URL/api/v1/routes?limit=20"
```

Detail returns `200` only while eligible (`404` after withdrawal or expiry). Paginate using `nextCursor` while repeating `limit` and `bbox` ([HTTP API route listing](../reference/http-api.md#route-listing)).

Back to [how-to guides](README.md).
