# Executar e interpretar unha sincronización

Precisas a base migrada con `DATABASE_URL` exportado, polo menos un obxectivo
activo e unha clave propia de MeteoSIX en `METEOSIX_API_KEY`. Confirma os
obxectivos antes de iniciar unha pasada; a clave só debe estar no ambiente do
proceso, nunca no repositorio.

```sh
go run ./cmd/admin forecast target list
go run ./cmd/worker forecast sync
go run ./cmd/admin forecast status
```

`sync` tenta todos os obxectivos activos e escribe un resumo JSON en stderr.
Le `outcome`, `promoted`, os contadores de `targets`, `succeeded`, `failed`,
`absences`, `retries` e `gaps`; ante un erro global tamén
`failure_category`. `status` consulta o resultado persistido e os punteiros
`observed` e `promoted` de cada modelo e malla.

- `complete`: acabaron as tentativas sen fallo nin ausencia.
- `partial`: houbo un fallo localizado ou ausencia. Pode haber unha execución
  promovida; comproba os contadores e non interpretes os ocos como mal tempo.
- `failed`: fallo global; non se promove unha execución incompleta.
- `canceled`: a pasada interrompeuse.
- `no_targets`: non había obxectivos activos; non se obtivo unha execución.

En `status`, `last_completed` é o último traballo terminal e
`last_successful` o último con resultado `complete` ou `partial`;
`unfinished` sinala un traballo aberto.
`archive_gaps` conta ocos entre execucións arquivadas, sen atribuírlles unha
causa concreta. Se un `sync` remata con erro, conserva o resumo seguro de
stderr e consulta `status` antes de repetir. A
[explicación da promoción](../explanation/sync-and-promotion.md) aclara por
que unha execución observada pode non ser a vixente.
