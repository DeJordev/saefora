# First local route publication

[Galego](../../tutorials/first-route-publication.md)

In this walkthrough you import a synthetic track, complete its review, publish it to the local API, and withdraw it. It is not a real trail: text, rights, and access review are simulated solely to learn the workflow. Run it only against a disposable local database, never a real catalog or public API. You do not need a MeteoSIX key or forecast sync.

## 1. Prepare the environment

You need Go, Node, npm, Make, Docker Compose, and `curl`. Prepare a checkout and an empty local database following [local environment setup](../how-to/local-environment.md). Cloning into another folder does not isolate the database (the Compose project and port are the same). If you have data to keep, use a separate environment first.

From the checkout root:

```sh
make bootstrap
make dev-db
make migrate
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
ROUTE_WORK=$(mktemp -d)
```

Input files stay in a temporary directory outside the repository.

## 2. Import the track

Create a continuous four-vertex track with elevation inside Galicia:

```sh
cat > "$ROUTE_WORK/track.gpx" <<'GPX'
<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="Sae Fora tutorial" xmlns="http://www.topografix.com/GPX/1/1">
  <trk><trkseg>
    <trkpt lat="43.0000" lon="-8.0000"><ele>300</ele></trkpt>
    <trkpt lat="43.0010" lon="-8.0010"><ele>310</ele></trkpt>
    <trkpt lat="43.0020" lon="-8.0020"><ele>305</ele></trkpt>
    <trkpt lat="43.0030" lon="-8.0030"><ele>320</ele></trkpt>
  </trkseg></trk>
</gpx>
GPX
go run ./cmd/admin route import --gpx "$ROUTE_WORK/track.gpx" --source 'Local synthetic example'
```

The output prints `revision_number: 1`. Save the returned UUID from `route_id`:

```sh
ROUTE_ID='<UUID returned by import>'
go run ./cmd/admin route inspect --route-id "$ROUTE_ID" --revision 1
go run ./cmd/admin route readiness --route-id "$ROUTE_ID" --revision 1
```

You get a private draft with editorial blockers: importing never grants approval or publishing rights.

## 3. Fill in the simulated metadata

Use the current UTC timestamp for reviews, no permission expiry, and pick the first, second, and last vertices:

```sh
ROUTE_REVIEWED_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ)
cat > "$ROUTE_WORK/editorial.json" <<JSON
{
  "name_gl": "Exemplo sintético: non é un camiño",
  "short_description_gl": "Trazado inventado para unha base local descartable.",
  "intended_duration_minutes": 60,
  "author": "Local example",
  "rights_basis": "express_permission",
  "rights_description": "Simulated permission solely for this local exercise.",
  "public_attribution": "Synthetic learning example; does not represent a real route.",
  "permission_evidence_reference": "tutorial-local:simulated-permission",
  "rights_review_status": "permitted",
  "rights_reviewed_at": "$ROUTE_REVIEWED_AT",
  "access_review_status": "permitted",
  "access_reviewed_at": "$ROUTE_REVIEWED_AT",
  "points": [{"gpx_index": 0}, {"gpx_index": 1}, {"gpx_index": 3}]
}
JSON
go run ./cmd/admin route edit --route-id "$ROUTE_ID" --revision 1 --file "$ROUTE_WORK/editorial.json"
go run ./cmd/admin route readiness --route-id "$ROUTE_ID" --revision 1
go run ./cmd/admin route duplicates --route-id "$ROUTE_ID" --revision 1
```

On an empty database expect `ready: true`, `blockers: none`, and `candidates: none`. If blockers or candidates appear, stop and consult the [editorial guide](../how-to/manage-routes.md); do not record a fake resolution (repeating the tutorial without wiping the database creates a duplicate).

## 4. Validate, approve, and publish locally

```sh
go run ./cmd/admin route validate --route-id "$ROUTE_ID" --revision 1 --actor tutorial-local
go run ./cmd/admin route approve --route-id "$ROUTE_ID" --revision 1 --actor tutorial-local
```

Verify `state: approved` (still private), then publish:

```sh
go run ./cmd/admin route publish --route-id "$ROUTE_ID" --revision 1 --actor tutorial-local
```

Expect `state: published`: it registers the three forecast targets and switches the public revision without fetching forecasts.

## 5. Query the API and withdraw

In another terminal inside the same checkout, start the API on loopback only:

```sh
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
HTTP_ADDR=127.0.0.1:8080 go run ./cmd/api
```

Back in the tutorial terminal:

```sh
curl -i "http://127.0.0.1:8080/api/v1/routes/$ROUTE_ID"
curl -i 'http://127.0.0.1:8080/api/v1/routes?limit=20'
```

Expect `200` and `Cache-Control: no-store`. Detail returns a four-vertex GeoJSON line and three evaluation points; the listing returns a summary without geometry. Neither exposes the private permission reference or the original GPX.

```sh
go run ./cmd/admin route withdraw --route-id "$ROUTE_ID" --revision 1 --actor tutorial-local --reason 'Local exercise complete'
go run ./cmd/admin route reconcile --limit 10
curl -i "http://127.0.0.1:8080/api/v1/routes/$ROUTE_ID"
curl -i 'http://127.0.0.1:8080/api/v1/routes?limit=20'
```

Detail now returns `404` and the listing returns `items: []`. Withdrawal preserves identity and history rather than deleting the route or archive.

## 6. Clean up

Stop the API with Ctrl-C, remove only the temporary directory, and confirm the repository is clean:

```sh
rm -r "$ROUTE_WORK"
git status --short
```

The database still holds the example's history. To clear it, use [reset to an empty volume](../how-to/local-environment.md#reset-to-an-empty-volume) only after confirming the whole volume is disposable. There is no route-deletion command: withdrawal is the editorial close, not data erasure.
