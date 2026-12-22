# Route lifecycle: revisions, publishing, and recovery

[Galego](../../explanation/route-lifecycle.md)

Every route has a stable UUID and separate editorial revisions. That lets us prepare fixes without changing what visitors currently see. The catalog keeps provenance, decisions, and raw GPX privately, serving only the current eligible public revision.

## From private draft to publication

```mermaid
flowchart LR
    import[Import] --> draft[Draft]
    draft --> validated[Validated]
    validated --> approved[Approved]
    approved --> published[Published]
    draft --> rejected[Rejected]
    validated --> rejected
    rejected --> correction[New draft]
    published --> withdrawn[Withdrawn]
    withdrawn --> correction
```

Validating checks geometry, copy, rights, access, duration, points, and required human reviews, but does not approve. Approving re-checks and records a decision, but does not publish. Publishing is a separate explicit action; every decision logs actor, timestamp, revision, and outcome.

The GPX must carry one continuous WGS 84 track (loops are valid; gaps between segments are never stitched). The full line is checked against the pinned official Galicia boundary ([artifact provenance](../../../internal/galiciaboundary/data/README.md)). Clearly leaving Galicia blocks publication; touching the uncertainty band requires a documented human finding (which cannot override a clear exit). Probable duplicates also require explicit resolution.

A manual revision needs Galician copy, proven rights, attribution, an access review, verifiable ascent, and 3–5 ordered track points. Planned duration (positive editorial minutes) has no publication cap; the 12-hour limit belongs strictly to weather evaluation. Point altitude is optional. Spanish text appears only when both Spanish fields are reviewed. None of this certifies trail safety or current access.

## Frozen content and replacement

Validation freezes the revision. Editing a validated, approved, or live revision (or correcting a rejected one) opens a new draft linked to the original while leaving the public revision untouched until the new one is published.

Before swapping the public pointer, the catalog stages forecast targets for all points. Each reference belongs to an immutable revision and editorial order. The catalog stores returned registry IDs without writing to forecast tables. Partial failures keep durable intent and confirmed IDs so retries finish without half-publishing; the live revision and its targets swap together.

Because the two capabilities do not share one atomic transaction, staging and retirement keep their own recoverable state. Replacing a revision retires only the old revision's references (another origin can keep tracking the same coordinate) and never deletes archived weather data.

## Withdrawal, expiry, and recovery

Editorial withdrawal hides the route as soon as the transaction commits. Permission expiry hides it at the exact expiry timestamp, even before reconciliation runs. Restoring requires validating, approving, and publishing a new revision.

Private staging can close via explicit cancellation (internal operation) or permission expiry; opening a new draft does not close prior staging on its own. If a synced source reverts to the live content, the live revision stays and the pending replacement closes (or reports a retryable conflict if already published).

If retiring old references fails after a close or swap, the public state stands and retirement stays pending. `admin route reconcile` runs one bounded pass to log public expiries, close expired private stagings, and retry pending retirements in fair attempt order (no built-in scheduler or backoff).

## Public boundary

Listing and detail check eligibility at read time, time out after 5 seconds, and send `no-store`. Missing, private, withdrawn, and expired routes all return the same `404`. Pagination is not a snapshot.

Raw GPX, private permission proof, audit history, private revisions, target references, and weather categories are never exposed. Detail returns the unsimplified track, so a very large track can time out on slow clients.

See the [HTTP API reference](../reference/http-api.md) and [schema reference](../reference/schema.md#route-catalog) for exact contracts.
