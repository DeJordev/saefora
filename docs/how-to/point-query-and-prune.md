# Consultar un punto e executar a poda

[English](../en/how-to/point-query-and-prune.md)

Define `POINT_LATITUDE` e `POINT_LONGITUDE` (WGS 84) no shell sen gardalas no repositorio. Precisas `DATABASE_URL` e `METEOSIX_API_KEY`:

```sh
go run ./cmd/admin forecast point --latitude "$POINT_LATITUDE" --longitude "$POINT_LONGITUDE"
```

stdout mostra `outcome`, modelo, malla, execución, horizonte e centro da cela, xunto con valores, ausencias e información solar. `cache_hit` reutiliza unha xeración vixente e `cache_filled` acaba de gardala; `uncached_no_run`, `uncached_stale_run` e `uncached_solar_failed` devolven datos sen gardar xeración completa ([caché puntual](../explanation/point-cache-and-privacy.md)).

[`POST /api/v1/location-evaluations`](../reference/http-api.md#valoración-dunha-localización) comparte esta mesma caché técnica tras comprobar Galicia (ningunha das dúas vías crea obxectivo monitorizado nin escribe no arquivo).

Para borrar respostas orixinais monitorizadas maiores de 90 días e xeracións puntuais obsoletas (`prune` só precisa `DATABASE_URL`, non chama a MeteoSIX):

```sh
go run ./cmd/admin forecast status
go run ./cmd/worker forecast prune
go run ./cmd/admin forecast status
```

O JSON en stderr lista `outcome`, `raw_responses` e `point_generations`. Os valores normalizados e resumos operativos consérvanse. Consulta [retención e limpeza](../explanation/retention.md) antes de podar datos que precises gardar.
