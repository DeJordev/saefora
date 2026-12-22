# Retention and pruning

[Galego](../../explanation/retention.md)

`worker forecast prune` deletes monitored raw responses older than 90 days and point-query generations that no longer match the observed run. Normalized values, solar days, run metadata, and operational summaries stay intact: `prune` does not purge the weather archive.

```mermaid
flowchart TD
    start[Start prune job] --> tx[Transaction]
    tx --> raw[Delete expired monitored raw responses]
    raw --> point[Delete stale point generations]
    point --> done{Commit ok?}
    done -->|Yes| complete[Outcome complete and counters]
    done -->|No| rollback[Rollback and outcome failed]
```

Both deletes share one transaction: if either fails, neither commits. Every invocation writes a permanent summary row with outcome and counters (failures and cancellations report zero deletions). Allowed outcome codes live under [controlled values](../reference/schema.md#controlled-values).
