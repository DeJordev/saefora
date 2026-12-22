# Consultar as xanelas dun punto

[English](../en/how-to/consult-location-windows.md)

Esta guía explica como consultar xanelas de 2, 4 ou 6 horas para calquera punto de Galicia (escrito por coordenadas, obtido dun nome ou preparado no mapa), sen conta. Dispoñible nos cinco idiomas publicados (`gl`, `es`, `en`, `fr`, `de`).

Sae Fora valora unha predición (estimación con incerteza, non unha observación) e nunca certifica seguridade nin acceso. As regras completas están en [Consulta dunha localización](../explanation/location-consultation.md).

## 1. Abrir a entrada e buscar por nome

Abre `/localizacions/` (`gl`), `/es/localizaciones/` (`es`), `/en/locations/` (`en`), `/fr/lieux/` (`fr`) ou `/de/orte/` (`de`). O formulario require JavaScript; as catro páxinas informativas (Metodoloxía, Fontes e licenzas, Privacidade e condicións, Estado do servizo) lense tamén sen JavaScript nos cinco idiomas.

En «Buscar un lugar polo nome» non se envía nada mentres escribes. Ao premer «Buscar» ou Intro, o texto chega a CartoCiudad a través do servidor e devolve ata 10 candidatos (poboacións ou NGBE). Escoller un resolve o seu punto representativo e enche os dous campos de coordenadas **sen consultar o tempo nin validar Galicia**. Editar os campos ou lanzar outra busca retira o nome escollido.

## 2. Escribir coordenadas e confirmar

Escribe «Latitude» e «Lonxitude» en graos decimais WGS 84 (coma ou punto, p. ex. `42,8806` e `-8,5457`; sen graos/minutos/segundos nin altitude). Preme «Consultar o punto» ou Intro. Os campos non se intercambian nin se lles cambia o signo.

## 3. Elixir a duración e ler o resultado

«Duración das xanelas» ofrece 2, 4 ou 6 horas (empeza en 2). Antes de confirmar non lanza peticións; tras confirmar, cambiar a duración volve consultar o punto confirmado cancelando a petición previa.

«Tramos do día» mostra un día cada vez en hora de Galicia (desfase UTC visible xunto aos botóns; en noites con cambio de hora aparece en cada fila). Dous ou máis tramos seguidos sen luz diúrna van pregados. Preme calquera fila ou barra da liña temporal para ver os catro indicadores (`2 × 2`) sen novas peticións. A neve vai á parte e sen aviso porque non se pide altitude.

Co resultado aceptado aparece **«Actualizar»** (mantén o resultado anterior marcado mentres carga ou se hai fallo temporal).

## 4. Resultados sen xanelas e fallos

| Mensaxe | Significado | Actualizar | Reintentar |
|---|---|---|---|
| Aínda non hai predición para este punto | Non hai predición utilizable. | Si | Non |
| A predición só cobre horas que xa pasaron | Esgotouse o horizonte. | Si | Non |
| A predición non chega para valorar un tramo completo | Queda menos horizonte cá duración elixida. | Si | Non |
| O punto está fóra de Galicia | Fóra do límite oficial. | Non | Non |
| O servizo non aceptou a consulta | Petición rexeitada. | Non | Non |
| Non foi posible valorar a predición neste momento | Fallo temporal da predición. | Non | Si |
| Non foi posible comprobar se o punto está en Galicia | Non se puido consultar o límite. | Non | Si |
| O servizo está ocupado neste momento | Demasiadas consultas simultáneas. | Non | Si |
| Non foi posible conectar, interpretar a resposta ou tardou demasiado | Rede, resposta inesperada ou > 10 s. | Non | Si |

Non hai reintentos automáticos nin almacenamento no navegador (salvo a preferencia visual de tema en `localStorage` se a cambias manualmente).

## 5. Compartir e abrir ligazóns

A selección vai no fragmento da URL (tras `#`, nunca enviada ao servidor), p. ex. `/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22`. Abrir ou recargar unha ligazón consulta a predición dispoñible nese momento. Confirmar engade entrada ao historial (`pushState`); cambiar duración ou día substitúea (`replaceState`). Os valores inválidos corríxense no sitio con aviso.

«Copiar ligazón» copia coordenadas, duración, idioma e día visible (nunca borradores nin resultados). Se o portapapeis falla ou tarda máis de 3 s, mostra un campo de só lectura para copiar a man.

## 6. Preparar o punto no mapa

«Mapa do punto» carga ao abrir a páxina usando a cartografía do IGN (recibe IP e zona mirada). A lenda distingue por forma o círculo cheo (punto confirmado) do cadrado oco descontinuo (borrador nos campos). Premer ou tocar o mapa (un toque tras 0,5 s para distinguilo do dobre toque) prepara as coordenadas nos campos sen confirmar, sen validar Galicia e sen mover o foco. «Ocultar o mapa» e «Reintentar mapa» funcionan sen afectar á consulta por texto ou coordenadas.

## 7. Observacións históricas e privacidade

Tras confirmar, «Observacións históricas» abre o selector directo sen enviar as coordenadas do punto ([guía do histórico](consult-observations.md)).

- As coordenadas exactas nunca se gardan na base nin nos rexistros: só se usa a caché técnica por cela de 500 m ([Caché puntual](../explanation/point-cache-and-privacy.md)).
- O texto de busca vai a CartoCiudad polo servidor; ao NGBE só van IDs. O log agregado non garda texto nin resultados.
- Atribucións: MeteoGalicia (MeteoSIX), CartoCiudad (CC BY 4.0, scne.es), NGBE Continua (CC BY 4.0, ign.es) e cartografía IGN (CC BY 4.0, scne.es).

Máis detalles en [Consulta dunha localización](../explanation/location-consultation.md) e [Busca por nome xeográfico](../explanation/geographic-name-search.md).
