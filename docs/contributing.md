# Contribuír / Contribuir

[English](en/contributing.md)

## Galego

Sae Fora funciona en produción e aceptamos cambios pequenos e verificables dentro dunha tarefa aprobada.

### Requisitos previos

Para traballar en local necesitas un runtime de contedores compatible con Compose, como Colima ou Docker Desktop.

A imaxe de PostGIS só se publica para `linux/amd64`. Nos Mac con Apple Silicon execútase emulada; é o esperado e coincide coa arquitectura de produción.

`make bootstrap` instala as dependencias revisadas do cliente web e o Chromium fixado por Playwright, sen iniciar servizos. Cando subas a versión de Playwright, volve executar `make bootstrap` para baixar o binario compatible.

`make check` non abre ningún navegador. Se non vas lanzar as probas E2E, podes omitir esa descarga con `INSTALL_TEST_BROWSER=0 make bootstrap` (é o que fai a integración continua).

`make test` acepta opcións adicionais para as probas unitarias de Go en `GO_TEST_FLAGS`. O gate público execútase con `GO_TEST_FLAGS=-race` para detectar carreiras de datos; en local convén facer o mesmo cando toques concorrencia.

Para executar as probas de integración desde un volume baleiro:

```sh
docker compose -f deploy/dev/compose.yaml down -v
make dev-db
make migrate
make test-integration
```

Se só queres lanzar parte da suite, pasa un patrón de `go test -run` en `RUN`, por exemplo `make test-integration RUN='TestForecastRead(Current|Exact)'`. O target mantén `DATABASE_URL` e as opcións fixas, e executa os paquetes de un en un porque comparten base de datos.

### Operacións de predición

A [referencia da CLI](reference/cli.md) recolle as ordes, argumentos, saídas e códigos de saída. Para tarefas concretas, consulta as [guías prácticas](how-to/README.md).

### Gate público de calidade

GitHub Actions executa o gate público en cada *pull request* e en cada *push* a `main`. Só ten permiso de lectura (`contents: read`): sen segredos, ambientes, permisos de despregamento nin acceso SSH.

`make check` valida a saída xerada, o límite público, a documentación, o lint, as probas e as compilacións. `make check-generated` rexenera o código e comproba que os ficheiros rastrexados non cambiaron. `make check-boundary` verifica que ningún nome rastreado coincida coas exclusións privadas de `.gitignore` e que ningún contido expoña credenciais nin marcadores de planificación privada. `make check-docs` comproba ligazóns relativas, áncoras e diagramas do esquema.

`make lint` revisa o formato e o `vet` de Go, o lint e os tipos da web e, con `make lint-go`, os límites de tamaño e complexidade de Go mediante o `golangci-lint` fixado en `tools/golangci-lint/go.mod`: 300 liñas por ficheiro, 40 liñas por función sen comentarios e complexidade ciclomática de 10. O código xerado queda excluído e os ficheiros `_test.go` só se comproban pola complexidade. Cada `//nolint` ten que nomear o analizador e xustificarse no propio comentario.

### Antes de propoñer un cambio

1. Comproba que non inclúes credenciais, respostas privadas de provedores nin datos persoais.
2. Cando cambies texto visible, mantén os cinco idiomas publicados (`gl`, `es`, `en`, `fr` e `de`) aliñados semanticamente, co galego como fonte.
3. Non engadas dependencias, servizos externos nin cambios de licenza sen unha decisión explícita.
4. Non copies neste repositorio documentos internos de produto ou planificación (contratos, tarefas, skills ou prompts).

Consulta `make help` para ver os targets de Make dispoñibles e a [CLI](reference/cli.md) para a referencia das ordes.

## Castellano

Sae Fora funciona en producción y aceptamos cambios pequeños y verificables dentro de una tarea aprobada.

### Requisitos previos

Para trabajar en local necesitas un runtime de contenedores compatible con Compose, como Colima o Docker Desktop.

La imagen de PostGIS solo se publica para `linux/amd64`. En los Mac con Apple Silicon se ejecuta emulada; es lo esperado y coincide con la arquitectura de producción.

`make bootstrap` instala las dependencias revisadas del cliente web y el Chromium fijado por Playwright, sin iniciar servicios. Cuando subas la versión de Playwright, vuelve a ejecutar `make bootstrap` para bajar el binario compatible.

`make check` no abre ningún navegador. Si no vas a lanzar las pruebas E2E, puedes omitir esa descarga con `INSTALL_TEST_BROWSER=0 make bootstrap` (es lo que hace la integración continua).

`make test` acepta opciones adicionales para las pruebas unitarias de Go en `GO_TEST_FLAGS`. El gate público se ejecuta con `GO_TEST_FLAGS=-race` para detectar carreras de datos; en local conviene hacer lo mismo cuando toques concurrencia.

Para ejecutar las pruebas de integración desde un volumen vacío:

```sh
docker compose -f deploy/dev/compose.yaml down -v
make dev-db
make migrate
make test-integration
```

Si solo quieres lanzar parte de la suite, pasa un patrón de `go test -run` en `RUN`, por ejemplo `make test-integration RUN='TestForecastRead(Current|Exact)'`. El target mantiene `DATABASE_URL` y las opciones fijas, y ejecuta los paquetes de uno en uno porque comparten base de datos.

### Operaciones de predicción

La [referencia de la CLI](reference/cli.md) recoge comandos, argumentos, salidas y códigos de salida. Para tareas concretas, consulta las [guías prácticas](how-to/README.md) (en gallego).

### Gate público de calidad

GitHub Actions ejecuta el gate público en cada *pull request* y en cada *push* a `main`. Solo tiene permiso de lectura (`contents: read`): sin secretos, entornos, permisos de despliegue ni acceso SSH.

`make check` valida la salida generada, el límite público, la documentación, el lint, las pruebas y las compilaciones. `make check-generated` regenera el código y comprueba que los archivos rastreados no han cambiado. `make check-boundary` verifica que ningún nombre rastreado coincida con las exclusiones privadas de `.gitignore` y que ningún contenido exponga credenciales ni marcadores de planificación privada. `make check-docs` comprueba enlaces relativos, anclas y diagramas del esquema.

`make lint` revisa el formato y el `vet` de Go, el lint y los tipos de la web y, con `make lint-go`, los límites de tamaño y complejidad de Go con el `golangci-lint` fijado en `tools/golangci-lint/go.mod`: 300 líneas por archivo, 40 líneas por función sin comentarios y complejidad ciclomática de 10. El código generado queda excluido y los archivos `_test.go` solo se comprueban por complejidad. Cada `//nolint` debe nombrar el analizador y justificarse en el propio comentario.

### Antes de proponer un cambio

1. Comprueba que no incluyes credenciales, respuestas privadas de proveedores ni datos personales.
2. Cuando cambies texto visible, mantén los cinco idiomas publicados (`gl`, `es`, `en`, `fr` y `de`) alineados semánticamente, con el gallego como fuente.
3. No añadas dependencias, servicios externos ni cambios de licencia sin una decisión explícita.
4. No copies en este repositorio documentos internos de producto o planificación (contratos, tareas, skills o prompts).

Consulta `make help` para ver los targets de Make disponibles y la [CLI](reference/cli.md) para la referencia de los comandos.
