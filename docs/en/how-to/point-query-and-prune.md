# Run a point query and prune

[Galego](../../how-to/point-query-and-prune.md)

Export `POINT_LATITUDE` and `POINT_LONGITUDE` (WGS 84) in your shell without committing them. Requires `DATABASE_URL` and `METEOSIX_API_KEY`:

```sh
go run ./cmd/admin forecast point --latitude "$POINT_LATITUDE" --longitude "$POINT_LONGITUDE"
```

stdout prints `outcome`, model, grid, run, horizon, and cell center, plus values, absences, and solar data. `cache_hit` reuses a current generation and `cache_filled` just stored one; `uncached_no_run`, `uncached_stale_run`, and `uncached_solar_failed` serve data without saving a complete generation ([point-query cache](../explanation/point-cache-and-privacy.md)).

[`POST /api/v1/location-evaluations`](../reference/http-api.md#location-evaluation) shares this exact technical cache after checking Galicia (neither path registers a monitored target or writes to the archive).

To delete monitored raw responses older than 90 days and stale point generations (`prune` needs only `DATABASE_URL` and never calls MeteoSIX):

```sh
go run ./cmd/admin forecast status
go run ./cmd/worker forecast prune
go run ./cmd/admin forecast status
```

The stderr JSON reports `outcome`, `raw_responses`, and `point_generations`. Normalized values and job summaries remain intact. See [retention and pruning](../explanation/retention.md) before pruning a database you need to keep.

Back to [how-to guides](README.md).
