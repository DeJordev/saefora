# Consultar as xanelas dunha ruta

[English](../en/how-to/consult-route-windows.md)

Esta guía percorre a web desde o catálogo ata as condicións de cada xanela dunha ruta. Non fai falta conta. Os enderezos son relativos ao sitio; `{id}` é o identificador da ruta e `AAAA-MM-DD` unha data.

Sae Fora valora unha predición (estimación con incerteza, non unha observación). Ningunha categoría certifica que a ruta, o acceso ou a actividade sexan seguros.

## 1. Abrir o catálogo

Abre `/rutas/` (`gl`), `/es/rutas/` (`es`), `/en/routes/` (`en`), `/fr/itineraires/` (`fr`) ou `/de/routen/` (`de`); `/`, `/es/`, `/en/`, `/fr/` e `/de/` levan alí. En castelán vense o nome e descrición revisados en castelán se existen (se non, os galegos marcados como tales). En `en`, `fr` e `de`, nome e descrición móstranse en galego (`lang="gl"`), sen tradución automática. As rutas importadas dunha fonte aberta levan ese rótulo. As etapas dun Camiño móstranse cun nome lexible e indican a que Camiño pertencen; a ficha conserva o nome orixinal da fonte.

O catálogo carga todas as rutas filtradas nunha táboa (nome, duración prevista, distancia, desnivel e orixe). Escribe en «Buscar rutas» para filtrar polo nome, Camiño ou código sen pedir nada ao servidor; preme unha cabeceira para ordenar e volve premela para inverter. Amosa 10 filas por páxina (ampliable a 25 ou 50) e botóns de paxinación. En «Duración máxima» elixe «Calquera duración» ou de «Ata 2 h» a «Ata 8 h» (compárase a duración exacta sen redondear).

As rutas pídense en bloques de 100 ata traelas todas. Se falla un bloque posterior, as xa recibidas quedan visibles cun aviso e botón «Reintentar».

## 2. Filtrar cun mapa

O mapa carga ao abrir a páxina e a táboa funciona sen el. A cartografía chega do Instituto Geográfico Nacional (IGN), que recibe o teu IP e a zona mirada.

Cada ruta cargada ten un marcador aproximado no centro da caixa do seu trazado (pode non caer sobre a pista). Premelo leva a táboa á páxina desa ruta, destaca a fila e limpa a busca se a ocultaba. «Ocultar mapa» prégao sen cambiar a táboa.

Mover ou achegar o mapa non recarga nada. Preme «Buscar nesta zona» para filtrar pola área visible e «Ver toda Galicia» para quitar o filtro. As regras completas están en [cartografía das rutas](../explanation/route-cartography.md#bloque-do-mapa-do-catálogo).

## 3. Abrir unha ruta

Preme o nome para abrir `/rutas/{id}/`, `/es/rutas/{id}/`, `/en/routes/{id}/`, `/fr/itineraires/{id}/` ou `/de/routen/{id}/`. O detalle comproba en directo que segue publicada; se non, mostra «Esta ruta non está dispoñible» sen indicar o motivo.

As rutas manuais amosan descrición, duración prevista, distancia, desnivel, autoría e «Última revisión do acceso» (esa data non garante que hoxe estea aberta). As rutas de fontes abertas amosan no seu lugar «Orixe dos datos» (fonte, autoría, atribución, licenza, datas e se a duración é indicada pola fonte ou estimada): Sae Fora non comprobou o seu estado nin acceso.

A valoración redondea a duración á hora superior (`3 h 40 min` → `4 h`) e cobre rutas de ata `12 h` redondeadas. As máis longas seguen no catálogo coa súa duración real, pero sen xanelas.

## 4. Escoller o día e ler as xanelas

Unha xanela candidata é un inicio posible na hora en punto con toda a duración valorada, dentro do horizonte dispoñible da predición.

Os botóns de día (`aria-pressed`) listan só os días con xanelas en `Europe/Madrid` (cunha única mención da diferenza UTC). O título indica a duración valorada (e a real se o redondeo a cambia). Dous ou máis tramos seguidos sen luz diúrna van pregados nun bloque (p. ex. «8 tramos sen luz»); «Mostrar» e «Ocultar» ábreno ou prégano. Cada fila mostra horas (`10:00–15:00`, máis «(día seguinte)» se cruza a medianoite), categoría e condición limitante principal. Nos días con cambio de hora consérvase a diferenza UTC por fila.

- **Desfavorable:** polo menos unha condición coñecida é desfavorable, mesmo se faltan outros datos.
- **Valoración incompleta:** falta un dato necesario que podería cambiar a categoría e nada coñecido é desfavorable (non significa mal tempo).
- **Mixta:** todos os datos presentes, ningún desfavorable e polo menos un no tramo intermedio.
- **Favorable:** todos os datos presentes e dentro das marxes favorables.

Se ningunha xanela é favorable, a páxina avísao e móstraas todas igualmente.

## 5. Ver as condicións e a metodoloxía

Ao abrir un día seleciónase a primeira xanela favorable (ou a primeira do día). Preme calquera fila ou barra da liña temporal (rato, Tab + Intro/Espazo, frechas, Inicio/Fin) para ver os catro indicadores (precipitación, vento, temperatura e luz diúrna) en grella `2 × 2`, sen facer novas peticións. Sen JavaScript, a lista e as condicións iniciais seguen lexibles. As ausencias móstranse só cando falta algún dato; as cotas de neve van á parte e non cambian a categoría.

«Como valoramos as condicións» indica a política aplicada, os seus límites e MeteoGalicia (MeteoSIX); consulta os [criterios de `hiking-v1`](../explanation/hiking-evaluation.md#criterios-da-política-hiking-v1). Na cabeceira/pé tes «Metodoloxía», «Fontes e licenzas», «Privacidade e condicións» e «Estado do servizo» (que comproba por separado a API e a antigüidade da execución promovida, marcando aviso tras 36 h), todas lexibles sen JavaScript nos cinco idiomas.

## 6. Actualizar a predición

«Predición consultada» mostra cando se consultou, modelo, malla, referencia e antigüidade (non avanza soa mentres tes a páxina aberta). Preme «Actualizar predición» para consultar de novo: mentres carga mantense a consulta anterior. Se ten éxito substitúe feitos e valoración á vez; se falla mantén a anterior e o botón pasa a «Reintentar». Consulta [actualización manual](../explanation/route-detail.md#actualización-manual).

## 7. Compartir e volver

- `/rutas/?maxDurationMinutes=240` (máis `bbox` se hai área aplicada).
- `/rutas/{id}/?date=AAAA-MM-DD` (se ese día xa non ten xanelas, ábrese o primeiro dispoñible cun aviso).

Consulta os [parámetros compartibles](../explanation/route-navigation.md#parámetros). Se chegaches desde o catálogo, Atrás ou «Volver ao catálogo de rutas» recuperan na mesma lapela a lista cargada, a posición e o mapa listo; recargar ou abrir noutra lapela empeza de cero.

## 8. Sen mapa, privacidade e observacións

Todo funciona sen mapa (e a ficha lese tamén sen JavaScript). Non hai xeolocalización do dispositivo. Ao cargar o mapa, o IGN recibe IP e zona mirada e móstrase «© Instituto Geográfico Nacional, CC BY 4.0 scne.es» ([privacidade e rede](../explanation/route-cartography.md#privacidade-e-rede)).

Na ficha podes abrir o histórico dun punto representativo: suxírese a estación máis próxima a `≤ 10 km` e `≤ 200 m` de diferenza de altitude (ou «Escoller unha estación directamente» se falta cota ou non hai estacións elixibles). Consulta a [guía do histórico](consult-observations.md).

## Cando non hai xanelas

| Mensaxe ou situación | Que significa | Que podes facer |
|---|---|---|
| Ningunha xanela é favorable | Hai xanelas, todas doutra categoría. | Revisa cada unha. |
| Non hai execución dispoñible ou xa non cobre horas futuras | Non hai predición utilizable. | Actualiza máis tarde. |
| O horizonte non cobre a duración completa | A predición remata antes de caber a ruta enteira. | Actualiza máis tarde. |
| A valoración só cobre rutas de ata 12 h | A ruta supera o límite valorado. | Consulta os feitos da ruta. |
| Non foi posible valorar a predición | Fallo temporal. | Preme «Reintentar». |
| Esta ruta non está dispoñible | Non existe ou xa non está publicada. | Volve ao catálogo. |

Consulta os [estados técnicos](../explanation/route-evaluation.md#estados-da-valoración).

Volver ás [guías prácticas](README.md).
