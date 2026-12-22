# Sae Fora

[Castellano](README.es.md) · [English](README.en.md)

Sae Fora axuda a escoller boas horas para saír ao monte en Galicia. Explica por que cada tramo resulta favorable, mixto ou desfavorable con predicións que podes revisar e permite comparalas coas observacións gardadas das estacións.

## Estado

Sae Fora funciona en [saefora.com](https://saefora.com) e tamén en local para desenvolvemento. Hoxe podes:

- Descargar, normalizar e arquivar a predición WRF de 1 km de MeteoSIX desde a liña de comandos. Consulta as [operacións de predición](docs/contributing.md#operacións-de-predición).
- Importar, revisar e publicar rutas de sendeirismo, e navegar polo catálogo público.
- Valorar xanelas candidatas de sendeirismo coa política `hiking-v1`. Nas rutas publicadas, a duración prevista redondéase á hora superior e valóranse rutas de ata 12 horas tras o redondeo. Para un punto escollido por nome, coordenadas ou mapa, podes elixir xanelas de 2, 4 ou 6 horas.
- Arquivar observacións diarias das estacións de MeteoGalicia cunha [carga desde a liña de comandos](docs/reference/cli.md#arquivo-de-observacións) e consultar, por estación e data, o resumo, as horas e a comparación con outros anos.
- Usar estas consultas desde a API REST pública e a web estática, dispoñible en galego, castelán, inglés, francés e alemán (`gl`, `es`, `en`, `fr`, `de`).

As valoracións serven para decidir; non garanten o tempo nin fan segura unha ruta. Para empezar, segue as guías para [consultar as xanelas dunha ruta](docs/how-to/consult-route-windows.md), [dun punto](docs/how-to/consult-location-windows.md) ou [as observacións históricas](docs/how-to/consult-observations.md).

A sincronización periódica da predición e das observacións, a conciliación de rutas, as copias de seguridade e o despregamento endurecido en VPS están en `deploy/` e explícanse na guía para [operar os servidores](docs/how-to/operate-servers.md). Non hai contas, seguimento, envío de contido por parte das persoas usuarias nin escalada.

## Principios

- Explicar as condicións en lugar de reducilas a unha puntuación opaca.
- Diferenciar predicións, observacións e inferencias.
- Mostrar as fontes, a calidade dos datos e os ocos que faltan.
- Non garantir o tempo futuro nin a seguridade dunha actividade.
- Recoller e gardar só os datos necesarios.

## Requisitos e inicio local

Necesitas Go 1.26.0, Node.js 24.19.0 con npm, Make, Git e un runtime de contedores compatible con Compose.

Este percorrido está verificado desde unha copia limpa:

```sh
make bootstrap
make dev-db
make migrate
make test-integration
make generate
make generate
make check
```

`make bootstrap` instala as ferramentas, dependencias e o Chromium de proba fixados, sen iniciar servizos. Consulta [como contribuír](docs/contributing.md) para levantar a suite de integración desde un volume baleiro e ver os comandos dispoñibles.

## Documentación

A [documentación técnica](docs/README.md) reúne titoriais, guías prácticas, referencia e explicacións. Hai unha versión equivalente en inglés en [`docs/en/README.md`](docs/en/README.md).

## Base técnica

- Backend en Go sobre a biblioteca estándar `net/http`.
- API REST definida primeiro con OpenAPI.
- Cliente web en Nuxt, Vue e TypeScript, xerado como sitio estático.
- PostgreSQL con PostGIS.

Produción serve a saída estática prerenderizada de Nuxt e non precisa un proceso de Node.js.

## Licenza

O código publícase baixo a [GNU Affero General Public License v3.0](LICENSE). Os datos incorporados ou consultados teñen licenzas e condicións de atribución propias, documentadas por fonte.
