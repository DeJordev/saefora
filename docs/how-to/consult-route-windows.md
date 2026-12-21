# Consultar as xanelas dunha ruta

Esta guía percorre a web pública desde o catálogo ata as condicións de cada
xanela candidata dunha ruta. Non precisa conta. Os enderezos son relativos ao
sitio que esteas a usar; `{id}` e `AAAA-MM-DD` son marcadores que substitúes
polo identificador dunha ruta e por unha data. Os nomes dos controis aparecen
en galego e, entre parénteses, na interface en castelán cando cambian.

Sae Fora valora unha predición, que é unha estimación con incerteza e non unha
observación. Ningunha categoría certifica que a ruta, o seu acceso ou a
actividade sexan seguros.

## 1. Abrir o catálogo

Abre `/rutas/` (`gl`), `/es/rutas/` (`es`), `/en/routes/` (`en`),
`/fr/itineraires/` (`fr`) ou `/de/routen/` (`de`); `/`, `/es/`, `/en/`, `/fr/`
e `/de/` levan a eles. Na interface castelá, cada ruta mostra o seu nome e a súa
descrición revisados en castelán cando existen e, se non, os galegos marcados
como tales. En `en`, `fr` e `de`, cada ruta mostra o seu nome e a súa
descrición en galego marcados con `lang="gl"`. Non hai tradución automática. Unha ruta importada dunha fonte aberta
leva ese rótulo e conserva o nome que lle dá a fonte.

O catálogo carga todas as rutas que cumpren os filtros e móstraas nunha
táboa co nome, a duración prevista, a distancia, o desnivel e a orixe (manual
ou importada). Escribe no buscador «Buscar rutas» para filtrar polo nome ou o
código sen pedir nada ao servidor; preme a cabeceira dunha columna para
ordenar por ela e volve premela para inverter a orde. A táboa amosa 10 rutas
por páxina, ampliables a 25 ou 50, cos botóns de páxina anterior e seguinte e
o texto «Mostrando X–Y de Z». Para limitar a duración, escolle
unha opción en «Duración máxima»: «Calquera duración» («Cualquier duración»)
ou de «Ata 2 h» a «Ata 8 h» («Hasta 2 h» a «Hasta 8 h»). O filtro compara a duración prevista exacta, sen redondear: «Ata
4 h» inclúe unha ruta de 3 h 40 min e exclúe unha de 4 h 10 min.

A páxina pide as rutas en bloques de 100 e encadea os seguintes ata
recibilas todas. Se un bloque posterior falla, as rutas xa recibidas quedan na
táboa, un aviso indícao e «Reintentar» pide de novo o bloque que faltaba.

## 2. Buscar nunha zona co mapa

O mapa carga só ao abrir a páxina e a lista funciona sen el. A páxina avisa de
que a cartografía chega dos servidores do Instituto Geográfico Nacional (IGN),
que reciben o teu enderezo IP e a zona que miras.

Cada ruta cargada na táboa ten un marcador aproximado, situado no centro da
caixa do seu trazado; pode non estar sobre a ruta. Ao premer un marcador, a
táboa salta á páxina desa ruta, destaca a súa fila e desprázase ata ela; se a
busca a ocultaba, a busca bórrase. «Ocultar mapa» («Ocultar mapa») prega o
mapa e a táboa segue igual.

Mover ou achegar o mapa non cambia os resultados. Para filtrar pola zona
visible, preme «Buscar nesta zona» («Buscar en esta zona»): o catálogo volve
cargar as rutas con esa zona e a duración escollida. «Ver toda
Galicia» retira a zona. As regras completas están en
[cartografía das rutas](../explanation/route-cartography.md#bloque-do-mapa-do-catálogo).

## 3. Abrir unha ruta

Segue o nome dunha ruta para abrir `/rutas/{id}/`, `/es/rutas/{id}/`,
`/en/routes/{id}/`, `/fr/itineraires/{id}/` ou `/de/routen/{id}/`. O
detalle comproba en directo que a ruta segue publicada; se non o está, mostra
«Esta ruta non está dispoñible» («Esta ruta no está disponible») sen
explicar o motivo.

Os feitos da ruta son a descrición, a «Duración prevista», a distancia, o
desnivel, a autoría e a «Última revisión do acceso» («Última revisión del
acceso»). Esa data indica a última
revisión rexistrada, non que hoxe se poida acceder.

Unha ruta importada dunha fonte aberta non ten revisión do acceso e pode non ter
descrición. No seu lugar, «Orixe dos datos» («Origen de los datos») indica a
fonte, a autoría, a atribución, a licenza e as datas, e a duración di se é a
indicada pola fonte ou unha estimación. Sae Fora non comprobou o estado nin o
acceso destas rutas: consúltaos na fonte e no lugar.

A valoración usa a duración prevista redondeada á hora superior: 3 h 40 min
valóranse como 4 h. A valoración só cobre rutas de ata 12 h redondeadas. Unha
ruta máis longa segue no catálogo coa súa duración real, pero non recibe
xanelas nin se substitúe por unha máis curta.

## 4. Escoller o día e ler as xanelas

Unha xanela candidata é un posible inicio da ruta na hora indicada, con toda
a duración valorada. As xanelas comezan en horas en punto desde a consulta e
chegan ata onde alcanza a predición dispoñible, non a un número fixo de días.

Os botóns de día ofrecen só os días con xanelas, segundo a data local de
inicio en Europe/Madrid, e comeza no primeiro; o botón escollido marca
`aria-pressed`. Xunto a eles aparece unha soa vez a diferenza con UTC (por
exemplo, `UTC+02:00`). Unha etiqueta no título indica a duración valorada,
por exemplo «Tramos de 4 h (ruta de 3 h 40 min)», e só nomea a duración da
ruta cando o redondeo a cambia. Debaixo, unha liña temporal resume as horas,
as formas e as categorías das xanelas dese día, e unha lista compacta dedica
unha liña a cada xanela. Dous ou máis tramos seguidos sen luz diurna
agrúpanse pregados nunha liña, por exemplo «8 tramos sen luz», tanto na lista
como na liña temporal; «Mostrar» desprégaos e «Ocultar» volve pregalos. Se a
xanela escollida está nun grupo, o grupo aparece aberto. Cada liña indica as horas
de inicio e fin (`10:00–15:00`), «(día seguinte)» se remata despois da
medianoite, a categoría en texto e, se a resposta a trae, a condición limitante
principal. Nun día con cambio de hora, as horas da lista conservan a súa
diferenza con UTC. A categoría é a da evidencia menos favorable, nesta orde:
desfavorable, incompleta, mixta e favorable.

- **Desfavorable**: polo menos unha condición coñecida é desfavorable, aínda
  que falten outros datos.
- **Valoración incompleta**: falta un dato necesario que podería cambiar a
  categoría e ningún valor coñecido é desfavorable; non indica mal tempo.
- **Mixta**: hai todos os datos, ningún é desfavorable e polo menos unha
  condición está nas marxes intermedias.
- **Favorable**: hai todos os datos e ningún sae das marxes favorables.

Se ningunha xanela é favorable, a páxina dío e segue mostrándoas todas.

## 5. Ver as condicións e a metodoloxía

Un único panel de condicións mostra a evidencia da xanela escollida. Ao cargar
un día escóllese a primeira xanela favorable ou, se non hai ningunha, a primeira
do día. Para ver outra, preme a súa liña na lista (rato, tabulador e Intro ou
Espazo) ou a súa barra na liña temporal, onde as frechas, Inicio e Fin
percorren as xanelas. Escoller non fai outra consulta. Sen JavaScript, a lista
e as condicións da xanela inicial seguen lexibles. O panel mostra sempre catro
indicadores nunha grella de dúas por dúas, na orde precipitación, vento,
temperatura e luz diurna, co valor principal destacado, a súa categoría e o
instante e o punto relevantes en forma breve. Cando a xanela non é favorable,
unha frase explica o motivo principal. A categoría cos datos dispoñibles e os
datos non dispoñibles, co seu punto, instante e causa, aparecen só cando
realmente falta algún dato nese indicador. As cotas de neve e os seus avisos
van á parte e non cambian a categoría: sen lecturas, avisos nin ausencias de
neve, ocupan unha soa liña.

«Como valoramos as condicións» («Cómo valoramos las condiciones») indica a
versión da política aplicada, os seus límites e a fonte, MeteoGalicia
(MeteoSIX). Os criterios explícanse en
[valoración das condicións para o sendeirismo](../explanation/hiking-evaluation.md#criterios-da-política-hiking-v1).

Na navegación do catálogo e da ficha, «Metodoloxía» («Metodología») abre exemplos da
valoración dunha xanela e explica que se pode comparar no histórico dunha
estación. A explicación xeral permite cambiar entre galego, castelán, inglés, francés e alemán.
Na mesma navegación, «Fontes e licenzas» («Fuentes y licencias») reúne a
procedencia, os usos e as condicións publicadas para cada conxunto de datos.
«Privacidade e condicións» («Privacidad y condiciones») explica os datos
que recibe a cartografía ao cargar o mapa e os límites do servizo.
«Estado do servizo» («Estado del servicio») comproba por separado a
dispoñibilidade da API e a data de referencia da execución promovida de WRF
1 km no arquivo monitorizado. O aviso de antigüidade aparece cando a
referencia do modelo supera as 36 horas.

As catro páxinas pódense ler sen JavaScript. Usa o selector de idioma da
cabeceira para abrir a mesma explicación en galego, castelán, inglés, francés ou alemán.
En «Estado do servizo», as dúas lecturas quedan pendentes ata que a web
poida consultalas con JavaScript.

## 6. Revisar a predición e actualizala

O bloque «Predición consultada» («Predicción consultada») mostra cando se consultou e, se houbo
execución, o modelo, a malla, o instante de referencia da execución e a súa
antigüidade no momento da consulta. Se a execución é máis antiga do esperado,
un aviso de execución antiga dío. A páxina non se actualiza soa: a hora da
consulta e a antigüidade non avanzan mentres a tes aberta.

Preme «Actualizar predición» («Actualizar predicción») para consultar de novo.
Mentres tanto segue visible a consulta anterior. Unha resposta correcta
substitúe á vez os feitos da ruta e a valoración, polo que nunca se mesturan
dúas publicacións. Se falla, consérvase a consulta anterior coas súas datas e
o botón pasa a «Reintentar». Os detalles están en
[actualización manual](../explanation/route-detail.md#actualización-manual).

## 7. Compartir e volver

A URL recolle o que estás a consultar só cos parámetros documentados:

- `/rutas/?maxDurationMinutes=240` mostra o catálogo con «Ata 4 h»; unha zona
  aplicada engade `bbox`.
- `/rutas/{id}/?date=AAAA-MM-DD` abre a ruta nese día de inicio.

Unha predición cambia co tempo, así que unha data compartida pode deixar de ter
xanelas. Nese caso a páxina dío e mostra o primeiro día dispoñible; se non hai
ningún, explica que non pode mostrar o día pedido. Os parámetros válidos están
en [navegación compartible](../explanation/route-navigation.md#parámetros).

Se abriches a ruta desde o catálogo, Atrás ou «Volver ao catálogo de rutas»
(«Volver al catálogo de rutas») recuperan na mesma lapela as rutas cargadas, a
posición e, se estaba listo, o mapa. Unha recarga, outra lapela ou unha ligazón
compartida empezan de novo desde a primeira páxina e co mapa na súa vista
inicial.

## 8. Usar a web sen mapa

Todo o percorrido anterior funciona sen usar o mapa, e sen JavaScript a ficha
da ruta segue lendo no texto. Se o mapa falla, a páxina dío, a lista ou a ruta seguen dispoñibles e «Reintentar mapa»
volve intentalo cando ti queiras.

A web non usa a xeolocalización do dispositivo. A lembranza para volver ao
catálogo só dura na lapela actual. Ao cargar o mapa, os servidores do IGN
reciben os metadatos normais dunha conexión e a zona mirada; a cartografía
mostra o recoñecemento «© Instituto Geográfico Nacional, CC BY 4.0 scne.es».
Consulta [privacidade e rede](../explanation/route-cartography.md#privacidade-e-rede).

## Consultar observacións históricas

Na ficha da ruta, escolle un punto representativo e a data do rexistro.
Suxírese a estación máis próxima entre as que están a 10 km ou menos e teñen
unha diferenza de altitude de 200 m ou menos. Podes escoller outra estación
que cumpra ambos os límites e ver a súa distancia e diferenza de altitude
antes de consultar. Son observacións da estación que elixas.

Se falta a altitude do punto ou non hai estacións que cumpran ambos os
límites, usa «Escoller unha estación directamente». Para a mesma estación e
data, as dúas entradas abren o mesmo rexistro do arquivo.
Consulta a [guía do histórico](consult-observations.md) para ler o resumo,
as horas e as comparacións.

## Cando non hai xanelas

| Mensaxe ou situación | Que significa | Que podes facer |
|---|---|---|
| Ningunha xanela é favorable | Hai xanelas, pero todas teñen outra categoría. | Revisa as condicións de cada unha. |
| Non hai execución dispoñible ou a predición xa non cobre ningunha hora futura | Non hai predición utilizable. | Actualiza máis tarde. |
| O horizonte non cobre a duración completa | A predición remata antes de que caiba a ruta enteira. | Actualiza máis tarde. |
| A valoración só cobre rutas de ata 12 h | A ruta supera o límite de valoración. | Consulta os feitos da ruta; non hai xanelas. |
| Non foi posible valorar a predición | Fallo temporal. | Preme «Reintentar». |
| Esta ruta non está dispoñible | A ruta non existe ou xa non está publicada. | Volve ao catálogo. |

Os estados técnicos correspondentes descríbense en
[valoración dunha ruta publicada](../explanation/route-evaluation.md#estados-da-valoración).

Volver ás [guías prácticas](README.md).
