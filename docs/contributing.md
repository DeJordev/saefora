# Contribuír / Contribuir

## Galego

Sae Fora está a construír a súa base técnica. Neste momento só se aceptan cambios pequenos e verificables que formen parte dunha tarefa aprobada.

### Requisitos previos

O desenvolvemento local precisa un runtime de contedores compatible con Compose. Colima e Docker Desktop son opcións válidas.

A imaxe de PostGIS publícase unicamente para `linux/amd64`. Nos Mac con Apple Silicon execútase emulada; é o comportamento esperado e reproduce a arquitectura de produción.

`make bootstrap` instala as dependencias revisadas do cliente web e o Chromium fixado por Playwright, sen iniciar servizos. Cando se actualice a versión de Playwright, executa de novo `make bootstrap` para instalar o binario de Chromium compatible.

`make check` nunca abre un navegador. Se non vas executar as probas de navegador, podes omitir esa descarga con `INSTALL_TEST_BROWSER=0 make bootstrap`; é a configuración prevista para a integración continua.

`make test` acepta opcións adicionais para as probas unitarias de Go a través de `GO_TEST_FLAGS`. O gate público execútase con `GO_TEST_FLAGS=-race` para detectar carreiras de datos; en local podes facer o mesmo cando cambies concorrencia.

Para executar as probas de integración desde un volume baleiro:

```sh
docker compose -f deploy/dev/compose.yaml down -v
make dev-db
make migrate
make test-integration
```

Para executar só unha parte da suite, pasa un patrón de `go test -run` en `RUN`, por exemplo `make test-integration RUN='TestForecastRead(Current|Exact)'`. O target segue achegando `DATABASE_URL` e as opcións fixas da suite.

### Operacións de predición

A predición WRF de 1 km de MeteoSIX só se opera desde a liña de comandos. Non hai API pública nin interface web de predición, nin catálogo real de obxectivos de predición precargado, nin programador nin despregamento: `sync` e `prune` só se executan cando alguén os invoca.

A aplicación non carga ficheiros `.env`; exporta as variables na shell. `.env.example` documenta os seus nomes.

| Variable | Comandos |
|---|---|
| `DATABASE_URL` | Todos os comandos de predición |
| `METEOSIX_API_KEY` | `worker forecast sync`, `admin forecast point` e a proba en vivo |

Usa a túa propia clave de MeteoSIX e non a gardes en ningún ficheiro rastrexado.

Worker:

- `go run ./cmd/worker forecast sync` fai unha pasada monitorizada sobre os obxectivos de predición activos. A execución resultante pode ser parcial e só se promove despois de intentar todos os obxectivos activos.
- `go run ./cmd/worker forecast prune` elimina as respostas orixinais monitorizadas con máis de 90 días e as xeracións obsoletas da caché de consultas puntuais. O histórico normalizado, os días solares e os resumos operativos permanentes consérvanse.

Administración:

- `go run ./cmd/admin forecast target register --source-capability <s> --source-reference <s> --latitude <f> --longitude <f>` rexistra un obxectivo de predición de xeito idempotente. Se unha referencia activa cambia de coordenada, créase unha revisión.
- `go run ./cmd/admin forecast target list [--state active|all]` lista as referencias; por defecto, só as activas.
- `go run ./cmd/admin forecast target deactivate --source-capability <s> --source-reference <s>` pecha a asociación actual. `reactivate`, cos mesmos parámetros, reábrea na última coordenada rexistrada; para cambiar de coordenada usa `register`.
- `go run ./cmd/admin forecast point --latitude <f> --longitude <f>` mostra a predición actual para a cela normalizada de 500 m. A caché invalídase cando se observa unha execución máis nova, non por caducidade. A coordenada exacta consultada non se garda nin se rexistra nos logs.
- `go run ./cmd/admin forecast status` mostra as execucións observada e promovida, a última sincronización completada e a última correcta con contadores seguros, calquera sincronización máis nova sen resultado rexistrado e os ocos do arquivo.

Cada comando e subcomando acepta `--help`. A axuda sae co código `0`, os argumentos ou a configuración non válidos con `2` e os fallos operativos con `1`. Os datos van a stdout e os diagnósticos a stderr; ningún comando imprime credenciais nin URL autenticadas.

A proba en vivo contra MeteoSIX é opcional e manual:

```sh
go test -count=1 -tags=live ./tests/provider/...
```

Le a clave só do ambiente do proceso. Sen `METEOSIX_API_KEY`, ou coa variable baleira, omítese explicitamente sen facer ningunha chamada de rede. A súa saída oculta a clave, as cabeceiras, a URL autenticada e a coordenada exacta. Ningún target de Make, nin `make check`, nin a integración continua a executan.

### Gate público de calidade

GitHub Actions executa o gate público en cada *pull request* e en cada *push* a `main`. Só dispón do permiso de lectura `contents: read`; non recibe segredos, ambientes, capacidades de despregamento nin acceso SSH.

`make check` executa a comprobación de saída xerada, do límite público, o lint, as probas e as compilacións. `make check-generated` rexenera a saída e comproba que os ficheiros rastrexados non se moveron. `make check-boundary` comproba que ningún nome rastrexado coincide coa lista de exclusión privada de `.gitignore` e que ningún contido rastrexado expón credenciais nin marcadores de planificación privada.

`make lint` comproba o formato e o `vet` de Go, o lint e os tipos do cliente web e, mediante `make lint-go`, os límites de tamaño e complexidade de Go cun `golangci-lint` fixado en `tools/golangci-lint/go.mod`. Os límites son 300 liñas por ficheiro, 40 liñas por función sen contar os comentarios e unha complexidade ciclomática de 10; o código xerado queda excluído e os ficheiros `_test.go` só se someten á complexidade. Cada supresión `//nolint` debe nomear o analizador e xustificarse no propio comentario.

### Antes de propoñer un cambio

1. Comproba que non inclúe credenciais, respostas privadas de provedores nin datos persoais.
2. Mantén o galego e o castelán semanticamente aliñados cando cambie texto visible.
3. Non engadas dependencias, servizos externos ou cambios de licenza sen unha decisión explícita.
4. Non copies a este repositorio documentos internos de produto ou planificación, incluídos contratos, tarefas, skills ou prompts.

Consulta `make help` para os targets de Make estables actuais; os comandos de predición descríbense en [Operacións de predición](#operacións-de-predición).

## Castellano

Sae Fora está construyendo su base técnica. En este momento solo se aceptan cambios pequeños y verificables que formen parte de una tarea aprobada.

### Requisitos previos

El desarrollo local necesita un runtime de contenedores compatible con Compose. Colima y Docker Desktop son opciones válidas.

La imagen de PostGIS se publica únicamente para `linux/amd64`. En los Mac con Apple Silicon se ejecuta emulada; es el comportamiento esperado y reproduce la arquitectura de producción.

`make bootstrap` instala las dependencias revisadas del cliente web y el Chromium fijado por Playwright, sin iniciar servicios. Cuando se actualice la versión de Playwright, ejecuta de nuevo `make bootstrap` para instalar el binario de Chromium compatible.

`make check` nunca abre un navegador. Si no vas a ejecutar las pruebas de navegador, puedes omitir esa descarga con `INSTALL_TEST_BROWSER=0 make bootstrap`; es la configuración prevista para la integración continua.

`make test` acepta opciones adicionales para las pruebas unitarias de Go a través de `GO_TEST_FLAGS`. El gate público se ejecuta con `GO_TEST_FLAGS=-race` para detectar carreras de datos; en local puedes hacer lo mismo cuando cambies concurrencia.

Para ejecutar las pruebas de integración desde un volumen vacío:

```sh
docker compose -f deploy/dev/compose.yaml down -v
make dev-db
make migrate
make test-integration
```

Para ejecutar solo una parte de la suite, pasa un patrón de `go test -run` en `RUN`, por ejemplo `make test-integration RUN='TestForecastRead(Current|Exact)'`. El target sigue aportando `DATABASE_URL` y las opciones fijas de la suite.

### Operaciones de predicción

La predicción WRF de 1 km de MeteoSIX solo se opera desde la línea de comandos. No hay API pública ni interfaz web de predicción, ni catálogo real de objetivos de pronóstico precargado, ni programador ni despliegue: `sync` y `prune` solo se ejecutan cuando alguien los invoca.

La aplicación no carga archivos `.env`; exporta las variables en la shell. `.env.example` documenta sus nombres.

| Variable | Comandos |
|---|---|
| `DATABASE_URL` | Todos los comandos de predicción |
| `METEOSIX_API_KEY` | `worker forecast sync`, `admin forecast point` y la prueba en vivo |

Usa tu propia clave de MeteoSIX y no la guardes en ningún archivo rastreado.

Worker:

- `go run ./cmd/worker forecast sync` hace una pasada monitorizada sobre los objetivos de pronóstico activos. La ejecución resultante puede ser parcial y solo se promueve después de intentar todos los objetivos activos.
- `go run ./cmd/worker forecast prune` elimina las respuestas originales monitorizadas con más de 90 días y las generaciones obsoletas de la caché de consultas puntuales. El histórico normalizado, los días solares y los resúmenes operativos permanentes se conservan.

Administración:

- `go run ./cmd/admin forecast target register --source-capability <s> --source-reference <s> --latitude <f> --longitude <f>` registra un objetivo de pronóstico de forma idempotente. Si una referencia activa cambia de coordenada, se crea una revisión.
- `go run ./cmd/admin forecast target list [--state active|all]` lista las referencias; por defecto, solo las activas.
- `go run ./cmd/admin forecast target deactivate --source-capability <s> --source-reference <s>` cierra la asociación actual. `reactivate`, con los mismos parámetros, la reabre en la última coordenada registrada; para cambiar de coordenada usa `register`.
- `go run ./cmd/admin forecast point --latitude <f> --longitude <f>` muestra la predicción actual para la celda normalizada de 500 m. La caché se invalida cuando se observa una ejecución más nueva, no por caducidad. La coordenada exacta consultada no se guarda ni se registra en los logs.
- `go run ./cmd/admin forecast status` muestra las ejecuciones observada y promovida, la última sincronización completada y la última correcta con contadores seguros, cualquier sincronización más nueva sin resultado registrado y los huecos del archivo.

Cada comando y subcomando acepta `--help`. La ayuda sale con el código `0`, los argumentos o la configuración no válidos con `2` y los fallos operativos con `1`. Los datos van a stdout y los diagnósticos a stderr; ningún comando imprime credenciales ni URL autenticadas.

La prueba en vivo contra MeteoSIX es opcional y manual:

```sh
go test -count=1 -tags=live ./tests/provider/...
```

Lee la clave solo del entorno del proceso. Sin `METEOSIX_API_KEY`, o con la variable vacía, se omite explícitamente sin hacer ninguna llamada de red. Su salida oculta la clave, las cabeceras, la URL autenticada y la coordenada exacta. Ningún target de Make, ni `make check`, ni la integración continua la ejecutan.

### Gate público de calidad

GitHub Actions ejecuta el gate público en cada *pull request* y en cada *push* a `main`. Solo dispone del permiso de lectura `contents: read`; no recibe secretos, entornos, capacidades de despliegue ni acceso SSH.

`make check` ejecuta la comprobación de salida generada, del límite público, el lint, las pruebas y las compilaciones. `make check-generated` regenera la salida y comprueba que los archivos rastreados no se han movido. `make check-boundary` comprueba que ningún nombre rastreado coincide con la lista de exclusión privada de `.gitignore` y que ningún contenido rastreado expone credenciales ni marcadores de planificación privada.

`make lint` comprueba el formato y el `vet` de Go, el lint y los tipos del cliente web y, mediante `make lint-go`, los límites de tamaño y complejidad de Go con un `golangci-lint` fijado en `tools/golangci-lint/go.mod`. Los límites son 300 líneas por archivo, 40 líneas por función sin contar los comentarios y una complejidad ciclomática de 10; el código generado queda excluido y los archivos `_test.go` solo se someten a la complejidad. Cada supresión `//nolint` debe nombrar el analizador y justificarse en el propio comentario.

### Antes de proponer un cambio

1. Comprueba que no incluye credenciales, respuestas privadas de proveedores ni datos personales.
2. Mantén el gallego y el castellano semánticamente alineados cuando cambie texto visible.
3. No añadas dependencias, servicios externos o cambios de licencia sin una decisión explícita.
4. No copies a este repositorio documentos internos de producto o planificación, incluidos contratos, tareas, skills o prompts.

Consulta `make help` para conocer los targets de Make estables actuales; los comandos de predicción se describen en [Operaciones de predicción](#operaciones-de-predicción).
