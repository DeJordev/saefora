# Valoración das condicións para o sendeirismo

Sae Fora interpreta predicións con criterios visibles da política `hiking-v1`.
Unha valoración favorable non garante o tempo futuro nin certifica que unha
actividade ou ruta sexa segura. A política valora as condicións meteorolóxicas,
non a seguridade do percorrido.

## Xanelas candidatas e datos utilizados

Unha **xanela candidata** comeza nunha hora UTC en punto, na primeira hora
igual ou posterior ao momento da consulta. Dura entre 1 e 12 horas completas.
As seguintes comezan cada hora mentres o seu final non supere o último instante
con algún valor numérico de predición. Todas reciben unha categoría; só unha
xanela favorable é unha **xanela de actividade**.

Se non hai ningún valor numérico desde o inicio da primeira xanela candidata,
o resultado baleiro leva `no_horizon`. Se hai horizonte, pero remata antes de
que caiba a duración solicitada, leva `horizon_shorter_than_duration`.

Para unha xanela que comeza en `S` e remata en `E`, a política examina en cada
punto de avaliación a temperatura, a velocidade media do vento e a cota de
neve desde `S` ata `E`, incluídos ambos extremos. A precipitación de cada
instante representa a acumulada durante a hora anterior, polo que se examina
desde `S+1 h` ata `E`. A luz diúrna utiliza a saída e a posta do sol da data
UTC de `S`. Avalíase a xanela completa en todos os puntos, sen simular o
avance dunha persoa por unha ruta.

Unha valoración recibe de un a cinco **puntos de avaliación**. Varios puntos
poden compartir o mesmo obxectivo monitorizado de predición: a serie dese
obxectivo lese unha soa vez da mesma execución, pero cada punto conserva a súa
posición, a súa altitude e a súa propia evidencia. Por iso as ausencias, as
condicións limitantes e o aviso de cota de neve identifican o punto orixinal,
e dous puntos co mesmo obxectivo e altitudes distintas poden recibir avisos
diferentes. O límite de cinco conta puntos, non obxectivos distintos.

## Criterios da política `hiking-v1`

Os límites inferiores de cada tramo son inclusivos. As categorías son
`favorable`, `mixed` (mixta) e `unfavorable` (desfavorable).

| Indicador | Favorable | Mixta | Desfavorable |
|---|---|---|---|
| Precipitación da hora anterior (`precipitation`) | < 0,2 mm | ≥ 0,2 e < 2 mm | ≥ 2 mm |
| Vento medio (`wind`) | < 20 km/h | ≥ 20 e < 35 km/h | ≥ 35 km/h |
| Temperatura do aire (`temperature`) | ≥ 5 e < 25 °C | ≥ 0 e < 5 °C, ou ≥ 25 e < 30 °C | < 0 ou ≥ 30 °C |

A velocidade do vento chega en m/s: multiplícase por 3,6 e redondéase a
0,1 km/h antes de comparala cos límites. A dirección pode acompañar unha
condición limitante de vento, pero non cambia a categoría. Non hai datos de
refachos de vento dispoñibles nesta política, polo que non se valoran.

A luz diúrna (`daylight`) é favorable cando `S` é igual ou posterior á saída
do sol e `E` é igual ou anterior á posta. É mixta se non é favorable, pero
`S` non precede a saída menos 30 minutos e `E` non supera a posta máis
30 minutos. Fóra desas marxes é desfavorable. Tamén é desfavorable se a
xanela alcanza a seguinte data UTC.

## Categoría e explicación do resultado

Cada indicador valórase por separado sobre todos os puntos e instantes que lle
corresponden. Unha condición desfavorable coñecida prevalece mesmo se faltan
outros datos. Se non a hai, unha ausencia dun dato obrigatorio deixa o
indicador `incomplete` (incompleto), pois podería cambiar a súa categoría.
Sen esas ausencias, unha condición mixta prevalece sobre unha favorable. Un
indicador incompleto conserva a peor categoría e a observación coñecidas,
cando existen. A categoría da xanela segue a mesma precedencia entre os
catro indicadores: desfavorable, incompleta, mixta e favorable.

A **condición limitante** principal dunha xanela mixta ou desfavorable é unha
observación coa categoría global elixida polo primeiro instante, despois pola
orde precipitación, vento, temperatura e luz diúrna, e finalmente pola orde
dos puntos recibidos. Cada indicador conserva tamén a súa peor observación,
de modo que as condicións empatadas seguen visibles. As xanelas favorables e
incompletas non teñen condición limitante principal. Para a luz diúrna, a
observación sitúase en `S` cando o inicio incumpre o límite aplicable, ou en
`E` nos demais casos; cruzar á seguinte data UTC sitúaa en `E`.

Unha ausencia identifica o indicador, o punto e o instante esperado, ou a
data solar. Conserva a causa coñecida: `source_absent`, `target_error`,
`normalization_rejected`, `unprocessed`, `attempt_failed` ou `not_attempted`.
Se non hai valor nin causa explícita, usa `missing`. Unha ausencia non equivale
a cero nin se converte por si mesma nunha condición desfavorable.

A cota de neve (`snow_level`) é opcional: as súas lecturas e ausencias
mantéñense visibles, pero nunca forma un quinto indicador nin causa unha
valoración incompleta. O aviso `snow_level_near_point` aparece se unha lectura
é estritamente inferior á altitude coñecida dun punto máis 200 m. Identifica
o primeiro punto e instante que cumpren a regra e a cota máis baixa que a
cumpre na xanela. Sen altitude non aparece este aviso, aínda que as lecturas
de neve seguen visibles. O aviso `stale_run` aparece unha soa vez por
resultado cando a execución do modelo ten máis de 36 horas, incluso se non
hai xanelas candidatas. Os avisos son informativos e nunca cambian categorías.

## Códigos do resultado

| Código | Significado |
|---|---|
| `hiking-v1` | Versión dos criterios empregados. |
| `favorable`, `mixed`, `unfavorable`, `incomplete` | Categorías favorable, mixta, desfavorable e incompleta. |
| `precipitation`, `wind`, `temperature`, `daylight` | Os catro indicadores de condición. |
| `snow_level` | Cota de neve opcional; identifica ausencias de neve, non un indicador categorizado. |
| `no_horizon` | Non hai valor numérico desde o primeiro inicio candidato. |
| `horizon_shorter_than_duration` | O horizonte existe, pero non cabe a duración solicitada. |
| `source_absent` | A fonte non devolveu o valor esperado. |
| `target_error` | A fonte devolveu un erro para o punto solicitado. |
| `normalization_rejected` | Un dato da fonte non cumpriu o contrato de normalización. |
| `unprocessed` | O intento rematou antes de normalizar o dato. |
| `attempt_failed` | Ningún intento rexistrado para o punto tivo éxito. |
| `not_attempted` | Ningunha pasada incluíu o punto. |
| `missing` | Falta un valor esperado sen unha causa explícita. |
| `snow_level_near_point` | Cota de neve próxima á altitude dun punto. |
| `stale_run` | Execución do modelo con máis de 36 horas de antigüidade. |

Os códigos describen a interpretación de estimacións dun modelo, non unha
garantía do tempo futuro nin da seguridade dunha ruta.

## Explicación dos criterios na web

A web explica os límites desta política a partir dunha única definición de
presentación ligada á versión, en
`web/app/hikingevaluation/methodology-policy.ts`. Pertence á presentación
compartida do sendeirismo, de modo que o detalle dunha ruta e a consulta dunha
localización poden usala sen importar código nin textos da outra experiencia
nin copiar os seus límites. Esa definición só describe os criterios: non
valora xanelas nin substitúe esta política. A proba
`internal/hiking/windows/methodology_contract_test.go` compara a versión, os
límites numéricos, a conversión e o redondeo do vento e a marxe de luz diúrna
coas constantes do avaliador, e falla se diverxen. Cambiar a versión ou un
límite obriga, polo tanto, a actualizar a explicación no mesmo cambio. Se unha
valoración informa doutra versión, a web mostra o seu identificador sen
atribuírlle os criterios de `hiking-v1`.
