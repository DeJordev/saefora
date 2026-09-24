# Sae Fora

[Versión en castellano](README.es.md)

Sae Fora está a preparar unha base técnica para escoller momentos axeitados
para actividades ao aire libre en Galicia mediante predicións meteorolóxicas
explicables e comparacións con observacións históricas.

## Estado

Esta base aínda non ofrece predicións nin recomendacións utilizables para as
persoas usuarias. Xa descarga, normaliza e arquiva a predición WRF de 1 km de
MeteoSIX, pero só desde a liña de comandos e para desenvolvemento: non hai
API pública nin interface web de predición, catálogo real de obxectivos de
predición, programador nin despregamento. Consulta as
[operacións de predición](docs/contributing.md#operacións-de-predición).

Tampouco inclúe rutas ou estacións, valoración de condicións, contas,
seguimento nin envío de contido por parte das persoas usuarias.

## Principios

- Explicar as condicións antes que reducilas a unha puntuación opaca.
- Diferenciar predicións, observacións e inferencias.
- Mostrar as fontes, a calidade dos datos e a información incompleta.
- Non garantir o tempo futuro nin a seguridade dunha actividade.
- Recoller e conservar unicamente os datos necesarios.

## Requisitos e inicio local

Para desenvolver localmente necesitas Go 1.26.0, Node.js 24.19.0 con npm,
Make, Git e un runtime de contedores compatible con Compose.

O percorrido verificado desde unha copia limpa é:

```sh
make bootstrap
make dev-db
make migrate
make test-integration
make generate
make generate
make check
```

`make bootstrap` instala as ferramentas, dependencias e o Chromium de proba
fixados, sen iniciar servizos. Consulta [como contribuír](docs/contributing.md)
para o procedemento de integración desde un volume baleiro e a descrición de
toda a superficie de comandos.

## Documentación

A [documentación técnica](docs/README.md) reúne titoriais, guías prácticas,
referencia e explicacións sobre o funcionamento actual do sistema.

## Base técnica

- Backend en Go sobre a biblioteca estándar `net/http`.
- API REST definida primeiro con OpenAPI.
- Cliente web en Nuxt, Vue e TypeScript, xerado como sitio estático.
- PostgreSQL con PostGIS.

A produción serve a saída estática prerenderizada de Nuxt e non precisa un
proceso de Node.js.

## Licenza

O código publícase baixo a [GNU Affero General Public License v3.0](LICENSE). Os datos incorporados ao produto poden ter licenzas e requisitos de atribución propios, que se documentarán por fonte.
