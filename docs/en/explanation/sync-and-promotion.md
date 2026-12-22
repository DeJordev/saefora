# Sync and promotion

[Galego](../../explanation/sync-and-promotion.md)

`worker forecast sync` reads active target references, deduplicates those pointing to the same coordinate revision, and ingests each distinct revision. The first response that confirms model, grid, and run time opens the pass for the whole batch (earlier attempts are recorded against it too). One target failing does not stop the rest; a global failure or cancellation halts the pass without promoting an incomplete run.

```mermaid
sequenceDiagram
    participant W as Worker
    participant T as Target registry
    participant M as MeteoSIX
    participant D as PostgreSQL
    W->>D: Start sync job
    W->>T: List active revisions
    loop Each distinct revision
        W->>M: Fetch forecast and solar data
        M-->>W: Values or localized failure
        W->>D: Archive data and attempt
    end
    W->>D: Promote if all attempts finished
    W->>D: Save outcome and counters
```

Observing a run and promoting it are separate steps. Observing moves the global pointer to the newest seen run and can record a cadence gap. Promoting advances only after every revision in the pass reaches a terminal result and the run is newer than the current promoted one; re-running an older run never moves it backward.

```mermaid
stateDiagram-v2
    [*] --> Registered
    Registered --> Observed: identity confirmed
    Observed --> Promoted: full pass and newer run
    Observed --> Observed: partial pass or rerun
    Promoted --> Promoted: re-fetch of same run
```

`partial` means at least one attempt failed or had an absence, even when the pass was promoted; `failed` marks a global failure. The [schema reference](../reference/schema.md) keeps runs, passes, attempts, and jobs in separate tables.
