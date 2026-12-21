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

Para executar só unha parte da suite, pasa un patrón de `go test -run` en `RUN`, por exemplo `make test-integration RUN='TestForecastRead(Current|Exact)'`. O target segue achegando `DATABASE_URL` e as opcións fixas da suite, e executa os paquetes un de cada vez porque comparten a mesma base.

### Operacións de predición

A [referencia da CLI](reference/cli.md) describe as ordes, argumentos, saídas e códigos de saída. Para executar unha tarefa concreta, consulta as [guías prácticas](how-to/README.md).

### Gate público de calidade

GitHub Actions executa o gate público en cada *pull request* e en cada *push* a `main`. Só dispón do permiso de lectura `contents: read`; non recibe segredos, ambientes, capacidades de despregamento nin acceso SSH.

`make check` executa a comprobación de saída xerada, do límite público, o lint, as probas e as compilacións. `make check-generated` rexenera a saída e comproba que os ficheiros rastrexados non se moveron. `make check-boundary` comproba que ningún nome rastrexado coincide coa lista de exclusión privada de `.gitignore` e que ningún contido rastrexado expón credenciais nin marcadores de planificación privada.

`make lint` comproba o formato e o `vet` de Go, o lint e os tipos do cliente web e, mediante `make lint-go`, os límites de tamaño e complexidade de Go cun `golangci-lint` fixado en `tools/golangci-lint/go.mod`. Os límites son 300 liñas por ficheiro, 40 liñas por función sen contar os comentarios e unha complexidade ciclomática de 10; o código xerado queda excluído e os ficheiros `_test.go` só se someten á complexidade. Cada supresión `//nolint` debe nomear o analizador e xustificarse no propio comentario.

### Antes de propoñer un cambio

1. Comproba que non inclúe credenciais, respostas privadas de provedores nin datos persoais.
2. Cando cambie texto visible, mantén os cinco idiomas publicados (`gl`, `es`, `en`, `fr` e `de`) semanticamente aliñados, co galego como fonte.
3. Non engadas dependencias, servizos externos ou cambios de licenza sen unha decisión explícita.
4. Non copies a este repositorio documentos internos de produto ou planificación, incluídos contratos, tarefas, skills ou prompts.

Consulta `make help` para os targets de Make estables actuais; a referencia das ordes está na [CLI](reference/cli.md).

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

Para ejecutar solo una parte de la suite, pasa un patrón de `go test -run` en `RUN`, por ejemplo `make test-integration RUN='TestForecastRead(Current|Exact)'`. El target sigue aportando `DATABASE_URL` y las opciones fijas de la suite, y ejecuta los paquetes de uno en uno porque comparten la misma base.

### Operaciones de predicción

La [referencia de la CLI](reference/cli.md) describe comandos, argumentos, salidas y códigos de salida. Para realizar una tarea concreta, consulta las [guías prácticas](how-to/README.md), escritas en gallego.

### Gate público de calidad

GitHub Actions ejecuta el gate público en cada *pull request* y en cada *push* a `main`. Solo dispone del permiso de lectura `contents: read`; no recibe secretos, entornos, capacidades de despliegue ni acceso SSH.

`make check` ejecuta la comprobación de salida generada, del límite público, el lint, las pruebas y las compilaciones. `make check-generated` regenera la salida y comprueba que los archivos rastreados no se han movido. `make check-boundary` comprueba que ningún nombre rastreado coincide con la lista de exclusión privada de `.gitignore` y que ningún contenido rastreado expone credenciales ni marcadores de planificación privada.

`make lint` comprueba el formato y el `vet` de Go, el lint y los tipos del cliente web y, mediante `make lint-go`, los límites de tamaño y complejidad de Go con un `golangci-lint` fijado en `tools/golangci-lint/go.mod`. Los límites son 300 líneas por archivo, 40 líneas por función sin contar los comentarios y una complejidad ciclomática de 10; el código generado queda excluido y los archivos `_test.go` solo se someten a la complejidad. Cada supresión `//nolint` debe nombrar el analizador y justificarse en el propio comentario.

### Antes de proponer un cambio

1. Comprueba que no incluye credenciales, respuestas privadas de proveedores ni datos personales.
2. Mantén el gallego y el castellano semánticamente alineados cuando cambie texto visible.
3. No añadas dependencias, servicios externos o cambios de licencia sin una decisión explícita.
4. No copies a este repositorio documentos internos de producto o planificación, incluidos contratos, tareas, skills o prompts.

Consulta `make help` para conocer los targets de Make estables actuales; la referencia de los comandos está en la [CLI](reference/cli.md).
