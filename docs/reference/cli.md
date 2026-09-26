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
| `admin hiking evaluate` | `--duration <1-12> --target-revision <id>[@<altitude>]` repetido de 1 a 5 veces | `DATABASE_URL` |
| `admin hiking evaluate` | `--duration <1-12> --latitude <f> --longitude <f> [--altitude <m>]` | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `admin route import` | `--gpx <file> --source <description>` | `DATABASE_URL` |
| `admin route inspect` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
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

`admin hiking evaluate` valora as xanelas candidatas dunha a cinco revisións
monitorizadas, na orde indicada. `--duration` son horas enteiras; a altitude
opcional é un número finito de metros entre -500 e 9000, e se se omite queda
descoñecida. Só consulta a execución WRF de 1 km promovida e non necesita a
clave de MeteoSIX. A saída diagnóstica mostra política, modelo, malla,
execución, antigüidade, puntos solicitados e efectivos, e por xanela os
indicadores, a condición limitante, as ausencias e os avisos. Os instantes
están en UTC; os valores indican unidades. Un horizonte baleiro mostra
`no_horizon` ou `horizon_shorter_than_duration`. A saída está pensada para
lectura humana, non como contrato de intercambio para scripts.

Coa forma por coordenadas, a consulta é puntual e a entrada non queda
gardada pola valoración. A liña do punto mostra `cell_center`, o centro da
cela normalizada, sen `requested` nin a coordenada introducida. Calquera
resposta con valores numéricos valórase, mesmo se a consulta non procede da
memoria caché. Sen valores devolve `no_usable_run` e código 1; con valores
pero sen xanelas posibles, mostra a razón do horizonte baleiro e código 0.
As dúas formas son excluíntes. A forma por coordenadas precisa tamén a clave
de MeteoSIX; non se mostra nin se rexistra na saída.

Nesta orde, `unknown_target_revision` devolve código 2 e
`no_promoted_run` devolve 1. Os fallos operativos devolven 1 cunha mensaxe
segura. Ningún erro mostra a URL da base de datos nin a coordenada de entrada.

`admin route import` importa un borrador privado a partir dun ficheiro GPX local
(máximo 10 MiB) e dunha descrición de procedencia ou fonte non baleira. A saída
exitosa escribe en stdout o UUID da ruta (`route_id`), o identificador interno
de revisión (`revision_id`) e o número de revisión (`1`). Non imprime contido
GPX, coordenadas nin enlaces públicos.

`admin route inspect` le unha revisión exacta dun borrador privado polo seu
UUID de ruta e número de revisión (un enteiro positivo no rango `INTEGER`).
A saída exitosa escribe un resumo lexible en stdout co UUID da ruta, o id
interno de revisión, o número de revisión, o estado de borrador (`status: draft`),
a descrición da fonte cos caracteres de control escapados nunha soa liña, a
distancia calculada en metros, o ascenso calculado (ou `absent` se non procede),
o número de puntos do trazado e a marca temporal UTC de creación. A saída omite
o ficheiro GPX orixinal, as coordenadas, as evidencias privadas de permisos e
calquera enlace público.

En ambas as ordes de ruta, un ficheiro GPX que supere 10 MiB, un erro de lectura de
ficheiro, un GPX non válido, argumentos erróneos ou a ausencia do borrador
devolven código 2 con mensaxes seguras sen filtrar rutas locais nin contido GPX. A
ausencia ou configuración errónea de `DATABASE_URL` devolve código 2; os fallos
de conexión ou persistencia devolven código 1 sen imprimir detalles SQL nin causas
internas de PostgreSQL.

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
