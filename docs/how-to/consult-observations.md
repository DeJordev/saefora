# Consultar observacións históricas

Os enderezos son relativos ao sitio que esteas a usar. Abre `/observacions/`
en galego ou `/es/observaciones/` en castelán. Escolle unha estación e a data
do rexistro en UTC e preme «Consultar». O arquivo mostra o que rexistrou esa
estación. As observacións son independentes da predición e da valoración das
xanelas de sendeirismo.

## Desde unha ruta ou localización

- Na ficha da ruta, escolle un punto representativo. Se o punto ten cota, a
  ficha suxire a estación máis próxima entre as que están a 10 km ou menos
  e teñen unha diferenza de altitude de 200 m ou menos. Podes escoller outra
  que cumpra ambos os límites. A ficha mostra a distancia e a diferenza de
  altitude respecto ao punto.
- Desde unha localización confirmada, abre o selector directo. A consulta
  dunha localización carece de cota. O selector tamén está dispoñible na
  ficha da ruta se falta a cota ou non hai estacións elixibles.

Para a mesma estación e data, as tres entradas abren o mesmo rexistro.
A ligazón do histórico leva o identificador da estación e a data.

## Ler o resumo e o detalle horario

O resumo presenta a temperatura mínima e máxima, a precipitación acumulada
e a racha máxima cando hai medidas dispoñibles. Un cero é unha medida e
«Sen medida» sinala un oco. A calidade indica se o valor é orixinal válido ou
interpolado. En «Cobertura do arquivo» podes ver o primeiro e o último día
con valor e cantos días teñen medida por magnitude, con posibles ocos entre
esas datas. O resumo identifica a fonte MeteoGalicia e liga a súa licenza.

O detalle horario cárgase ao abrir un día arquivado, amosa primeiro unha
gráfica por magnitude (diferenciando medidas orixinais válidas e valores
interpolados, sen unir os ocos sen medida) e presenta na táboa os instantes
na hora de Galicia co seu desfase UTC. O día do arquivo abrangue as lecturas
etiquetadas de 01:00 UTC a 00:00 UTC do día seguinte, ambas incluídas.
Se faltan as medidas diarias, o arquivo só amosa as horas que xa gardara.
As comparacións poden estar dispoñibles aínda que o día consultado estea
baleiro. Se falla a carga das horas, podes reintentar mantendo o resumo.
Nunha pantalla estreita, cada táboa desprázase dentro do seu propio
recadro e a calidade de cada lectura aparece baixo o seu valor.
Un día arquivado sen rexistros, unha estación ou data inválida e un fallo
do arquivo teñen avisos distintos.

## Comparar outros anos

A comparación mostra a mesma data de calendario cando existe e unha xanela
estacional de 15 días antes e despois. O 29 de febreiro só ten equivalente
exacto nos anos bisestos. Nos demais, a xanela estacional céntrase no
28 de febreiro. A xanela pode cruzar de ano e a referencia exclúe o ano
consultado.

Cada magnitude conta os seus días con medidas orixinais válidas e calcula
unha mediana por xanela anual. Cando hai datos numéricos, unha gráfica acompaña
a táboa coa serie anual, a banda de contexto estacional de ±15 días e a mediana
de referencia. Se contribúen polo menos tres anos, móstrase a
mediana desas medianas. Con menos anos quedan visibles as filas individuais.
As comparativas describen os datos da estación consultada.

Consulta a [referencia da API de observacións](../reference/http-api.md#observacións-históricas)
para ver os estados e os límites de cada lectura.
