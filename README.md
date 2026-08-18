# Sae Fora

[Versión en castellano](README.es.md)

Sae Fora axuda a escoller momentos axeitados para realizar actividades ao aire libre en Galicia mediante predicións meteorolóxicas explicables e comparacións con observacións históricas.

## Estado

O proxecto atópase no inicio do desenvolvemento. Aínda non ofrece predicións nin recomendacións utilizables. A primeira actividade será o sendeirismo; a escalada deportiva exterior está prevista como ampliación posterior ao produto mínimo viable.

## Principios

- Explicar as condicións antes que reducilas a unha puntuación opaca.
- Diferenciar predicións, observacións e inferencias.
- Mostrar as fontes, a calidade dos datos e a información incompleta.
- Non garantir o tempo futuro nin a seguridade dunha actividade.
- Recoller e conservar unicamente os datos necesarios.

## Tecnoloxía prevista

- Backend en Go sobre a biblioteca estándar `net/http`.
- API REST definida primeiro con OpenAPI.
- Cliente web en Nuxt, Vue e TypeScript, xerado como sitio estático/PWA.
- PostgreSQL con PostGIS.

Os comandos de instalación e desenvolvemento engadiranse xunto coa base executable do proxecto. Consulta [como contribuír](docs/contributing.md) para coñecer os límites actuais.

## Licenza

O código publícase baixo a [GNU Affero General Public License v3.0](LICENSE). Os datos incorporados ao produto poden ter licenzas e requisitos de atribución propios, que se documentarán por fonte.
