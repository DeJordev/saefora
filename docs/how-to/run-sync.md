# Executar e interpretar unha sincronización

[English](../en/how-to/run-sync.md)

Necesitas a base migrada con `DATABASE_URL`, polo menos un obxectivo activo e `METEOSIX_API_KEY` no ambiente (nunca no repositorio).

```sh
go run ./cmd/admin forecast target list
go run ./cmd/worker forecast sync
go run ./cmd/admin forecast status
```

`sync` tenta todos os obxectivos activos e imprime un resumo JSON en stderr (`outcome`, `promoted`, `targets`, `succeeded`, `failed`, `absences`, `retries`, `gaps` e `failure_category` ante erro global). `status` mostra os traballos gardados e os punteiros `observed` e `promoted` por modelo e malla.

- `complete`: todas as tentativas remataron sen fallos nin ausencias.
- `partial`: houbo algún fallo localizado ou ausencia (pode promoverse igualmente; os ocos non significan mal tempo).
- `failed`: fallo global; non promove unha execución incompleta.
- `canceled`: a pasada interrompeuse.
- `no_targets`: sen obxectivos activos; non se obtivo execución.

En `status`, `last_completed` é o último traballo terminal, `last_successful` o último `complete` ou `partial`, e `unfinished` sinala un traballo aberto. `archive_gaps` conta saltos sen supoñer causa. Se falla, garda o resumo de stderr e revisa `status` antes de repetir. Consulta [sincronización e promoción](../explanation/sync-and-promotion.md).
