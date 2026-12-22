# Operational job states

[Galego](../../explanation/operation-jobs.md)

Every `sync` or `prune` run writes a job row with a start time and a terminal outcome. Until `finished_at` and `outcome` are set, the job stays open (`admin forecast status` can show a newer `sync` still without an outcome).

```mermaid
stateDiagram-v2
    [*] --> SyncOpen: start sync
    SyncOpen --> Complete: all succeeded
    SyncOpen --> Partial: localized failure or absence
    SyncOpen --> Failed: global failure
    SyncOpen --> Canceled: canceled
    SyncOpen --> NoTargets: no active targets
```

```mermaid
stateDiagram-v2
    [*] --> PruneOpen: start prune
    PruneOpen --> Complete: deletion committed
    PruneOpen --> Failed: operational failure
    PruneOpen --> Canceled: canceled
```

Failure categories are closed enums, never raw provider error text. A `partial` sync can still promote its run: job outcome and run status answer different questions. Allowed codes live under [controlled values](../reference/schema.md#controlled-values).
