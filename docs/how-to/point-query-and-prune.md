# Consultar un punto e executar a poda

Para unha consulta puntual, usa unha coordenada WGS 84 autorizada para o teu
traballo, expresada en graos decimais. Define `POINT_LATITUDE` e
`POINT_LONGITUDE` no teu shell sen gardalas no repositorio. Precisas a base
migrada con `DATABASE_URL` exportado e unha clave propia en `METEOSIX_API_KEY`:

```sh
go run ./cmd/admin forecast point --latitude "$POINT_LATITUDE" --longitude "$POINT_LONGITUDE"
```

O resultado en stdout indica `outcome`, modelo, malla, execución, horizonte e
centro da cela; pode incluír valores, ausencias e información solar. Un
`cache_hit` reutiliza unha xeración vixente; `cache_filled` acaba de gardala.
Os resultados `uncached_no_run`, `uncached_stale_run` e
`uncached_solar_failed` serven datos sen deixar unha nova xeración completa.
A [explicación da caché](../explanation/point-cache-and-privacy.md) detalla
cando se invalida e que coordenada se conserva.

A API pública usa a mesma consulta puntual en
[`POST /api/v1/location-evaluations`](../reference/http-api.md#valoración-dunha-localización),
despois de comprobar que a coordenada seleccionada está dentro de Galicia.
Comparte a mesma caché técnica: unha xeración enchida por este comando serve
tamén a consulta pública da mesma cela, e viceversa. A resposta pública
mostra a coordenada seleccionada, o centro normalizado da cela e as
coordenadas efectivas de cada variable. Ningunha das dúas vías dá de alta un
obxectivo de predición nin escribe no arquivo meteorolóxico monitorizado:
poden rexistrar a execución observada e enchen só a caché técnica, que a poda
retira como calquera outra xeración puntual.

Para retirar respostas orixinais monitorizadas vencidas e xeracións puntuais
obsoletas, consulta o estado, executa a poda e volve comprobalo. `prune` só
precisa `DATABASE_URL`; non chama a MeteoSIX:

```sh
go run ./cmd/admin forecast status
go run ./cmd/worker forecast prune
go run ./cmd/admin forecast status
```

O resumo JSON de `prune` en stderr indica `outcome`, `raw_responses` e
`point_generations`. `status` mostra `last_prune` e, se o último fallou, tamén
`last_successful_prune`. A poda non elimina os valores normalizados nin os
resumos de operacións. Consulta os [prazos de retención](../explanation/retention.md)
antes de executala nunha base con datos que debas conservar.
