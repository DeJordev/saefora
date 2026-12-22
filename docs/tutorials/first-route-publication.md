# Primeira ruta publicada nun contorno local

[English](../en/tutorials/first-route-publication.md)

Neste percorrido importarás un trazado sintético, completarás a revisión, publicaralo na API local e retiraralo. Non é un camiño real: textos, dereitos e revisión de acceso son simulados só para aprender o fluxo. Úsaos nunha base local descartable, nunca nun catálogo ou API pública. Non precisas clave de MeteoSIX nin sincronización.

## 1. Preparar o contorno

Precisas Go, Node, npm, Make, Docker Compose e `curl`. Prepara unha copia e unha base local baleira seguindo o [contorno local](../how-to/local-environment.md). Clonar noutra carpeta non illa a base (o proxecto Compose e o porto son os mesmos). Se tes datos que conservar, usa un contorno á parte antes de seguir.

Desde a raíz da copia:

```sh
make bootstrap
make dev-db
make migrate
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
ROUTE_WORK=$(mktemp -d)
```

Os ficheiros de entrada quedan nun directorio temporal fóra do repositorio.

## 2. Importar o trazado

Crea un track continuo de catro vértices con elevación no interior de Galicia:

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
go run ./cmd/admin route import --gpx "$ROUTE_WORK/track.gpx" --source 'Exemplo sintético local'
```

A saída indica `revision_number: 1`. Garda o UUID devolto en `route_id`:

```sh
ROUTE_ID='<UUID devolto pola importación>'
go run ./cmd/admin route inspect --route-id "$ROUTE_ID" --revision 1
go run ./cmd/admin route readiness --route-id "$ROUTE_ID" --revision 1
```

Verás un borrador privado con bloqueos editoriais: importar non engade aprobación nin dereitos de publicación.

## 3. Completar os datos simulados

Usa a hora actual en UTC para as revisións, sen caducidade de permiso, e selecciona o primeiro, o segundo e o último vértice:

```sh
ROUTE_REVIEWED_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ)
cat > "$ROUTE_WORK/editorial.json" <<JSON
{
  "name_gl": "Exemplo sintético: non é un camiño",
  "short_description_gl": "Trazado inventado para unha base local descartable.",
  "intended_duration_minutes": 60,
  "author": "Exemplo local",
  "rights_basis": "express_permission",
  "rights_description": "Permiso simulado exclusivamente para este exercicio local.",
  "public_attribution": "Exemplo sintético de aprendizaxe; non representa unha ruta real.",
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

Nunha base baleira deben saír `ready: true`, `blockers: none` e `candidates: none`. Se aparece algún bloqueo ou candidato, para e revisa a [guía editorial](../how-to/manage-routes.md); non rexistres unha resolución falsa (repetir o titorial sen limpar a base crea un duplicado).

## 4. Validar, aprobar e publicar localmente

```sh
go run ./cmd/admin route validate --route-id "$ROUTE_ID" --revision 1 --actor tutorial-local
go run ./cmd/admin route approve --route-id "$ROUTE_ID" --revision 1 --actor tutorial-local
```

Comproba `state: approved` (a revisión segue privada) e despois publica:

```sh
go run ./cmd/admin route publish --route-id "$ROUTE_ID" --revision 1 --actor tutorial-local
```

Debería imprimir `state: published`: rexistra os tres obxectivos e fai pública a revisión, sen descargar predicións.

## 5. Consultar a API e retirar

Noutro terminal da mesma copia, levanta a API só en loopback:

```sh
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
HTTP_ADDR=127.0.0.1:8080 go run ./cmd/api
```

De volta no terminal do titorial:

```sh
curl -i "http://127.0.0.1:8080/api/v1/routes/$ROUTE_ID"
curl -i 'http://127.0.0.1:8080/api/v1/routes?limit=20'
```

Espera `200` e `Cache-Control: no-store`. O detalle trae unha liña GeoJSON de catro vértices e tres puntos de avaliación; a listaxe só mostra o resumo sen trazado. Ningún expón a referencia privada do permiso nin o GPX orixinal.

```sh
go run ./cmd/admin route withdraw --route-id "$ROUTE_ID" --revision 1 --actor tutorial-local --reason 'Rematou o exercicio local'
go run ./cmd/admin route reconcile --limit 10
curl -i "http://127.0.0.1:8080/api/v1/routes/$ROUTE_ID"
curl -i 'http://127.0.0.1:8080/api/v1/routes?limit=20'
```

Agora o detalle responde `404` e a listaxe devolve `items: []`. Retirar conserva a identidade e o historial; non borra a ruta nin o arquivo.

## 6. Rematar

Para a API con Ctrl-C, borra só o directorio temporal e comproba que o repositorio quedou limpo:

```sh
rm -r "$ROUTE_WORK"
git status --short
```

A base conserva o historial do exemplo. Para deixala baleira, usa o [reinicio do volume local](../how-to/local-environment.md#volver-a-un-volume-baleiro) só se todo o volume é descartable. Non existe orde para borrar rutas: retirar é o peche editorial, non unha limpeza.
