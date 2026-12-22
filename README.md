# Sae Fora

[Versión en castellano](README.es.md)

Sae Fora axuda a escoller momentos axeitados para actividades ao aire libre en
Galicia mediante predicións meteorolóxicas explicables e comparacións con
observacións históricas.

## Estado

Sae Fora está despregado en [saefora.com](https://saefora.com) e tamén se pode
executar en local para desenvolvemento. Xa permite:

- Descargar, normalizar e arquivar a predición WRF de 1 km de MeteoSIX desde
  a liña de comandos. Consulta as
  [operacións de predición](docs/contributing.md#operacións-de-predición).
- Importar, revisar e publicar rutas de sendeirismo, e consultar o catálogo
  de rutas publicadas.
- Valorar as condicións das xanelas candidatas de sendeirismo coa política
  `hiking-v1`. Nas rutas publicadas, a duración prevista redondéase á hora
  superior e valóranse as rutas de ata 12 horas tras o redondeo. Para un punto
  escollido por nome, coordenadas ou mapa, pódense elixir xanelas de 2, 4 ou 6
  horas.
- Arquivar as observacións diarias das estacións de MeteoGalicia cunha
  [carga desde a liña de comandos](docs/reference/cli.md#arquivo-de-observacións)
  e consultar, por estación e data, o resumo, as horas e a comparación con
  outros anos.
- Ofrecer estas consultas mediante a API REST pública e o cliente web
  estático, dispoñible en galego, castelán, inglés, francés e alemán (`gl`,
  `es`, `en`, `fr`, `de`).

As valoracións son información para decidir, non unha garantía do tempo nin
da seguridade dunha actividade. Para empezar, segue as guías para
[consultar as xanelas dunha ruta](docs/how-to/consult-route-windows.md),
[dun punto](docs/how-to/consult-location-windows.md) ou
[as observacións históricas](docs/how-to/consult-observations.md).

A sincronización periódica da predición e das observacións, a conciliación de
rutas, as copias de seguridade e o despregamento endurecido en VPS están
recollidos en `deploy/` e documentados na guía para
[operar os servidores](docs/how-to/operate-servers.md). Non inclúe contas,
seguimento, envío de contido por parte das persoas usuarias nin escalada.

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
