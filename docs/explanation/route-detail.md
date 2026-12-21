# Detalle dunha ruta

As páxinas `/rutas/{id}/` (galego, canónica) e `/es/rutas/{id}/` montan
`RouteDetailPage.vue`, que le a publicación estática, describe a cabeceira e
mostra `RouteDetail.vue`; presentan os feitos da revisión publicada
vixente e, despois deles, o resumo da súa valoración meteorolóxica, que só
chega en directo desde o navegador.

## Identidade desde a URL

O identificador sae sempre da URL do navegador, nunca do documento servido.
Por iso unha mesma carcasa de carga xenérica pode servir calquera ruta: o
servidor estático entrégaa cando aínda non existe o artefacto da publicación
vixente e o navegador pide a ruta á API ao abrir a páxina. A carcasa xérase
prerenderizando un identificador marcador sen publicación e non garda o
camiño renderizado na súa carga útil: se o gardase, o enrutador de Nuxt
retomaría ese camiño marcador en lugar da URL pedida. A carcasa aínda pide a
súa propia carga útil nese camiño marcador; a garda respóndelle 404 e a páxina
segue sen ela. Só se aceptan UUID
en minúsculas, a mesma forma que admite a garda estática; calquera outro
identificador, ou un parámetro con varios segmentos, produce a páxina xenérica
de ruta non dispoñible sen ningunha petición.

## Publicación estática

Durante a xeración das páxinas de ruta, a variable
`SAEFORA_ROUTE_DETAIL_INPUT` indica un directorio con publicacións públicas,
un ficheiro `{id}.json` por ruta con `route` e `publicationToken`. O servidor
de renderizado le só o ficheiro do identificador xa validado. Se existe, a
páxina contén os feitos no HTML e na súa carga útil antes de executar
JavaScript; se non existe, a páxina é a carcasa de carga. Un ficheiro que non
sexa a publicación válida desa ruta fai fallar a xeración en lugar de
producir en silencio unha carcasa. Sen a variable, como na construción xeral
do sitio, ningunha páxina de detalle contén datos de rutas. O navegador nunca
le esa entrada: o código que a le só existe na construción do servidor.

## Feitos segundo a orixe

`RouteFacts.vue` mostra os feitos das dúas vías de publicación. Unha ruta
manual presenta a súa descrición, a última revisión do acceso e a atribución
editorial. Unha ruta importada dunha fonte aberta (`origin: synced`) presenta
no seu lugar a sección «Orixe dos datos» («Origen de los datos»): a fonte co
enlace ao rexistro, a autoría, a atribución, a licenza, a data de actualización
rotulada segundo o que a fonte data, a data de extracción e o modelo de
elevacións. Se a fonte só se pode datar pola extracción, só se mostra esa data.
Á beira da duración indícase se é da fonte ou estimada.

O nome conserva o idioma da fonte, sen traducir; se non se puido determinar, o
elemento leva `lang=""`. A descrición só aparece se a fonte a ofrece. A sección
avisa sempre de que Sae Fora non comprobou o estado nin o acceso e, cando
corresponde, de que os datos son da comunidade de OpenStreetMap ou de que o
trazado é turístico e non oficial. Unha
ficha con algún enlace que non sexa `https` non se recoñece como publicación.

Para estimar a duración cando a fonte non a indica, Sae Fora aplica a regra
DIN 33466. O tempo horizontal é a distancia a 4 km/h. O tempo vertical é a
suma do ascenso a 300 m/h e do descenso a 500 m/h. A estimación suma o maior
dos dous tempos e a metade do menor, e redondea ao minuto superior. O ascenso
e o descenso calcúlanse sobre o trazado normalizado con mostras do IGN MDT25
a 25 m como máximo e interpolación bilinear. Acumúlanse os cambios de 5 m ou
máis respecto da última cota aceptada. Esta duración prevista é a que se
redondea á hora superior para a valoración meteorolóxica.

## Metadatos

O título, a ligazón canónica e a alternativa `hreflang` do outro idioma só
aparecen cando a páxina presenta unha publicación validada: a estática ou,
despois de JavaScript, a que acaba de chegar da API. A carcasa compartida
leva só o título xenérico e o idioma da interface, porque non pertence a
ningunha ruta concreta e non promete identidade antes de executar
JavaScript. A canónica constrúese só co identificador, sen parámetros de
consulta. Na interface castelá, o título usa o nome revisado en castelán ou o
galego se non existe.

## Valoración en directo

A valoración meteorolóxica nunca forma parte da publicación estática: a
entrada de xeración só leva feitos e `publicationToken`, e as xanelas, a
execución e o instante de consulta só existen na resposta en directo de
`getRouteEvaluation`. `route-evaluation.ts` recoñece esa resposta en dúas
partes independentes. Se a publicación non é válida para a ruta pedida,
rexéitase enteira. Se a publicación é válida pero algún campo presentado da
valoración non o é, consérvanse só os feitos e descártase toda a valoración,
de modo que nunca se amosa unha lista parcial de xanelas nin unha categoría
alterada.

Os estados sen execución promovida, fallo temporal e duración non admitida
non levan `candidates`. Se a resposta inclúe ese campo, aínda que estea
baleiro, a valoración rexéitase e mantéñense os feitos cun erro que permite
reintentar, en lugar de ocultar unha resposta contraditoria.

A comprobación cobre o que presenta o resumo: estado e motivo coñecidos;
duración en horas igual ao teito dos minutos previstos da ruta, con
`unsupported_duration` exactamente cando supera as 12 horas; xanelas `ready`
non baleiras e listas baleiras nos estados sen xanelas; inicios en hora UTC
exacta, instantes UTC reais e lonxitude igual á duración; categorías
coñecidas; e condición limitante principal só en xanelas mixtas ou
desfavorables.

Toda resposta aceptada ten que traer `consultedAt` como instante UTC real.
Os estados que avaliaron unha execución (`ready`, `no_horizon` e
`insufficient_horizon`) teñen ademais que traer `policyVersion` como texto
non baleiro, modelo e malla non baleiros,
`referenceTime` como instante UTC real, `runAgeSeconds` finito e non negativo
e unha lista de avisos con só `stale_run` e a súa idade finita e non negativa.
Os estados sen execución rexeitan un campo `forecast` inesperado; o contexto
escolle a execución polo estado recoñecido, non pola presenza dun campo.
Acéptase calquera versión de política non baleira, tamén unha que a páxina
non sabe explicar; `appliedPolicyVersion` devolve a versión aplicada só neses
tres estados. As idades acéptanse tal como as dá o servidor: non se esixe que coincidan coa
diferenza entre instantes. Se falla calquera destes campos, a valoración
trátase como non válida. `forecast-context.ts` le ese instante e esa execución
sen tomar nunca a execución doutra valoración, etiqueta os instantes en
Europe/Madrid con data, hora e desprazamento UTC, e divide a idade en horas e
minutos enteiros e segundos restantes, sen arredondar cara arriba nin
depender do reloxo: a idade amosada é a do momento da consulta e non decide
por si mesma se a execución é antiga.

`candidate-evidence.ts` recoñece tamén a evidencia de condicións de cada
xanela: os catro indicadores, únicos e na orde do contrato (precipitación,
vento, temperatura e luz do día); categorías e peor categoría coñecida con
valores do contrato; peor observación e condición limitante principal
completas, co discriminador do seu indicador, valores numéricos finitos,
dirección do vento opcional e, na luz do día, saída e posta do sol; ausencias
do propio indicador con causa coñecida e, na luz do día, data solar UTC real;
e o bloque de neve separado, coas súas lecturas, ausencias de cota de neve e
avisos `snow_level_near_point`. Os puntos son enteiros de 1 a 5 e os
instantes, instantes UTC reais. Só se aplican os límites documentados: non se
inventan límites meteorolóxicos.

É recoñecemento da forma do que se presenta, non unha segunda avaliación: non
se recalculan peores valores, empates, luz do día, limiares nin categorías, e
as coordenadas efectivas, que non se presentan, consérvanse sen validar. Unha evidencia mal formada nunha soa xanela descarta toda a
valoración polo mesmo camiño de valoración non válida con reintento, sen
omitir en silencio a parte errónea.

`candidate-time.ts` le cada instante na hora de Europe/Madrid, sexa cal sexa
o fuso do navegador, e conserva o instante orixinal e a diferenza con UTC.
No cambio de outono a mesma hora local aparece dúas veces e só a diferenza
distingue os dous instantes; no de primavera a hora saltada nunca se inventa.
Unha xanela que remata nunha data local posterior indícao, e as xanelas
ordénanse polo seu inicio sen fusionalas. A data nómease co día da semana dos
recursos da interface e en forma numérica, para que un navegador sen datos
ICU galegos non a amose noutro idioma.

`candidate-day.ts` agrupa as xanelas pola data local do seu inicio en
Europe/Madrid, nunca pola data UTC nin pola data de remate. Só existen os días
nos que comeza polo menos unha xanela: non se inventan datas intermedias nin
fóra do horizonte subministrado, e cada xanela segue separada, unha soa vez e
na orde do seu inicio. Ao chegar unha nova valoración consérvase o día
seleccionado se aínda ten xanelas; se non, selecciónase o primeiro dispoñible
e indícase que o anterior desapareceu. A selección inicial do primeiro día non
é unha substitución e non leva ese aviso. Mentres non hai xanelas, o día
seleccionado gárdase para aplicar a mesma regra á seguinte valoración.
A selección pertence á ruta aberta: unha nova publicación da mesma ruta,
aínda co token cambiado, consérvaa, pero outra ruta ou unha nova montaxe
empeza polo día da ligazón se ten xanelas ou, se non, polo primeiro día. Escoller un día non
fai ningunha consulta nin cambia a publicación: o día aceptado escríbese en
`date` substituíndo a entrada actual do historial, como explica a
[navegación compartible](route-navigation.md#día-do-detalle), e non se garda
no navegador.

O día escóllese con botóns (`aria-pressed`) e a diferenza con UTC aparece
unha soa vez xunto a eles. As xanelas do día preséntanse como Master-Detail
(`CandidateMasterDetail.vue`): a liña temporal e a lista compacta escollen a
xanela que detalla un único panel de condicións (`CandidateConditions.vue`).
`night-groups.ts` agrupa dúas ou máis xanelas contiguas con luz diurna
desfavorable nun bloque pregado na lista e na liña temporal, sen ocultar,
filtrar nin volver valorar ningunha: o bloque desprégase e prégase con
`aria-expanded`. Ao recibir un día ábrese o grupo que contén a xanela
escollida ou, se todo o día carece de luz, o único grupo; escoller unha xanela
dun grupo pregado ábreo. O estado aberto é só presentación: cambiar de día ou
recibir unha nova valoración volve calculalo. Mentres carga ou falla a
valoración non queda evidencia anterior visible.

Cada apertura válida, tamén a dunha publicación estática, fai unha soa
consulta en directo despois de montar a páxina. Mentres tanto os feitos
estáticos seguen visibles e o resumo anuncia a súa propia carga, sen mover o
foco. Unha resposta válida substitúe á vez os feitos, o token e a valoración;
se o token difire do da publicación amosada, a liña de estado da ruta indica
que se cargou a publicación vixente sen afirmar que cambiou o texto, porque o
token tamén cambia ao rotar a chave de sinatura. Unha retirada (400 ou 404)
ou un fallo da operación completa (transporte, HTTP ou publicación inválida)
retira os feitos e a valoración anteriores. O reintento da valoración repite
a mesma consulta conxunta coas mesmas regras: conserva os feitos mentres
carga, mantén o foco no botón e, se o visitante segue nel, pásao despois ao
título do resumo, á mensaxe de ruta non dispoñible ou ao reintento da ruta
se fallou a operación completa; se a valoración volve fallar, o foco queda no
mesmo botón. Unha consulta pertence á ruta aberta: cambiar de ruta ou
desmontar cancela tamén un reintento pendente e fai inertes as súas
respostas e movementos de foco. Un único propietario,
`useRouteDetailConsultation.ts`, fai a consulta, controla a súa cancelación e
garda o par publicación-valoración amosado; `RouteDetail.vue` só decide o foco.

## Actualización manual

Despois do resumo, `RouteForecastContext.vue` amosa a consulta e a execución
de calquera valoración recoñecida. Só se consulta ao abrir, ao reintentar e
ao premer «Actualizar predición»: non hai consultas periódicas nin
reintentos automáticos, e cambiar de día, escoller xanela ou abrir un grupo
nocturno non consulta. O botón só se ofrece cando hai un par recoñecido que non é un fallo temporal;
nese caso o reintento do resumo segue sendo o único control.

Mentres se actualiza, o par anterior segue enteiro: feitos, token,
valoración, instante de consulta, execución, día, xanela escollida e grupos
nocturnos abertos, que seguen funcionando. O botón segue no seu sitio con
`aria-disabled`, unha segunda activación non fai nada e anúnciase que se
amosa a consulta anterior. Unha resposta recoñecida que non sexa un fallo
temporal substitúe todo o par á vez, tamén cando trae menos xanelas, ningunha
ou unha duración non admitida; conserva o día se aínda ten xanelas ou volve
ao primeiro cun aviso, recalcula os grupos abertos e anuncia a publicación
vixente se cambiou o token. Calquera outra resposta (transporte, HTTP, publicación ou
valoración inválidas, ou `temporary_failure` aínda que traia outro token)
conserva o par anterior coas súas datas, anuncia que non se puido actualizar
e o mesmo botón pasa a «Reintentar». Un 400 ou 404 retira o par e amosa a
ruta non dispoñible; só entón, se o botón tiña o foco ao chegar a resposta e
a consulta segue sendo a vixente, o foco pasa á mensaxe. Noutro caso o foco
queda no botón ou onde o levase o visitante. Cambiar de ruta ou desmontar
cancela a actualización pendente e fai inertes as súas respostas.

## Mapa

Despois da nota sobre o acceso ou da orixe dos datos, e antes das xanelas, a
páxina ofrece o mapa do trazado da publicación mostrada. `RouteDetailPage.vue` pasa
o estilo configurado en `runtimeConfig.public.routeMapStyleUrl`; sen estilo
non hai bloque de mapa. O mapa nunca consulta a ruta de novo, nin sequera ao
fallar. Unha actualización pendente ou fallida e unha aceptada co mesmo
`publicationToken` conservan o mapa e a súa vista; outro token, outra ruta ou
a retirada da ruta elimínano. Se a retirada elimina o mapa, ou a orixe dos
datos, mentres ten o foco, o foco pasa á liña de estado de ruta non dispoñible,
salvo que xa estea noutro control. A activación, a privacidade e o recoñecemento explícanse en
[cartografía do detalle](route-cartography.md).

## Metodoloxía

Mentres se amosan feitos válidos dunha ruta, o detalle remata co despregable
«Como valoramos as condicións» de `RouteMethodology.vue`, despois do contexto
da predición ou, se non o hai, do resumo. Aparece tamén cos feitos estáticos
antes da primeira consulta, mentres se valora e cunha valoración inválida, un
fallo temporal, sen execución ou cunha duración non admitida; nestes casos
describe `hiking-v1` como política documentada e indica que esta consulta non
ten política aplicada nin execución. Con `ready`, `no_horizon` ou
`insufficient_horizon` indica a versión aplicada e só a execución da
valoración amosada. Retírase cos feitos.

Abrilo ou pechalo non consulta nin move o foco. Cambiar de día, volver
renderizar a mesma valoración ou unha actualización pendente ou fallida
conservan o estado aberto e a explicación do par conservado. Cada valoración
aceptada de novo, mesmo idéntica tras actualizar, pecha o despregable, igual
que calquera cambio da ruta amosada; péchase o mesmo elemento, de modo que o
foco no seu título se mantén.

## Límites

Os feitos amosados son os validados na consulta actual. Unha páxina aberta
non detecta unha retirada posterior sen outra consulta; a garda estática
comproba a dispoñibilidade cando serve cada documento.

Volver ás [explicacións](README.md).
