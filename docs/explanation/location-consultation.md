# Consulta dunha localización

A consulta dunha localización valora as condicións para o sendeirismo nun
único punto de Galicia, sen asocialo a unha ruta. Publícase nos cinco idiomas
publicados (`/localizacions/`, `/es/localizaciones/`, `/en/locations/`,
`/fr/lieux/` e `/de/orte/`): cada entrada explica
o servizo e a metodoloxía e, con JavaScript, consulta as xanelas de dúas, catro ou seis horas dun punto a
partir das súas coordenadas. Tamén busca lugares polo nome e prepara o punto
do resultado escollido para confirmalo, e ofrece un mapa opcional que marca o
punto confirmado e no que tamén se pode preparar un punto. A
[guía práctica](../how-to/consult-location-windows.md) percorre a consulta.

## Que se valora

O punto é o único punto de avaliación. As xanelas candidatas duran dúas,
catro ou seis horas dentro do horizonte da predición e valóranse coa mesma
política de sendeirismo que as rutas, descrita en
[Valoración do sendeirismo](hiking-evaluation.md): precipitación, vento,
temperatura e luz diúrna, coa condición menos favorable como limitante. Se
falta un dato que podería cambiar a categoría, a valoración queda incompleta.

A consulta é puntual: o punto non se engade ao arquivo meteorolóxico, non
crea un obxectivo de predición monitorizado e non se asocia a quen o consulta.
Só se conservan os datos técnicos da [caché puntual](point-cache-and-privacy.md).

## Límites

- A predición é unha estimación con incerteza, non unha observación. Unha
  categoría favorable non garante o tempo futuro nin certifica que a
  actividade sexa segura nin que o lugar sexa practicable. Tampouco indica
  ningunha ruta nin garante que se poida acceder ao lugar.
- Non se pide nin se obtén a altitude do punto, polo que non se compara a
  cota de neve con ela. Que non haxa aviso de neve non significa que non haxa
  neve.
- A valoración corresponde só ao punto confirmado, non á zona dun nome. A
  predición consúltase no centro da cela de 500 m que o contén, a uns 354 m
  como moito, e cada variable pode vir dunha coordenada efectiva distinta
  que se mostra tal como a dá a fonte
  ([procedencia xeográfica](#procedencia-xeográfica)).

A cabeceira do punto confirmado amosa as coordenadas con catro decimais e,
só se se confirmou desde unha busca por nome, ese nome. O redondeo é só
visual: a procedencia, a ligazón e as peticións conservan o valor completo.

## Busca por nome

`LocationSearch.vue` móntase dentro da consulta, antes do formulario de
coordenadas e como formulario irmán, nunca aniñado: Intro nun deles non envía
o outro. Só unha busca enviada fai un único `POST /api/v1/geographic-name-searches`
ao mesmo orixe, co texto no corpo JSON e nunca na URL; o servidor envía o
texto a CartoCiudad e ao NGBE só os identificadores dos resultados. A páxina explica ese tratamento e atribúe as fontes
antes do envío. `useLocationNameSearch` é o único dono das buscas: un novo
envío, unha edición do texto, un cambio de idioma, a apertura doutra entrada
ou o desmontaxe retiran a autoridade da busca en curso antes de cancelala, de
modo que unha resposta tardía non mostra resultados nin estados.

Os resultados conservan a orde do servidor e os nomes orixinais; non se
seleccionan automaticamente. Escoller un resolve o seu punto representativo
(seguinte sección), pero non consulta o tempo, non escribe a dirección e non
cambia o punto confirmado, a duración, o día, a ligazón nin a copia. Ningún
estado da busca, sexa éxito, lista baleira, incompleta ou fallo, retira nin
substitúe o resultado meteorolóxico mostrado.

## Punto dun nome escollido

Escoller deliberadamente un resultado envía só a súa fonte e o seu
identificador exactos nun `POST /api/v1/geographic-name-resolutions`. O punto
do candidato da busca nunca enche os campos. `useLocationNameResolution` é o
único dono da resolución e `useLocationNamedPoint` coordínaa co formulario de
coordenadas existente: só o éxito vixente escribe as dúas coordenadas á vez e
borra os seus erros; mentres resolve ou tras un fallo, os borradores quedan
como estaban e o foco non se move. A revisión mostra o nome e o concello que
achega a fonte e explica que a predición corresponde a ese punto, non a toda a
zona nomeada. Resolver non comproba Galicia nin consulta o tempo.

O nome é metadato de revisión, nunca autoridade de confirmación. Retírase de
forma síncrona, conservando os borradores, ao escoller outro resultado, ao
editar o texto, enviar outra busca ou reintentala, ao escribir en calquera
coordenada (mesmo o mesmo valor), ao percorrer o historial cara a outra
entrada, ao cambiar de idioma e ao desmontar. Unha confirmación válida dos
campos mostrados revoga a resolución pendente. En todos eses casos a autoridade
cambia antes de cancelar, así que un éxito, fallo ou rexeitamento tardío non
restaura campos, nome, estado, reintento nin foco, aínda que o transporte
ignore a cancelación.

Un identificador inválido ou un resultado xa non dispoñible convidan a
escoller outro ou escribir coordenadas, sen reintento. Os fallos temporais
(fonte non dispoñible, servizo ocupado, rede, prazo ou resposta inesperada,
incluído un punto 0,0) admiten un reintento explícito da mesma elección.
Ningún deles enche un punto adiviñado. Só a confirmación explícita consulta,
coa duración elixida e o comportamento habitual de historial e ligazón; un
punto exterior e un non verificable reciben as súas negativas distintas da
consulta ordinaria. Os nomes non entran na URL, no historial, na copia nin no
almacenamento do navegador, e unha entrada restaurada non reconstrúe ningún
nome.

## Coordenadas e petición

Cada campo admite graos decimais WGS 84: un signo menos opcional, de unha a
tres cifras enteiras e, se se quere, unha coma ou un punto seguido de unha a
quince cifras decimais, como `42,8806` e `-8,5457`. Os espazos dos extremos
ignóranse. Rexéitanse o baleiro, os separadores mesturados ou repetidos, os
expoñentes, o signo `+`, os graos, minutos e segundos e calquera latitude fóra
de [-90, 90] ou lonxitude fóra de [-180, 180]. O rango compróbase sobre as
cifras escritas, polo que `90,000000000000001` queda fóra aínda que redondee a
90. Os campos nunca se intercambian nin se lles corrixe o signo: unha latitude
de -8 cunha lonxitude de 42 envíase tal cal e o servidor rexéitaa por estar
fóra de Galicia. Cada rexeitamento devolve un identificador (`empty`,
`malformed` ou `out_of_range`) e o texto visible pertence á interface.

O estado do formulario ten un único responsable,
`useLocationCoordinateEntry`: os borradores, os erros de cada campo, o aviso
de campos non válidos e o foco. Un envío non válido marca cada campo
rexeitado e enfoca o primeiro; é o único cambio de foco do formulario. Un
envío válido entrega a coordenada á páxina, que é quen consulta. Restaurar o
formulario escribe unha coordenada en decimais simples, ou baleira os dous
campos, e retira todos os erros sen mover o foco. O formulario non fai
peticións, non escribe a dirección nin le o navegador.

A consulta confirmada envía un único `POST /api/v1/location-evaluations` ao
mesmo orixe, con corpo JSON, a duración pedida e ningún parámetro na URL. A
petición admite dúas, catro ou seis horas e, se non se indica outra, usa
dúas; a páxina envía sempre a duración elixida no seu selector, que parte de
dúas. Quen a inicia pode
cancelala; ademais remata aos 10 segundos, o que deixa concluír o límite de 8
segundos do servidor sen cambialo. A cancelación e o
límite prevalecen sobre unha resposta que chegue despois. Non hai reintentos
automáticos, rexistros, telemetría nin almacenamento no navegador.

A páxina ten unha única consulta vixente. Confirmar un punto válido ou
cambiar a duración dun punto xa confirmado, mesmo mentres outra consulta
aínda está en curso, publica de inmediato o punto, a duración e o estado de
carga e retira o resultado anterior. Un cambio de duración consulta sempre o
punto confirmado, nunca as coordenadas sen confirmar dos campos, e antes da
primeira confirmación non envía nada. Elixir a duración xa seleccionada non
inicia outra consulta. Os textos de duración, como o título da lista ou o
aviso de horizonte insuficiente, describen a consulta mostrada. Despois retira a autoridade á consulta
anterior e só entón cancela a súa petición: a cancelación libera recursos,
pero non é a única garantía. Un resultado, rexeitamento ou fallo dunha
consulta substituída, ou dunha páxina xa desmontada, non cambia o punto, o
estado, o reintento nin o foco, mesmo se a súa resposta chega despois.
Ningunha resposta move o foco. Uns campos non válidos nin cancelan nin
substitúen a consulta en curso; un cambio de duración posterior substitúea e
retira o aviso de campos non válidos da liña de estado, aínda que os campos
seguen marcados. O reintento repite o punto e a duración da
consulta vixente.

O mesmo propietario pode tamén restablecer a consulta: retira primeiro a
autoridade á consulta vixente, cancela despois a súa petición e borra o punto
confirmado, o resultado e o reintento, deixando a páxina sen consulta.
Restablecer dúas veces ou sen consulta previa non ten efecto, e restablecer
non inicia ningunha petición, non escribe no historial nin move o foco. Un
resultado, rexeitamento ou fallo que chegue despois non restaura nada; unha
consulta posterior conserva as mesmas garantías.

O propietario tamén distingue o último resultado aceptado: a derradeira
valoración non temporal do punto e da duración vixentes, mesmo sen xanelas.
Unha actualización volve consultar ese punto e esa duración, sempre a partir
dunha copia fixada ao confirmar, e só se admite cando hai unha valoración
aceptada asentada. Mentres está en curso, e despois dun fallo temporal, dun
rexeitamento por ocupación ou elixibilidade non dispoñible ou dun fallo de
transporte, consérvase o resultado aceptado coa súa hora de consulta orixinal;
o reintento mantén ese mesmo resultado. Unha nova valoración aceptada
substitúeo, mesmo baleira, e un rexeitamento definitivo (fóra de Galicia ou
petición non válida) bórrao. Se a primeira consulta falla, non hai resultado
que conservar. Confirmar de novo, mesmo cos mesmos valores, cambiar a
duración, restablecer ou desmontar borran o resultado aceptado antes de
esperar nada, e unha resposta tardía non o restaura. Mentres unha
actualización ou un reintento está en curso non se admite outro. A páxina
ofrece «Actualizar» sobre ese resultado aceptado e preséntao, mentres está en
curso ou tras un fallo temporal, marcado como da consulta anterior.

`tests/location-refresh-transitions.test.ts` comproba coa consulta montada,
cunha petición falsa que ignora a cancelación, que un éxito, rexeitamento ou
fallo tardío dunha actualización substituída por outro punto, por 2→4→2
horas, por Atrás cara a outro punto ou a unha entrada sen punto, ou por
desmontar a páxina, non altera o resultado, os avisos, o día, o enderezo, a
copia nin o foco, e que ningún resultado descartado volve como resultado
anterior. Tamén conta as peticións e as escrituras do enderezo de cada
actualización e comproba que o paso do tempo non inicia ningunha. Un
percorrido temporal en Chromium sobre o resultado estático xerado, con
respostas deterministas e retidas na mesma orixe, en galego e castelán a 1280
e 375 px, repite por teclado a actualización pendente, o éxito con outra
execución, o fallo, o reintento e a substitución baleira, co foco e as horas
de consulta conservadas ou substituídas; sen JavaScript, a páxina só explica
que a consulta o necesita. Esta evidencia non substitúe a aceptación
permanente do navegador nin unha revisión con lector de pantalla.

A resposta só se acepta se corresponde ao punto e á duración pedidos, cunha
hora de consulta válida e un resultado coñecido. Cada xanela debe durar
exactamente a duración pedida, empezar nunha hora en punto, seguir orde
cronolóxica e ter unha categoría coñecida; as mixtas e desfavorables levan unha condición limitante
da mesma categoría e as demais non levan ningunha. Cada xanela debe traer
tamén a súa evidencia coa forma compartida das rutas: os catro indicadores
na súa orde, as súas observacións e ausencias, a neve e os avisos. Como a
localización ten un só punto de avaliación, todo dato con punto debe ser o
punto 1. Este recoñecemento non recalcula categorías, non escolle outra
condición limitante nin enche ausencias. Todo resultado con execución trae
tamén o seu punto: a coordenada normalizada consultada, válida en WGS 84, e
como moito unha coordenada efectiva válida por cada variable coñecida; un
resultado sen execución non trae ningún. Calquera discrepancia
converte toda a resposta nun fallo inesperado, sen amosar ningunha lista
parcial. O fallo temporal da predición distínguese das xanelas e dos
resultados sen xanelas. Os rexeitamentos `invalid_request` (400),
`outside_galicia` (422), `eligibility_unavailable` e `busy` (503)
clasifícanse polo seu código; calquera outra resposta, un corpo ilexible, un
erro de rede, a cancelación e o fin do prazo teñen a súa propia clase, sen
expor o erro orixinal.

## Ligazóns compartibles

Unha ligazón leva a selección no fragmento da URL. O navegador non envía ese
fragmento na petición da páxina nin no `Referer`; despois de montar a consulta,
as coordenadas válidas envíanse no corpo do POST ao mesmo orixe. O idioma
segue no camiño. Por exemplo,
`/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22`.
`locationexperience/navigation-query.ts` recoñece e serializa ese fragmento
como decisións puras, sen ler a URL, consultar nin tocar o historial.
`locationexperience/useLocationLink.ts` abre a ligazón unha vez ao montar a
páxina, nunca ao prerenderizala: consulta un punto recoñecido a través do
único dono da consulta, explica as correccións nunha liña de estado propia sen
mover o foco e repara o fragmento con `history.replaceState`, conservando o
estado do historial, o camiño, a consulta e as entradas alleas. Abrir de
novo ou recargar a ligazón consulta a predición dispoñible entón: non recupera
un resultado meteorolóxico gardado.

O mesmo composable escribe despois a selección confirmada no enderezo, coas
mesmas garantías de estado, camiño, consulta e entradas alleas:

- Cada confirmación válida engade unha entrada con `history.pushState`, sen
  `date` e tamén cando repite o punto actual; substitúe a intención e os
  avisos da ligazón aberta. Editar os campos, enviar campos non válidos ou
  cambiar a duración antes de confirmar non escribe nada.
- Cambiar a duración dun punto confirmado substitúe a entrada con
  `history.replaceState` e consulta unha vez o punto confirmado, nunca os
  borradores. Un `date` escollido expresamente mantense mentres carga e tras
  un fallo; quítase sen petición nova cando a valoración aceptada amosa outro
  día (anunciando que o anterior xa non ten xanelas) ou ningún día.
- Escoller un día substitúe a entrada co seu `date` sen consultar. O primeiro
  día amosado automaticamente, a copia e o reintento non escriben no
  historial.
- Unha actualización non escribe no historial mentres carga nin tras un
  fallo, e conserva o día amosado. Se a valoración aceptada que a substitúe
  xa non ofrece o `date` escrito, escollido ou enlazado, quítase con
  `history.replaceState`, sen petición nova.

Atrás, Adiante e un cambio externo do fragmento abren a entrada alcanzada coma
unha ligazón, sen engadir entradas: descartan borradores, erros, o resultado
anterior, a memoria do día e o aviso dunha copia pendente, restauran
coordenadas, duración e `date`, e consultan unha vez a predición dispoñible
entón. Cada `popstate` é un percorrido, tamén entre dúas entradas co mesmo
enderezo; só se ignora o `hashchange` que acompaña un enderezo xa aberto ou
escrito, ou o que xa non describe o actual. Unha entrada sen punto válido
cancela a consulta en curso e baleira campos, resultado e reintento; usa a súa
duración válida ou 2, e só as correccións amosan aviso e substitúen a entrada.
Sen `date` amósase o primeiro día aínda que o mesmo punto lembrase outro. Os
escoitadores viven entre montar e desmontar a páxina, e unha entrada doutro
camiño pertence á páxina do outro idioma. Ningún deles move o foco.

`tests/location-history.test.ts` comproba coa consulta montada as escrituras e
peticións exactas de A→B→Atrás→Adiante, confirmacións idénticas, cambios de
duración e día, dispoñibilidade renovada, entradas sen punto ou mal formadas e
ambos idiomas. Tamén comproba que un éxito, rexeitamento ou fallo tardío, un
día enlazado pendente ou unha copia pendente non alteran a entrada restaurada,
o enderezo nin o foco. Un percorrido temporal en Chromium sobre o resultado
estático xerado, con respostas deterministas na mesma orixe, en galego e
castelán a 1280 e 375 px, repite os percorridos reais por teclado, as entradas
co mesmo enderezo, o estado do router, a volta á entrada sen punto, as
ligazóns directas e as reparacións. As ligazóns de sección abren outro
documento; ao volver con Atrás, a páxina monta de novo e consulta unha vez a
entrada. Esta evidencia non substitúe a aceptación permanente do navegador nin
unha revisión con lector de pantalla.

- Cada campo xúlgase por separado; un campo repetido, baleiro ou sen valor
  está mal formado. `lat` e `lon` van xuntos e cada un segue
  `^-?\d{1,3}(?:\.\d{1,15})?$` no seu rango, comprobado sobre as cifras
  escritas. Na URL rexéitanse a coma, o `+`, os espazos e os expoñentes.
- Un eixe que falta ou non é válido rexeita o punto (`coordinate_invalid`):
  non se consulta e quítanse `lat`, `lon` e `date`.
- `durationHours` admite 2, 4 ou 6. Sen el usa 2 sen aviso; mal formado usa 2
  e corríxese (`duration_invalid`). Sen punto, unha duración válida pode
  quedar como valor inicial.
- `date` é un día real `AAAA-MM-DD` de inicio en Europe/Madrid. Mal formado
  quítase (`date_invalid`); sen punto válido quítase igualmente
  (`date_without_point`). Un día ben formado queda pendente ata que unha
  avaliación aceptada diga se ten xanelas; quitalo se non as ten é unha
  reparación á parte, que conserva as demais entradas.
- Sen `lat` nin `lon` nin ningún outro campo propio, unha visita normal non
  ten avisos nin reparacións.

Unha reparación escribe primeiro os campos propios na orde `lat`, `lon`,
`durationHours`, `date` e despois as entradas alleas exactamente como
estaban, mesmo repetidas ou sen valor. Os números escríbense co decimal máis
curto que recupera o mesmo valor, cun punto e sen expoñente, e nunca se
redondean á malla da predición. Unha ligazón para compartir leva só os campos
propios: nin a consulta da URL nin as entradas alleas.

Para escribir unha selección confirmada no enderezo, a mesma función pura
substitúe os catro campos propios —tamén os repetidos, baleiros, mal formados
ou codificados con `%`— e conserva despois as entradas alleas tal como
estaban, sen duplicar claves propias. Unha selección sen `date` quítao, como
fai unha confirmación; só un día escollido expresamente se escribe.

## Copiar a consulta

Co punto xa confirmado, «Copiar ligazón» / «Copiar enlace» comparte as súas
coordenadas numéricas, a duración, o idioma actual e só o día candidato que
se está a amosar, incluído o primeiro. Non copia os borradores dos campos,
os días lembrados pero invisibles, a execución nin os resultados. A ligazón
é absoluta, no orixe actual, e non leva a consulta da URL nin os campos
alleos do fragmento. Durante a carga, un fallo ou un resultado sen xanelas
pódese compartir a selección, pero sen data invisible.

Antes do botón, un aviso visible explica que a ligazón contén coordenadas e
que ao abrila se consultarán os datos dispoñibles entón. Só a activación
explícita escribe no portapapeis. O éxito anúnciase nunha liña de estado;
se non hai API, falla ou pasan tres segundos, amósase un campo etiquetado de
só lectura coa ligazón e unha explicación para copiala manualmente. O foco
queda no botón e Tab permite chegar ao campo; non se expón o erro orixinal.

Só un intento de copia conserva autoridade. Cambiar a selección confirmada,
o día amosado ou o idioma, ou desmontar a consulta, retira o seu estado e o
prazo: unha resolución tardía non recupera éxito nin alternativa manual.
Non se reescribe o portapapeis despois dun cambio. Elixir día e copiar non
piden predicións, non cambian o historial nin engaden almacenamento,
telemetría ou peticións externas.

`tests/location-link-transitions.test.ts` comproba a composición montada con
respostas que se resolven mesmo tras cancelar: substitución de punto,
duración 2/4/2, data pendente, fallo/reintento e ausencia aceptada de xanelas.
Un percorrido temporal en Chromium comproba as ligazóns no resultado estático,
en ambos idiomas e a 1280 e 375 px, incluídas recarga, correccións, datos
renovados, copia por teclado e alternativa manual. Esta evidencia non
substitúe a aceptación permanente do navegador nin unha revisión con lector
de pantalla.

## Días candidatos

`LocationCandidateDays.vue` amosa as xanelas da valoración aceptada día a día.
Os botóns de día (`aria-pressed`) listan só as datas de inicio en
Europe/Madrid que teñen xanelas, en orde, e parte da primeira. Agrúpanse
coas funcións compartidas de `hikingevaluation/`: unha xanela que cruza a
medianoite pertence ao día no que empeza e nomea a data de fin, e as dúas
02:00 do cambio de outono distínguense pola súa diferenza respecto a UTC. O
día elixido amosa todas as súas xanelas por separado e en orde cronolóxica,
con todas as categorías; non se filtra por categoría, non se ordena por
valoración nin se fusionan xanelas.

Un encabezado nomea o día amosado, de xeito que unha páxina impresa sen os
botóns de día segue dicindo a que día pertencen as xanelas. Cada fila empeza polas
súas horas, a marca de categoría de `hikingevaluation/CategoryMark.vue`
(icona, texto e forma, como nas rutas) e a condición limitante principal; os
estilos das filas son os compartidos con rutas en `styles/components.css`.

Cambiar de día só cambia a presentación: non envía ningunha petición nin move
o foco, e unha liña de estado anuncia a data e o número de xanelas, xunto cun
aviso se ningunha dese día é favorable. A liña de estado principal conta as
xanelas de toda a valoración e, se ningunha de ningún día é favorable,
dío así; un día sen xanelas favorables segue sendo seleccionable e non se
confunde cunha consulta sen xanelas.

O día pertence ao punto confirmado, comparado pola súa latitude e lonxitude
numéricas, non pola escritura dos campos nin polo punto da predición. Un punto
distinto parte do seu primeiro día, tamén se volve a un anterior mentres as
consultas seguen en curso. Para o mesmo punto, unha nova duración ou unha nova
confirmación conservan o día se segue tendo xanelas; se non, amósase o primeiro
día e anúnciase que o anterior xa non ten xanelas. Editar os campos ou
enviar campos non válidos non cambia o día nin a consulta en curso. Mentres
carga, despois dun fallo ou cando a resposta non ten xanelas non se amosa
ningún día nin ningunha xanela anterior, pero o día do mesmo punto lémbrase:
un reintento ou outra duración con xanelas nese día recupérano sen aviso,
aínda que o enderezo xa non o leve. A elección dun día substitúe a entrada do
historial co seu `date` e non se garda en almacenamento do navegador; unha
ligazón aberta pode traelo e a copia explícita inclúe só o día que se está a
amosar.

O día só se reconcilia co resultado que a consulta vixente acepta. Unha
resposta tardía dun punto ou dunha duración substituídos, mesmo do mesmo punto,
non cambia a data, as opcións, as xanelas, as liñas de estado nin o foco,
aínda que o transporte ignore a cancelación; tampouco unha que chegue despois
de desmontar a páxina. As probas montadas de `web/tests/` cobren estas
transicións con respostas diferidas.

Para abrir as ligazóns, o compoñente admite un día enlazado
opcional e o estado `availability`, que distingue unha valoración aceptada sen
xanelas de que aínda non haxa ningunha aceptada. O día enlazado pertence ao
punto co que chega e espera, mentres carga ou tras un fallo, á primeira
valoración aceptada dese punto: se ten xanelas nese día amósao e, se non,
amosa o primeiro día ou ningún. Ese resultado emítese unha soa vez como
`linked` (`shown` ou `unavailable`), sen liña de estado propia, e o día
enlazado gástase; outro punto ou retiralo descártao, e unha elección da
persoa non se sobrescribe. Cada cambio emite tamén `day`, que distingue unha
elección, o día amosado tras reconciliar cunha valoración aceptada (ningún se
non ten xanelas) e que non hai ningunha aceptada, de modo que un día lembrado
nunca se informa como visible. Sen día enlazado o comportamento é o descrito
arriba. A páxina pásalle o día dunha ligazón aberta e o estado
`availability`: toda valoración recibida salvo un fallo temporal é aceptada,
e unha nova confirmación retira o día enlazado. O percorrido en Chromium co teclado é
evidencia automatizada, non unha revisión manual de accesibilidade nin con
lectores de pantalla.

## Condicións de cada xanela

Cada fila de `LocationCandidateDays.vue` compón despois do seu resumo o mesmo
`CandidateConditions.vue` de `hikingevaluation/` que usan as rutas, sen unha
variante propia da localización: un `<details>` nativo e independente,
pechado ao principio e nomeado co inicio e o fin locais da xanela, coas súas
diferenzas respecto a UTC. Presenta a evidencia que o servidor subministra e
que a petición xa recoñeceu: os catro indicadores na súa orde, a peor
categoría coñecida e a peor observación, cada ausencia coa súa causa, a
condición limitante principal só cando vén na resposta e un bloque de neve
informativo que non cambia a categoría. Non recalcula nin ordena nada, non
converte valores nin enche ausencias.

Abrir ou pechar unha xanela é estado nativo do navegador: non pide nada, non
move o foco nin afecta ás demais. A súa vida é a da fila. Elixir un día
substitúe todas as filas, tamén ao volver a un día xa visto, e unha nova
duración ou unha nova confirmación retiran as xanelas mentres carga; por iso
todas volven pechadas aínda que se repitan os inicios. O selector de día non
se desmonta, así que o día elixido mantense coas regras anteriores. Editar os
campos ou enviar campos non válidos non cambia as filas nin o seu estado.

Unha valoración sen candidatas, un horizonte insuficiente ou un fallo non
deixan ningunha xanela, e a seguinte valoración aceptada, tamén a dun
reintento, empeza con todas pechadas. Unha resposta que chega despois de ser
substituída, con éxito ou con fallo, ou despois de saír da páxina, non cambia
a evidencia, as xanelas abertas, o estado nin o foco. O foco queda no
selector de día ou no botón de reintento despois das súas propias accións, e
non se restaura nin se move por código cando desaparece unha fila.

`tests/location-condition-transitions.test.ts` proba estes cambios con
respostas que se resolven fóra de orde. Un percorrido temporal en Chromium,
en galego e castelán a 1280 e 375 px, comprobou que Intro e Espazo abren e
pechan cada xanela de forma independente, cun foco visible e o seu nome
accesible, sen novas peticións nin desbordamento horizontal. Non é unha
proba permanente nin unha revisión con lector de pantalla. O anel de foco
propio da páxina, separado do control, tapa en parte a liña anterior á
xanela.

## Procedencia xeográfica

`LocationConsultationResult.vue` presenta o resultado aceptado do punto
confirmado: hora de consulta, execución, procedencia, política e días
candidatos, coa copia da ligazón entre o contexto e os días. Non pide
predicións nin escribe no enderezo; `LocationConsultation.vue` conserva a
selección, os campos, as peticións e o historial. Os días seguen montados
entre consultas e cada entrada aberta renóvaos, sen lembrar o día anterior.

A hora de consulta e a execución, co seu modelo, malla, referencia e
antigüidade, seguen en liñas propias. Despois, `LocationProvenance.vue`
amosa a procedencia de todo resultado aceptado que trae punto: unha
valoración con xanelas, un horizonte sen horas futuras ou un horizonte
insuficiente. Distingue o punto escollido, o punto consultado na predición
(o centro da súa cela de 500 m, como moito a uns 354 m) e a coordenada
efectiva de cada variable que a fonte subministra, na súa orde e tal como
vén. Unha variable sen coordenada non aparece e, se non vén ningunha, dío
unha frase. Non calcula distancias nin comproba se unha coordenada axustada
cae fóra de Galicia: amósaa igual e o texto avisa de que pode ocorrer. Tamén
explica que a predición corresponde a esas coordenadas, non a toda a zona nin
exactamente ao punto escollido. Un resultado sen execución, un fallo ou unha
nova consulta en curso non amosan procedencia, e esta non pide nada.

## Política aplicada

Despois da procedencia, `LocationMethodology.vue` nomea a política de
valoración que aplicou o resultado aceptado, sempre que este traia versión:
unha valoración con xanelas, un horizonte sen horas futuras ou un horizonte
insuficiente, aínda que non haxa xanelas. Un resultado sen execución, un
rexeitamento, un fallo ou unha consulta en curso non afirman ningunha política.
A identidade queda visible fóra dun `<details>` nativo, «Como valoramos as
condicións», que comeza pechado en cada resultado novo e que non pide nada,
non anuncia nada nin move o foco ao abrirse.

Se a versión é unha das coñecidas, o despregable amosa os seus límites desde a
definición compartida `hikingevaluation/methodology-policy.ts`, a mesma das
rutas e contrastada co avaliador, nunha táboa con título e cabeceiras dentro
dunha rexión etiquetada e enfocable que se despraza en pantallas estreitas.
Engade a conversión e o redondeo do vento, a referencia UTC da luz diúrna, a
valoración dun único punto durante toda a xanela (a precipitación, desde unha
hora despois do inicio), a orde das categorías, que un dato que falta non é
cero e que os avisos non cambian as categorías. Unha versión descoñecida,
mesmo se só cambian maiúsculas, consérvase como texto literal co aviso de que
os seus criterios non están dispoñibles, sen despregable nin regras doutra
versión. As advertencias universais seguen na prosa visible da páxina.

## Mapa opcional

Despois do resultado, `LocationConsultation.vue` monta `LocationMap.vue` fóra
do formulario de coordenadas, co idioma da entrada, o punto confirmado e o
borrador dos campos cando é unha coordenada válida; nunca un candidato da busca
nin o punto efectivo da predición.
Cada entrada le na súa configuración o mesmo estilo cartográfico do IGN que os
mapas das rutas, `routeMapStyleUrl`, e pásallo á consulta; unha consulta
montada sen estilo non inventa ningún e o mapa falla sen contactar con nada.

O mapa carga só ao abrir a páxina, unha vez hidratada, nun espazo de altura
reservada á dereita da consulta na pantalla ancha, ou debaixo dela nas
estreitas. O seu aviso explica que abrir a páxina, mover ou achegar o mapa
pide a cartografía directamente aos servidores externos do IGN para a zona
vista; escribir, buscar, resolver un nome, confirmar, cambiar a duración ou o
día e percorrer o historial non volven cargar MapLibre nin piden outra cousa. Eses pedidos de estilo, teselas e recursos do mapa,
igual que as ligazóns de atribución, saen sen `Referer` nin cookies do sitio:
o IGN recibe o enderezo IP do navegador e a zona mirada, nunca o fragmento
da ligazón, os nomes buscados nin as coordenadas escritas. Ao cargar centra o punto confirmado cun marcador
ou, sen punto, a vista de Galicia sen marcador. Mentres está listo segue cada
novo punto confirmado, tamén o restaurado polo historial, e unha entrada sen
punto retira o marcador e volve a Galicia, sempre co mesmo mapa. O marcador
identifica o punto consultado, non que sexa admisible, practicable nin
accesible; o texto do punto confirmado segue sendo o equivalente accesible.

Un clic ou toque no mapa listo prepara ese punto nos mesmos campos de latitude
e lonxitude que usan as outras formas de escoller un punto. Prepara pero non
confirma: retira o nome escollido e calquera resolución pendente, mesmo se o
punto coincide, e unha resolución tardía non o substitúe; non valida se
está en Galicia, non pide predicións, non escribe a dirección nin move o foco,
e o resultado do punto confirmado mantense. Só a confirmación explícita
consulta, polo camiño de sempre e cos mesmos rexeitamentos xeográficos e
reintentos. O mapa anuncia a preparación con cortesía, sen interromper.

Mentres o mapa está listo, un marcador distinto, un cadrado oco de bordo
descontinuo, segue o borrador válido dos campos: o punto preparado no mapa, o
dun nome resolto, o escrito a man ou o restaurado polo historial. O borrador
nunca move a cámara nin carga o mapa. Se difire do punto confirmado vense os
dous marcadores; se coincide, só o confirmado; uns campos baleiros,
incompletos ou mal formados retiran só o marcador pendente, sen mostrar erros.
Confirmar xunta os dous nun único marcador confirmado no punto escollido, non
no punto efectivo da predición. A lenda e o texto do mapa explican os dous
marcadores pola súa forma; os campos e o botón de confirmar son a alternativa
completa co teclado.

Arrastrar, xirar a roda, achegar ou usar o teclado no mapa só cambia a vista:
non prepara puntos, non escribe a dirección nin pide buscas, resolucións ou
predicións. Mentres o mapa ten o foco do teclado, un anel arredor de todo o
mapa mostra onde está o foco, xa que o contedor do MapLibre recorta o do
propio lenzo; ao premer ou arrastrar co rato non aparece. Un fallo do mapa mostra o
botón «Reintentar mapa», sen reintento automático nin mover o foco; os campos, o nome e o
resultado consérvanse e a consulta por nome ou coordenadas segue funcionando. A carga, os límites de cada sesión e a
atribución descríbense en [Cartografía das rutas](route-cartography.md) e no
propio compoñente.

## Páxinas estáticas

As dúas entradas prerenderízanse de forma explícita. Sen JavaScript cada unha
mostra no seu idioma o título, a navegación entre Rutas e Localizacións, a
explicación, a metodoloxía e un aviso `<noscript>` de que a consulta necesita
JavaScript; non hai ningún formulario que pareza funcionar sen el. O
formulario de coordenadas só se monta despois da hidratación, no idioma da
entrada. Unha visita sen punto enlazado non pide ningunha predición; unha
ligazón cun punto válido inicia unha única consulta ao montar. Os datos de
hidratación das dúas entradas conservan a consulta e o fragmento iniciais
para que esa apertura funcione tamén sobre o resultado estático xerado.

Cada entrada declara a cabeceira HTML común de `sitechrome/site-head.ts`: título,
descrición traducida, canónica, alternativas nos cinco idiomas publicados
(`gl`, `es`, `en`, `fr`, `de`) e `x-default` e Open
Graph sen imaxe, máis a política de referente `same-origin`. Ao imprimir,
`styles/print.css` retira a busca de lugares, os campos, os botóns, o bloque
de compartir e o mapa, e conserva o punto confirmado, o contexto da consulta,
o día amosado, as xanelas e a súa valoración.

`app/sitechrome/site-pages.ts` recoñece as cinco entradas (`/localizacions/`,
`/es/localizaciones/`, `/en/locations/`, `/fr/lieux/` e `/de/orte/`), con ou
sen barra final e só como segmentos completos, e
`layouts/default.vue` compón arredor da páxina o mesmo armazón do sitio que nas
rutas. Cada entrada enlaza no seu propio idioma: «Seccións», con Rutas cara a
`/rutas/`, ou «Secciones», con Rutas cara a `/es/rutas/`; Localizacións ou
Localizaciones vai marcada con `aria-current="page"`. Os enlaces das
navegacións abren a entrada da outra sección sen copiar coordenadas, duración,
consulta nin fragmento, nin pedir predicións; ningunha experiencia lle pasa
estado á outra.

O menú de idioma da cabeceira mostra o código activo e, ao abrilo, enlaza coa
entrada equivalente dos demais idiomas. Sen JavaScript leva á entrada sen consulta. Despois
da hidratación, ao enfocar, sinalar ou activar a ligazón, le o enderezo actual
e engade a súa consulta e o seu fragmento, así que o punto, a duración e o día
enlazados abren a mesma consulta no idioma elixido.

O formulario de consulta ten os seus textos nos cinco idiomas publicados, coas
mesmas claves e marcadores en todos: etiquetas, erros dos campos,
duracións, estados, rexeitamentos, fallos, categorías, condicións limitantes,
horas, aviso de execución antiga e procedencia xeográfica. O idioma só cambia o texto; a petición, as
horas de Europe/Madrid coa súa diferenza respecto a UTC, as coordenadas e os
identificadores de modelo e malla son os mesmos, e os nomes das fontes non se
traducen.

| Entrada | `lang` | Canónica | Alternativas (`hreflang`) |
|---|---|---|---|
| `/localizacions/` | `gl` | `https://saefora.com/localizacions/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |
| `/es/localizaciones/` | `es` | `https://saefora.com/es/localizaciones/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |
| `/en/locations/` | `en` | `https://saefora.com/en/locations/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |
| `/fr/lieux/` | `fr` | `https://saefora.com/fr/lieux/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |
| `/de/orte/` | `de` | `https://saefora.com/de/orte/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |

Todas emiten `<meta name="referrer" content="same-origin">`, para que as
consultas, que levan coordenadas, non envíen o seu camiño a outros orixes.
`npm --prefix web run verify-static` comproba no resultado xerado e por HTTP
directo os metadatos, os textos explicativos, o armazón exacto do sitio e a
ausencia de controis antes da hidratación nas cinco entradas.
