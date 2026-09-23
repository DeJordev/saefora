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

### Gate público de calidade

GitHub Actions executa o gate público en cada *pull request* e en cada *push* a `main`. Só dispón do permiso de lectura `contents: read`; non recibe segredos, ambientes, capacidades de despregamento nin acceso SSH.

`make check` executa a comprobación de saída xerada, do límite público, o lint, as probas e as compilacións. `make check-generated` rexenera a saída e comproba que os ficheiros rastrexados non se moveron. `make check-boundary` comproba que ningún ficheiro rastrexado coincide coa lista de exclusión privada de `.gitignore`.

### Antes de propoñer un cambio

1. Comproba que non inclúe credenciais, respostas privadas de provedores nin datos persoais.
2. Mantén o galego e o castelán semanticamente aliñados cando cambie texto visible.
3. Non engadas dependencias, servizos externos ou cambios de licenza sen unha decisión explícita.
4. Non copies a este repositorio ADR, especificacións, tarefas, skills, prompts ou materiais privados de planificación.

Consulta `make help` para a superficie de comandos estable actual.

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

### Gate público de calidad

GitHub Actions ejecuta el gate público en cada *pull request* y en cada *push* a `main`. Solo dispone del permiso de lectura `contents: read`; no recibe secretos, entornos, capacidades de despliegue ni acceso SSH.

`make check` ejecuta la comprobación de salida generada, del límite público, el lint, las pruebas y las compilaciones. `make check-generated` regenera la salida y comprueba que los archivos rastreados no se han movido. `make check-boundary` comprueba que ningún archivo rastreado coincide con la lista de exclusión privada de `.gitignore`.

### Antes de proponer un cambio

1. Comprueba que no incluye credenciales, respuestas privadas de proveedores ni datos personales.
2. Mantén el gallego y el castellano semánticamente alineados cuando cambie texto visible.
3. No añadas dependencias, servicios externos o cambios de licencia sin una decisión explícita.
4. No copies a este repositorio ADR, especificaciones, tareas, skills, prompts ni materiales privados de planificación.

Consulta `make help` para conocer la superficie actual de comandos estables.
