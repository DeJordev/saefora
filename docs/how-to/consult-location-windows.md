# Consultar as xanelas dun punto

Esta guía consulta as xanelas candidatas de sendeirismo dun punto de Galicia,
escrito como coordenadas, obtido dun nome ou preparado nun mapa, durante
xanelas de dúas, catro ou seis horas.
Non precisa conta. A entrada existe nos cinco idiomas publicados (galego, castelán, inglés, francés e alemán). Podes buscar un
lugar polo nome e escoller un resultado para preparar o seu punto, pero o tempo
só se consulta cando confirmas as coordenadas. Un mapa opcional mostra o punto
confirmado e permite preparar outro tocándoo, sempre pendente de confirmar.

Sae Fora valora unha predición, que é unha estimación con incerteza e non unha
observación. Ningunha categoría certifica que o lugar, o seu acceso ou a
actividade sexan seguros. As regras da consulta están en
[Consulta dunha localización](../explanation/location-consultation.md).

## 1. Abrir a entrada

Abre `/localizacions/` (`gl`), `/es/localizaciones/` (`es`), `/en/locations/` (`en`), `/fr/lieux/` (`fr`) ou `/de/orte/` (`de`). A
páxina explica a valoración e a metodoloxía. O formulario só aparece con
JavaScript; sen el, un aviso indica que a consulta o necesita.

A ligazón «Metodoloxía» («Metodología») na navegación abre a explicación
xeral da valoración e do histórico de estacións. Está dispoñible sen
JavaScript e permite cambiar de idioma sen saír da explicación.
Na mesma navegación, «Fontes e licenzas» («Fuentes y licencias») reúne a
procedencia, os usos e as condicións publicadas para cada conxunto de datos.
«Privacidade e condicións» («Privacidad y condiciones») explica que datos
se envían ao buscar, consultar, cargar o mapa ou compartir unha ligazón.
«Estado do servizo» («Estado del servicio») comproba por separado a
dispoñibilidade da API e a data de referencia da execución promovida de WRF
1 km no arquivo monitorizado. O aviso de antigüidade aparece cando a
referencia do modelo supera as 36 horas.

As catro páxinas pódense ler sen JavaScript. Usa o selector de idioma da
cabeceira para abrir a mesma explicación en galego, castelán, inglés, francés ou alemán.
En «Estado do servizo», as dúas lecturas quedan pendentes ata que a web
poida consultalas con JavaScript.

Antes das coordenadas está «Buscar un lugar polo nome». Mentres escribes non
se envía nada; ao premer «Buscar» ou Intro nese campo, o texto chega a
CartoCiudad a través do servidor de Sae Fora. A lista mostra como moito dez
resultados, na orde da fonte, e pódese escoller un coas frechas e a barra
espaciadora. A chegada dos resultados non move o foco. Se a busca falla,
«Buscar de novo» repítea; se non atopa nada, proba outro nome ou escribe as
coordenadas. Editar o texto, cambiar de idioma ou abrir outra entrada desbota
a busca.

Escoller un resultado envía só a súa fonte e o seu identificador para obter o
punto que a fonte usa para representalo, nunca o punto da lista. Mentres chega,
os campos de coordenadas conservan o que tiñan. Cando chega, enchen os dous
campos e mostra o nome, o concello se a fonte o dá e as coordenadas, e explica
que o tempo será só para ese punto, non para toda a área do nome. Se falla,
os campos non cambian: un fallo temporal ofrece «Obter o punto de novo»; un
resultado non válido ou xa non dispoñible convida a escoller outro ou a
escribir as coordenadas. Ningún destes pasos move o foco nin consulta o tempo.

Escoller outro resultado, editar ou enviar a busca, ou escribir en calquera
campo de coordenadas, aínda co mesmo valor, retira o nome e a obtención
pendente; as coordenadas xa preparadas quedan. Nada disto altera o resultado
meteorolóxico que xa se mostra nin a ligazón: só a confirmación da sección
seguinte consulta o punto, e se está fóra de Galicia ou non se pode comprobar,
recibe a mesma resposta ca calquera coordenada escrita.

## 2. Escribir e confirmar o punto

Escribe a «Latitude» e a «Lonxitude» en graos decimais WGS 84, cunha coma ou
un punto, por exemplo `42,8806` e `-8,5457`. Non se admiten graos, minutos e
segundos, nin se pide a altitude. Mentres escribes non se consulta nada.

Preme «Consultar o punto» ou Intro. Se un campo non é válido, márcase cunha
explicación, o foco vai ao primeiro campo incorrecto e non se fai ningunha
consulta. Os campos nunca se intercambian nin se lles corrixe o signo.

Cando a lectura é válida, a páxina mostra «Punto consultado» coas coordenadas
confirmadas. Se despois editas os campos, ese texto segue indicando o punto
consultado ata que confirmes outro. Unha confirmación válida mentres se obtén o punto dun nome
consulta os campos tal como se ven e descarta esa obtención.

## 3. Elixir a duración

O selector «Duración das xanelas» ofrece 2, 4 ou 6 horas e parte de 2. Pódese
manexar co teclado coma calquera lista despregable. Se o cambias antes de
confirmar un punto, non se consulta nada: a primeira confirmación usa a
duración elixida.

Despois de confirmar un punto, cambiar a duración consulta de novo ese punto
coa nova duración, aínda que haxa nos campos outras coordenadas sen confirmar,
válidas ou non. O resultado anterior desaparece de inmediato e a consulta en
curso, se a houbese, cancélase. Volver elixir a duración que xa está
seleccionada non repite a consulta; para iso están «Actualizar» e
«Reintentar» cando o resultado os admite.

## 4. Ler o resultado

A liña de estado anuncia «Consultando a valoración meteorolóxica do punto» e,
ao rematar, o resultado. Ao confirmar un punto novo desaparece o resultado
anterior antes de consultar.

Cando hai un resultado aceptado, mesmo sen xanelas, aparece «Actualizar». Volve
consultar o punto confirmado coa duración elixida, non o que haxa nos campos
sen confirmar, nin escribe no historial do navegador. Mentres se actualiza, a
liña de estado anuncia «Actualizando a valoración meteorolóxica do punto» e
segue á vista o resultado anterior co aviso «Este é o resultado da consulta
anterior, conservado durante a actualización ou tras un fallo temporal», coa
súa hora de consulta orixinal, a súa execución e o día que se estaba a amosar. Se
a actualización ten éxito, o novo resultado substitúeo coa súa nova hora e
execución, mesmo se xa non ofrece xanelas; o día amosado mantense se segue
tendo xanelas. Se falla temporalmente, o resultado anterior segue marcado
coma tal xunto ao fallo e aparece «Reintentar». Un rexeitamento definitivo
bórrao. Non hai actualizacións periódicas nin automáticas.

Podes confirmar outro punto ou cambiar a duración aínda que a consulta
anterior non rematase: o novo punto ou a nova duración pasan a ser os
consultados, a consulta anterior cancélase e o seu resultado xa non se
mostra, chegue cando chegue. Se os campos novos non son
válidos, a consulta en curso continúa co punto anterior. Editar os campos sen
confirmalos tampouco a cambia.

«Tramos do día» indica a duración consultada, por exemplo «4 h», e amosa
un só día. Xunto aos botóns de data aparece a
diferenza respecto a UTC; debaixo van unha liña temporal coas franxas horarias,
formas e categorías das xanelas e unha lista compacta. Se hai dous ou máis
tramos seguidos sen luz, podes abrir o grupo para velos por separado.
Cada liña indica o inicio e o fin na hora de Galicia e «(día seguinte)» se o fin cae
noutro día. Na noite do cambio de hora de outono a mesma hora aparece dúas
veces; nese día as horas da lista levan a súa diferenza horaria, que as
distingue. A categoría aparece en texto: favorable, mixta, desfavorable ou
valoración incompleta. As mixtas e desfavorables nomean a condición limitante
principal. Se hai algunha xanela favorable, o lector de pantalla anuncia o
total de xanelas de todos os días. Se non hai ningunha favorable, aparece un
aviso e podes consultar igualmente todos os tramos.

Abre «Predición e coordenadas do modelo» para ver a hora e a antigüidade
da execución e as coordenadas que se usaron. Se a predición é antiga, verás
o aviso aínda que o panel estea pechado.

## 5. Elixir o día

Os botóns de día listan só as datas, na hora de Galicia, nas que empeza algunha
xanela, e parte da primeira. Unha xanela que remata despois da medianoite
aparece no día no que empeza. Co tabulador chegas ao botón de cada data.
Preme Intro ou a barra de espazo para escollela. O cambio só filtra o resultado
xa recibido: non se fai outra consulta e o foco segue no botón. Unha liña
de estado anuncia o día, o seu número de xanelas e, se é o caso, que ningunha
dese día é favorable.

Se cambias a duración, reintentas ou volves confirmar o mesmo punto, o día
elixido mantense se o novo resultado ten xanelas nel. Se non as ten, amósase o
primeiro día dispoñible e a liña de estado avisa de que o día anterior xa non
ten xanelas. Mentres a consulta carga, ou se o resultado non ten xanelas, non
se amosa ningún día; cando outra duración volve ter xanelas nese día,
recupérase. Ao confirmar un punto distinto, volve escollerse o primeiro
día. Elixir un día escribe a súa data na dirección substituíndo a entrada
actual do historial, sen consultar de novo. O primeiro día amosado
automaticamente non se escribe. «Copiar ligazón» inclúe o día que se está a
amosar (sección 9).

A hora da consulta aparece por riba das xanelas. Para ver o modelo e a malla,
abre «Predición e coordenadas do modelo». Unha execución
antiga ou parcial conserva as categorías que recibiu e os datos que faltan coa
súa causa, sen completalos con outra execución nin baixar de categoría pola
idade.

## 6. Ver as condicións dunha xanela

Un único panel, nomeado co inicio e o fin da xanela, mostra as condicións da
xanela escollida. Ao amosar un día escóllese a primeira xanela favorable ou, se
non hai ningunha, a primeira do día. Para ver outra, preme a súa liña na lista
co rato, ou co tabulador e Intro ou Espazo, ou a súa barra na liña temporal,
onde as frechas, Inicio e Fin percorren as xanelas. Escoller non consulta nada.
O horario, a categoría e a condición limitante principal seguen sempre na
lista.

No panel aparecen, nunha grella de dúas por dúas, a precipitación, o vento, a temperatura e a luz diúrna coa súa
categoría, os valores e unidades recibidos, o punto e o instante da peor
observación e as horas de saída e posta do sol cando existen. Os datos que
faltan figuran coa súa causa; unha condición desfavorable coñecida mantén a
súa categoría aínda que falten outros datos. Unha xanela favorable ou
incompleta non nomea ningunha condición limitante. A información de neve
amósase á parte e non cambia a categoría; como non se compara coa altitude do
punto, que non haxa aviso de neve non significa que non haxa neve.

Ao cambiar de día, de duración ou de punto confirmado, volve escollerse a
primeira xanela favorable ou a primeira do día, tamén se volves a un día ou
punto anterior. Editar os campos sen confirmalos non cambia a escolla.

## 7. Resultados sen xanelas e fallos

| Mensaxe | Que significa | Actualizar | Reintentar |
|---|---|---|---|
| Aínda non hai predición para este punto | Non hai predición utilizable para o punto | Si | Non |
| A predición só cobre horas que xa pasaron | A execución vixente esgotou o seu horizonte | Si | Non |
| A predición non chega para valorar un tramo completo de 2 horas | Queda menos predición que a duración elixida (2, 4 ou 6 horas) | Si | Non |
| O punto está fóra de Galicia | O límite oficial non cobre o punto | Non | Non |
| O servizo non aceptou a consulta | O servidor rexeitou a petición | Non | Non |
| Non foi posible valorar a predición neste momento | Fallo temporal da predición | Non | Si |
| Non foi posible comprobar se o punto está en Galicia | O límite non se puido consultar | Non | Si |
| O servizo está ocupado neste momento | Hai demasiadas consultas simultáneas | Non | Si |
| Non foi posible conectar, interpretar a resposta ou o servizo tardou demasiado | Erro de rede, resposta inesperada ou máis de 10 segundos | Non | Si |

Se un destes fallos temporais chega ao actualizar, o resultado anterior segue á
vista e marcado como da consulta anterior. Se falla a primeira consulta dun
punto ou dunha duración, non hai resultado anterior que amosar.

«Reintentar» consulta de novo o último punto confirmado coa última duración
elixida, non o que haxa nos campos sen confirmar nin un punto ou unha duración
substituídos. Non hai reintentos automáticos
nin se garda nada no navegador.

Unha vez activados, «Actualizar» e «Reintentar» permanecen visibles para
conservar o foco do teclado. Mentres a súa consulta está en curso, ou se o
resultado xa non os admite, indícanse como non dispoñibles e non inician outra
consulta. Confirmar un punto ou cambiar a duración comeza unha nova consulta,
que só ofrece cada botón se o seu resultado o permite.

## 8. Abrir unha ligazón dunha consulta

Unha ligazón leva o punto, a duración e, se cadra, o día no fragmento da
dirección, despois de `#`, e o idioma no camiño. Por exemplo,
`/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22` ou
`/es/localizaciones/#lat=42.8806&lon=-8.5457`. O fragmento non chega ao
servidor: a páxina leo ao cargar, con JavaScript.

Ao abrila, ou ao recargala, os campos e a duración amosan os da ligazón e a
páxina consulta o punto unha soa vez, sen premer «Consultar o punto». A
consulta usa a predición dispoñible nese momento, que pode ser máis recente
ca a de quen a compartiu. Sen `durationHours` úsanse 2 horas. O día da
ligazón amósase se a valoración ten xanelas nel; mentres carga ou tras un
fallo temporal agarda, e un reintento con éxito pode amosalo. O resultado,
tamén «O punto está fóra de Galicia», é o mesmo que ao confirmar o punto.

Se a ligazón ten algo que non vale, unha liña de estado propia explícao sen
mover o foco e a dirección corríxese no sitio, sen engadir unha entrada ao
historial nin recargar:

- Unhas coordenadas incompletas ou non válidas non se consultan: os campos
  quedan baleiros e quítanse da ligazón xunto co día.
- Unha duración que non sexa 2, 4 ou 6 pasa a ser de 2 horas.
- Un día que non existe, ou que vai sen un punto válido, quítase.
- Un día sen xanelas na valoración recibida quítase e amósase o primeiro día
  dispoñible, ou ningún se non hai xanelas.

O resto da dirección, como a consulta despois de `?` ou outras entradas do
fragmento, queda como estaba. Confirmar outro punto, ou o mesmo, substitúe a
ligazón aberta: o seu día e as súas correccións xa non se aplican. Cada
confirmación válida engade unha entrada ao historial co punto e a duración,
sen día, tamén cando repites o mesmo punto. Cambiar a duración dun punto
confirmado substitúe a entrada actual e consulta de novo; escoller un día
substitúea sen consultar.

«Atrás» e «Adiante» restauran os campos, a duración e o día da entrada
alcanzada, descartan os borradores e o resultado anterior e consultan unha
vez a predición dispoñible entón. Sen día na ligazón, amósase o primeiro con
xanelas; se o día xa non está dispoñible, aplícase a corrección explicada
arriba. Volver a unha entrada sen coordenadas válidas cancela a consulta en
curso e baleira os campos, o resultado e o reintento. A duración pasa a ser a
da entrada se é válida, ou 2 horas. Unha entrada sen erros non amosa aviso de
corrección nin engade outra entrada ao historial.

## 9. Copiar a consulta actual

Despois de confirmar un punto, ou de abrir unha ligazón válida, aparece
«Copiar ligazón» («Copiar enlace» en castelán). O aviso ao seu carón explica
que a ligazón contén as coordenadas e abre unha consulta cos datos dispoñibles
nese momento: non conserva o resultado meteorolóxico que estás a ver.

A ligazón copia o punto confirmado, a duración, o idioma e só o día que se está
a amosar, tamén se é o primeiro día e non o elixiches expresamente. Non copia
os campos editados sen confirmar, o nome escollido nin outras partes da
dirección aberta. Se
non se amosa ningún día, por exemplo mentres carga ou tras un fallo ou un
resultado sen xanelas, copia o punto e a duración sen data. Pódese compartir
esa selección igualmente. Mentres se actualiza, ou tras un fallo ao
actualizar, o día amosado é o do resultado anterior e a ligazón inclúeo.

Chega ao botón co tabulador e actívao con Intro ou Espazo. O estado anuncia
«Ligazón copiada» sen mover o foco. Se o navegador non permite copiar, a copia
falla ou tarda máis de tres segundos, aparece un campo «Ligazón para copiar
manualmente»: chega a el co tabulador e selecciona e copia o texto cos
controis habituais do navegador. O campo é de só lectura; non se anuncia éxito
cando a copia automática falla.

Cambiar o punto confirmado, a duración ou o día retira o estado da copia
anterior. Para copiar a nova selección, preme de novo: unha copia pendente
non se reescribe automaticamente no portapapeis. Copiar non consulta o tempo
nin cambia a dirección ou o historial do navegador.

## 10. Ver e preparar o punto nun mapa

«Mapa do punto» aparece á dereita do formulario en pantallas anchas e
debaixo nas estreitas. «Ocultar o mapa» deixa todo o ancho para o formulario.
«Mostrar o mapa» recupera a vista sen facer outra consulta. O mapa segue
activo aínda que o ocultes. A cartografía descárgase directamente dos
servidores do Instituto Geográfico Nacional
(IGN): ao abrir a páxina, e cada vez que o moves ou achegas, reciben o teu
enderezo IP e a zona que miras. A consulta funciona igual sen el.

O mapa carga só ao abrir a páxina, sen premer nada, e o estado anuncia
«Cargando o mapa.» e despois «Mapa cargado.». O mapa centra o punto confirmado; sen punto confirmado mostra
Galicia. A lenda explica as dúas marcas pola súa forma, non só pola cor: un
círculo cheo sinala o punto confirmado da consulta e un cadrado baleiro con
bordo descontinuo, o punto preparado nos campos e aínda sen confirmar. Ningunha
indica que o punto estea dentro de Galicia, que haxa predición nin que sexa un
lugar seguro ou un acceso.

Preme ou toca o mapa listo para preparar un punto: a súa latitude e lonxitude
pasan aos dous campos de coordenadas, cun punto decimal e ata quince decimais,
e o estado anuncia «Punto preparado nos campos de coordenadas. Confírmao para
consultar o tempo.» sen mover o foco. Preparar non confirma, non comproba se
está en Galicia, non consulta o tempo nin cambia a dirección, o historial ou a
ligazón para compartir: o resultado e a marca do punto confirmado seguen como
estaban. Se había un nome escollido ou o seu punto aínda estaba chegando, o
nome retírase e a súa resposta xa non cambia os campos. Arrastrar, desprazar,
achegar cos botóns, a roda ou dous dedos e o dobre toque ou dobre clic só
cambian a vista. Un toque só prepara o punto ao pasar medio segundo sen outro
toque, para distinguilo dun dobre toque.

A marca preparada segue os campos sempre que conteñen coordenadas válidas,
cheguen do mapa, dun nome, da escritura ou do historial, e nunca move a vista
nin activa o mapa. Uns campos incompletos ou incorrectos só retiran esa marca,
sen mostrar erros ata que confirmes. Se o punto preparado coincide co
confirmado, só se ve a marca do confirmado. Revisa ou edita os campos e preme
«Consultar o punto»: a confirmación segue o paso 2, e só entón se valida o
punto e o mapa centra a marca confirmada e retira o aviso de preparación.
Co teclado, os campos e ese botón
fan todo o que fai o mapa.

Mentres está visible, confirmar outro punto ou volver no historial a outro move
a marca e centra o mapa; unha entrada sen punto retira a marca e volve a
Galicia. Cambiar a duración ou o día, actualizar ou confirmar de novo o mesmo
punto conservan a vista que axustaches. Mover ou achegar o mapa non cambia o
punto nin consulta o tempo.

Se o mapa non carga en 15 segundos ou falla, desaparece, o estado explica que
a consulta segue dispoñible e aparece o botón «Reintentar mapa», sen mover o
foco. Non se reintenta só; o reintento usa o último punto confirmado e o punto preparado
que haxa nos campos. Os campos, o nome e o resultado non cambian co fallo, e
podes seguir confirmando coordenadas sen mapa. Un mapa fallado ou substituído
xa non prepara puntos. Volver abrir a páxina ou cambiar de idioma carga un
mapa novo.

## Consultar observacións históricas

Tras confirmar o punto, «Observacións históricas» dá acceso ao selector do
arquivo. A consulta dunha localización non dispón da altitude do punto, así
que podes escoller a estación e a data directamente. O arquivo consulta o
rexistro da estación e da data, e a ligazón non inclúe as coordenadas do punto.
Consulta a [guía do histórico](consult-observations.md) para ler o resumo,
as horas e as comparacións.

## 11. Privacidade, fontes e límites

- Na petición de valoración, as coordenadas envíanse ao servidor de Sae Fora
  no corpo da petición. O servidor pide a predición para o centro da cela de
  500 m que contén o punto. Sae Fora non rexistra a coordenada, non crea un
  obxectivo monitorizado nin inclúe a consulta no arquivo meteorolóxico. Só queda
  a caché técnica descrita en
  [Caché puntual](../explanation/point-cache-and-privacy.md), sen un prazo
  fixo de conservación.
- O texto dunha busca chega a CartoCiudad a través do servidor. Ao NGBE só
  chegan os identificadores dos resultados. O rexistro dunha busca completada
  inclúe o estado, os contadores agregados e a duración, sen o texto nin os
  resultados individuais.
- As ligazóns levan as coordenadas no fragmento, que non chega ao servidor.
  As páxinas non envían a dirección a servizos externos como `Referer`. Quen
  reciba a ligazón ve as coordenadas.
- O mapa carga ao abrir a páxina. Os servidores do IGN
  reciben o teu enderezo IP e a zona que miras.
- Nada disto impide que cada provedor trate tecnicamente as súas peticións, e
  Sae Fora non garante a súa conservación nin a súa dispoñibilidade.
- A predición procede do modelo WRF de MeteoGalicia (MeteoSIX). A busca mostra a atribución ligada
  de CartoCiudad (CC BY 4.0, scne.es) e do NGBE Continua (CC BY 4.0, ign.es),
  e o mapa a da cartografía do IGN (CC BY 4.0, scne.es).
- A valoración corresponde a un único punto, non á zona dun nome nin a unha
  ruta. O punto consultado na predición está, como moito, a uns 354 m do
  confirmado, e cada variable pode vir dunha coordenada efectiva distinta. Non se usa
  a altitude. Ningunha categoría garante o tempo nin a seguridade.
- A busca e a consulta precisan JavaScript. Sen el, a páxina mantén a
  explicación, a navegación e a metodoloxía cun aviso. O almacenamento local
  (`localStorage`) só garda a preferencia visual de tema se a escolles manualmente.

O detalle de cada regra está en
[Consulta dunha localización](../explanation/location-consultation.md) e na
[Busca por nome xeográfico](../explanation/geographic-name-search.md).
