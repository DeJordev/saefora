# Referencia da liña de comandos

Executa as ordes desde a raíz do repositorio con `go run ./cmd/admin` ou
`go run ./cmd/worker`. Cada nivel acepta `--help` sen conectar á base de
datos. Os argumentos seguintes son os que anuncian esas axudas.

| Orde despois de `go run ./cmd/` | Argumentos | Necesita |
|---|---|---|
| `admin forecast target register` | `--source-capability <s> --source-reference <s> --latitude <f> --longitude <f>` | `DATABASE_URL` |
| `admin forecast target list` | `[--state active\|all]`; por defecto `active` | `DATABASE_URL` |
| `admin forecast target deactivate` | `--source-capability <s> --source-reference <s>` | `DATABASE_URL` |
| `admin forecast target reactivate` | `--source-capability <s> --source-reference <s>` | `DATABASE_URL` |
| `admin forecast point` | `--latitude <f> --longitude <f>` | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `admin forecast status` | Sen argumentos | `DATABASE_URL` |
| `worker forecast sync` | Sen argumentos | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `worker forecast prune` | Sen argumentos | `DATABASE_URL` |

`--latitude` e `--longitude` usan WGS 84 en graos decimais, nos intervalos
`[-90, 90]` e `[-180, 180]`. `--source-capability` identifica a procedencia e
`--source-reference` o identificador propio desa procedencia. Un `register`
repetido para a mesma referencia e coordenada é idempotente; unha coordenada
distinta abre unha revisión. `deactivate` e `reactivate` tamén son
idempotentes. `list --state all` inclúe asociacións inactivas.

## Estado e saída

`admin forecast target` escribe referencias en stdout, unha por liña;
`list` sen resultados escribe `no forecast targets found`. `status` escribe
liñas `run:`, `last_completed:`, `last_successful:`, `archive_gaps:` e o
último `prune`; se procede, tamén `unfinished:` e `last_successful_prune:`.
Os punteiros de execución distinguén `observed` e `promoted`; `-` indica que
non hai punteiro. Os traballos mostran resultado, categoría de fallo segura,
instantes UTC e contadores, incluídos reintentos e ocos.

`point` escribe `outcome`, modelo/malla, execución, horizonte e centro da cela;
despois, liñas `effective_point`, `value`, `absence`, `solar` e
`solar_absence` segundo os datos dispoñibles. Os seus resultados posibles son
`cache_hit`, `cache_filled`, `uncached_no_run`, `uncached_stale_run` e
`uncached_solar_failed`.

`sync`, `prune` e `point` escriben un resumo operativo JSON en stderr; as
axudas e resultados solicitados van a stdout e os erros a stderr. Ningún
resumo debe conter a clave nin a URL autenticada. Código de saída: `0` para
éxito ou axuda, `2` para argumentos ou configuración non válidos e `1` para
un fallo operativo. Con `go run`, Go pode ademais imprimir `exit status N` en
stderr; para automatizar, compila o binario e usa o seu código directamente.

Consulta a [configuración](environment.md) e os
[resultados persistidos](schema.md#valores-controlados).

A comprobación en vivo de MeteoSIX é manual e separada do gate:
`go test -count=1 -tags=live ./tests/provider/...`. Sen
`METEOSIX_API_KEY` omítese antes de chamar á rede. A súa saída non inclúe
a clave nin a URL autenticada.
