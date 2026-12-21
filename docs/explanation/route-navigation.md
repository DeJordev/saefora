# Navegación compartible das rutas

As ligazóns do catálogo e do detalle dunha ruta describen o que se está a
consultar para poder compartilo ou volver a el. O idioma e a identidade da
ruta van no camiño: `/rutas/` e `/rutas/{id}/` en galego, `/es/rutas/` e
`/es/rutas/{id}/` en castelán. O resto vai en parámetros de consulta
documentados, que recoñece e escribe `web/app/routeexperience/navigation-query.ts`.

## Parámetros

| Páxina | Parámetro | Forma | Valor por defecto |
|---|---|---|---|
| Catálogo | `bbox` | `oeste,sur,leste,norte` en graos WGS 84 | sen filtro de zona |
| Catálogo | `maxDurationMinutes` | `120`, `240`, `360` ou `480` | calquera duración |
| Detalle | `date` | `AAAA-MM-DD` | primeiro día dispoñible |

A zona segue a mesma regra que a API pública: catro números decimais finitos,
lonxitudes entre −180 e 180, latitudes entre −90 e 90, oeste menor ca leste e
sur menor ca norte; unha caixa que cruza o antimeridiano non é válida. A web
non acepta formas que a API rexeitaría nin amplía a API. A duración admite
ceros á esquerda, coma a API, pero só os catro límites que ofrece o catálogo.
O día ten que ser unha data real do calendario e interprétase como data de
inicio en Europe/Madrid, nunca como un instante UTC.

Os valores por defecto non se escriben: unha ligazón sen `bbox` mostra toda a
zona sen inventar unha caixa e unha sen `maxDurationMinutes` non limita a
duración.

## Parámetros non válidos

Cada parámetro xúlgase por separado: unha zona mal formada non descarta unha
duración válida nin ao revés. Un parámetro documentado baleiro, sen valor ou
repetido non é válido. O que non é válido non se aplica, móstrase un aviso
localizado e a URL corríxese substituíndo a entrada actual do historial.

As claves descoñecidas nunca se converten en estado nin se envían á API, pero
a corrección consérvaas tal como chegaron. As ligazóns xeradas só escriben os
parámetros documentados; ningunha leva cursores, identificadores internos de
obxectivos de pronóstico nin un destino de retorno arbitrario.

## Zona do catálogo desde o mapa

Co mapa do catálogo activo, mover ou achegar o mapa non escribe a URL nin pide
rutas. «Buscar nesta zona» aplica a zona visible como `bbox` coa duración
escollida, substitúe a entrada actual do historial conservando as claves
alleas, esquece a orixe de retorno e volve cargar o catálogo desde a primeira
petición sen cursor. «Ver toda Galicia» só retira `bbox`, conserva a duración e tamén
volve empezar. Cambiar a duración usa a zona aplicada, nunca unha vista do
mapa aínda sen buscar. A vista pendente e a ruta seleccionada no mapa non
entran na URL. Mentres a nova carga está en curso desaparecen a táboa, os
marcadores e a selección anteriores, e unha resposta obsoleta non cambia nada;
os bloques seguintes engaden filas e marcadores sen mover o mapa.

## Día do detalle

O detalle le `date` cando se abre e agarda á primeira valoración que responde
polo horizonte da predición; un fallo temporal non conta, e o reintento
aplica a ligazón. Se ese día ten xanelas candidatas, móstrase sen máis. Se a
data non é válida, ou xa non ten xanelas (por exemplo, porque pasou), móstrase
o primeiro día dispoñible cunha explicación. Sen ningunha xanela móstrase o
estado correspondente da valoración e explícase que non se pode amosar o día
pedido: unha data válida consérvase para unha valoración posterior da mesma
ruta e unha mal formada retírase. Non se inventan días.

Desde esa valoración, a URL reflicte sempre o día aceptado que se mostra,
tamén o primeiro dispoñible dunha visita sen `date`. Escoller outro día
substitúe a entrada actual do historial, polo que Atrás sae da ruta en lugar
de percorrer os días consultados, e non fai ningunha consulta nova. Mentres
unha actualización está pendente a URL non cambia; cando se acepta, recolle o
día reconciliado. Se a actualización deixa a valoración sen xanelas, conserva
a data e explica que non pode amosar ese día; unha actualización posterior
pode recuperalo. Os cambios da consulta tampouco volven valorar a ruta.

## Volver ao catálogo

Un clic ordinario nunha ruta do catálogo abre o detalle na mesma lapela sen
recargar a páxina e lembra esa exploración: os filtros aplicados, todas as
rutas cargadas, o cursor opaco seguinte e o estado da continuación. Se ao
saír había unha páxina pendente, a petición cancélase e a continuación queda
dispoñible para pedila de novo co mesmo cursor. Ao volver a esa mesma entrada
do historial, o catálogo móstrase de inmediato sen pedir nada, o enrutador
recupera a posición do desprazamento que gardou nela e o foco do teclado volve
á ligazón seguida, salvo que o visitante xa o puxese noutro sitio. A lista
restaurada é unha comodidade para seguir explorando, non unha garantía de que
esas rutas sigan publicadas: o detalle comproba sempre a dispoñibilidade en
directo.

Se o mapa do catálogo estaba listo ao saír, lémbranse tamén o seu centro, o
seu zoom, o aviso de zona aínda sen aplicar e a ruta seleccionada. A volta crea
de novo o mapa nesa vista sen mover o foco nin a posición restaurada. Dun mapa
cargando ou fallado non se lembra ningunha vista. Esta restauración só ocorre
nesa volta da mesma lapela: unha páxina nova, unha recarga, unha ligazón
compartida ou outra lapela cargan o mapa na súa vista inicial.

A ligazón visible «Volver ao catálogo de rutas» do detalle fai o mesmo que
Atrás cando a visita se abriu desde esa orixe: o seu `href` mostra a URL
filtrada da orixe e un clic ordinario volve a ela. Desde un detalle aberto
directamente leva ao catálogo inicial do seu idioma.

A memoria é só desta lapela e garda unha única orixe: non usa
`localStorage`, `sessionStorage`, cookies nin o servidor, e non garda
peticións, valoracións nin datos do detalle. Unha recarga, outra lapela ou
unha entrada directa empezan sen ela, e aplicar filtros novos esquécea. Os
clics con modificadores ou co botón central seguen sendo ligazóns ordinarias
que o navegador abre ao seu xeito, sen tocar a orixe da lapela actual.

As ligazóns canónicas e `hreflang` non levan consulta: un filtro ou un día
non crean páxinas nin artefactos estáticos novos.

Volver ás [explicacións](README.md).
