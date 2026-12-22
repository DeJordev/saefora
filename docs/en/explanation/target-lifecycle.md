# Target reference lifecycle

[Galego](../../explanation/target-lifecycle.md)

`register` links a source identifier to a coordinate. Repeating the same pair keeps the existing association; changing the coordinate closes the old one and opens a new revision. `deactivate` closes the association without erasing history, and `reactivate` reopens it at the last registered coordinate (use `register` to reactivate at a different coordinate).

```mermaid
stateDiagram-v2
    [*] --> Active: register
    Active --> Active: register same coordinate
    Active --> Active: register new coordinate, new revision
    Active --> Inactive: deactivate
    Inactive --> Inactive: deactivate
    Inactive --> Active: reactivate last revision
    Inactive --> Active: register requested revision
```

State belongs to the **source reference**; another reference can keep using the same coordinate revision. Archived data is never reassigned to a newer revision. See the [CLI reference](../reference/cli.md) and [schema](../reference/schema.md).
