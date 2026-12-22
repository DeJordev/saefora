# Published route evaluation

[Galego](../../explanation/route-evaluation.md)

`internal/routeexperience` pairs a published route with [hiking condition evaluation](hiking-evaluation.md) for its points. This covers the `evaluate` use case; [`GET /api/v1/routes/{routeId}/evaluation`](../reference/http-api.md#route-evaluation) exposes its public projection without server-only fields.

## One revision per response

The use case accepts only the route UUID. It reads the live revision once (editorial metadata, planned duration, and each point's confirmed forecast target in editorial order; see [route lifecycle](route-lifecycle.md)). Multiple points can share a target while keeping their own altitude.

Evaluation duration is `ceil(minutes / 60)`: 61 minutes evaluates as 2 hours. Past 12 hours it returns `unsupported_duration` without reading forecasts. Otherwise it evaluates every point against the same promoted 1 km WRF run and one consultation timestamp.

Afterward, it re-checks that the same revision is still published and eligible. If withdrawn or expired, nothing is returned. If replaced, it discards everything and retries once against the new revision, keeping the same consultation timestamp and remaining timeout; a second swap fails with no result.

## Evaluation statuses

| Status | Meaning |
|---|---|
| `ready` | Candidate windows exist (favorable or not); evaluator output is kept as-is. |
| `no_forecast` | `no_promoted_run` (no promoted run) or `no_horizon` (run exists, no values from the first candidate start). |
| `insufficient_horizon` | `horizon_shorter_than_duration`: horizon ends before the route fits. |
| `unsupported_duration` | Rounded duration exceeds 12 hours. |
| `temporary_failure` | Evaluator failed while the route remained live (cause stays server-side). |

Unknown target references or rejected evaluator requests are integration bugs, not bad weather; they surface as `temporary_failure` only when the final check confirms the revision.

## Operation failures and server-only data

Unavailable routes always yield the same error with no reason. Read/check failures return no data. The total budget (retry included) is 5 seconds (or the caller's earlier deadline); cancellation and timeout always win and never turn into `temporary_failure`.

Internal results hold the revision ID, target IDs, and failure causes. The HTTP layer strips all three, tagging points by editorial order and replacing the revision ID with a publication token.

Back to [explanations](README.md).
