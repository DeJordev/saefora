# Point-query cache and privacy

[Galego](../../explanation/point-cache-and-privacy.md)

`admin forecast point` validates the WGS 84 coordinate, snaps it to the global 500 m grid, and queries MeteoSIX for the cell center. The exact input coordinate is never cached: generation rows store the cell center as the requested point and the effective point returned by the provider. Every MeteoSIX call (from `api`, `worker`, or `admin`) sends `User-Agent: saefora` and forwards no visitor headers.

```mermaid
sequenceDiagram
    participant A as Admin
    participant C as Cache
    participant M as MeteoSIX
    A->>A: Validate and snap to cell
    A->>C: Read observed run and cell generation
    alt Cache hit
        C-->>A: Immutable generation
    else Miss or newer run
        A->>M: Fetch cell center
        M-->>A: Normalized forecast
        A->>C: Observe run
        A->>M: Fetch solar days if applicable
        A->>C: Store full generation if still current
    end
```

The cache key pairs the observed run with the cell indices. Once a newer run is observed, older generations stop matching and `prune` can remove them (there is no age-based TTL). If the provider returns a stale run, cannot confirm a run, or hits an ordinary solar failure, data may be served without storing a generation.

## Public location consultations

[Location consultation](location-consultation.md) reuses this cache through the API. Here is what enters the system and what gets kept:

| Data | Where it goes | What is stored |
|---|---|---|
| Exact entered or confirmed coordinate | API and query response | Nothing: only the cell and its center are cached |
| Name-search text | API and CartoCiudad search | Nothing |
| Selected result ID | API and CartoCiudad or NGBE lookup | Nothing |
| Visitor headers, IP, or credentials | API | Nothing; never forwarded upstream |
| Cell center and effective source points | MeteoSIX and cache | Technical generation for the observed run |
| Raw MeteoSIX response | Cache | Compressed alongside its generation |
| Coordinate in a shared link | URL fragment only (never sent to the server or in `Referer`) | Nothing |
| Map viewport | IGN tile servers (no `Referer` or site cookies) | Nothing in Sae Fora |

Name searches, resolutions, unconfirmed drafts, out-of-Galicia points, malformed requests, and upstream failures write nothing to PostgreSQL. Accepted consultations only write the technical cell generation (another coordinate inside the same cell reuses it). No table or application log records the input coordinate, search text, or visitor identity. API responses carry `no-store`, errors never echo input, and the web page stores no browser state or telemetry.

These guarantees are verified by local integration tests using controlled sources, tile servers, PostgreSQL/PostGIS, and the local test proxy; they are not an audit of a live deployment or external web-server logs. Sharing a link intentionally shares its coordinates. Upstream providers and IGN handle incoming requests like any server, and Sae Fora cannot control their retention.
