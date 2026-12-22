# Area: hiking evaluation

[Galego](../../areas/hiking.md)

The `hiking-v1` policy evaluates forecast conditions across each candidate window at every evaluation point. It explains the category, missing values, and informational warnings without certifying that a trail is safe.

## Documents

| Type | Document |
|---|---|
| Explanation | [Evaluating conditions for hiking](../explanation/hiking-evaluation.md) |
| Reference | [CLI](../reference/cli.md), [glossary](../reference/glossary.md), [package map](../reference/packages.md) |

## Code

- [`internal/hiking`](../../../internal/hiking): request, forecast input, and result types.
- [`internal/hiking/windows`](../../../internal/hiking/windows): pure `hiking-v1` evaluation core.
- [`internal/hiking/targeteval`](../../../internal/hiking/targeteval): use case for monitored target revisions; reads the promoted run through [`internal/forecast/reads`](../../../internal/forecast/reads).
- [`internal/hiking/pointeval`](../../../internal/hiking/pointeval): use case for single coordinates; evaluates the cell center returned by the query.
- [`internal/hiking/adminapp`](../../../internal/hiking/adminapp): admin diagnostics for monitored revisions and single points.

Back to [documentation](../README.md).
