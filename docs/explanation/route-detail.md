# Detalle dunha ruta

[English](../en/explanation/route-detail.md)

As páxinas `/rutas/{id}/`, `/es/rutas/{id}/`, `/en/routes/{id}/`, `/fr/itineraires/{id}/` e `/de/routen/{id}/` montan `RouteDetailPage.vue`: len a publicación estática, configuran a cabeceira e amosan `RouteDetail.vue` cos feitos da revisión publicada e a valoración meteorolóxica en directo.

## Identidade desde a URL

O identificador sae sempre da URL do navegador, nunca do HTML servido. Así unha mesma carcasa xenérica serve calquera ruta cando aínda non hai artefacto estático: o navegador pide os datos á API ao abrir. A carcasa xérase cun ID marcador sen publicación e sen gardar ese camiño na carga útil (para que o enrutador de Nuxt non reescriba a URL pedida). Só se admiten UUID en minúsculas; calquera outro formato amosa ruta non dispoñible sen facer peticións.

## Publicación estática

Ao xerar as páxinas de ruta, `SAEFORA_ROUTE_DETAIL_INPUT` sinala un directorio con `{id}.json` (`route` e `publicationToken`). Se existe e é válido, o HTML e a carga útil levan os feitos sen JavaScript; se non existe, emítese a carcasa. Un ficheiro inválido fai fallar a xeración. Sen esa variable (como no build xeral), ningunha páxina leva datos de rutas. O navegador nunca accede a ese directorio.

## Feitos segundo a orixe

`RouteFacts.vue` presenta as dúas orixes. Unha ruta `manual` amosa descrición, última revisión do acceso e atribución editorial. Unha ruta `synced` amosa «Orixe dos datos»: fonte co enlace ao rexistro, autoría, atribución, licenza, data de actualización (ou só a extracción se é o único dato), modelo de elevacións e se a duración é da fonte ou estimada. O título usa o nome de presentación, no idioma da fonte (`lang=""` se non se determinou); se difire do orixinal, este aparece como «Nome na fonte». As etapas indican o Camiño do seu conxunto de datos, sen deducir outros que compartan o tramo. A descrición só sae se existe. Sempre avisa de que Sae Fora non comprobou estado nin acceso (e cando procede, que vén da comunidade OSM ou é un trazado turístico). Rexeítase calquera enlace que non sexa `https`.

Cando a fonte non indica duración, estímase coa regra **DIN 33466**: tempo horizontal (distancia a 4 km/h) e vertical (ascenso a 300 m/h + descenso a 500 m/h), sumando o maior máis a metade do menor e redondeando ao minuto superior. Ascenso e descenso calcúlanse sobre o trazado con mostras IGN MDT25 (máx. 25 m, interpolación bilinear, acumulando cambios ≥ 5 m). Despois esa duración redondéase á hora superior para valorar o tempo.

## Territorio

Unha ruta asignada amosa os seus concellos, o principal primeiro, e as súas provincias cos topónimos oficiais, sen traducir. Sen asignación, a ficha omite o dato. A [reconciliación](../reference/cli.md) completa as asignacións que falten.

## Metadatos

Título, canónica e alternativas `hreflang` só se emiten cunha publicación validada (estática ou chegada da API). A carcasa compartida só leva título xenérico e idioma da interface. A canónica usa unicamente o UUID, sen query string.

O título une nome, tipo, concello principal (se o hai) e distancia; o tipo é a etapa do Camiño ou, se non a hai, «Ruta de sendeirismo». A descrición engade desnivel, duración prevista e o concello principal coa súa provincia. Nunca inclúen a predición, que quedaría conxelada na páxina.

As migas de pan (Rutas › provincia › ruta) están en todos os estados; a provincia e o nome só aparecen cando hai unha ruta en pantalla. A provincia é a do concello principal e aínda non enlaza, porque non ten páxina propia; sen territorio asignado, omítese. `detail-page.ts` constrúeas unha soa vez para a páxina e para os datos `BreadcrumbList`, así que os dous coinciden.

## Valoración en directo

A valoración nunca vai na publicación estática: só chega en directo desde `getRouteEvaluation`. `route-evaluation.ts` valida publicación e valoración por separado: se falla a publicación descártase todo; se só falla un campo da valoración, mantéñense os feitos cun erro reintentable (sen listas parciais nin categorías alteradas).

Os estados sen execución, fallo temporal e duración non admitida non poden traer `candidates` (nin sequera baleiro). Acéptanse calquera `policyVersion` non baleira (sen inventar regras para versións descoñecidas), `consultedAt` en UTC, `referenceTime` UTC, `runAgeSeconds` finita e non negativa e avisos `stale_run`. `forecast-context.ts` formata datas en `Europe/Madrid` e divide a idade en horas, minutos e segundos.

`candidate-evidence.ts` valida a forma de indicadores (na orde precipitación, vento, temperatura e luz diúrna), observacións, ausencias, neve, avisos `snow_level_near_point`, puntos `1`–`5` e instantes UTC, sen recalcular a política.

`candidate-time.ts` e `candidate-day.ts` converten e agrupan pola data local de inicio en `Europe/Madrid` (distinguindo as dúas `02:00` de outono polo desfase UTC e sen inventar a hora saltada de primavera). Ao recibir unha valoración nova consérvase o día se segue tendo xanelas; se non, escolle o primeiro con aviso. Cambiar de día non fai peticións e actualiza `date` con `replaceState` ([navegación compartible](route-navigation.md#día-do-detalle)).

`CandidateMasterDetail.vue` e `CandidateConditions.vue` presentan as xanelas con `aria-pressed` nos días e o desfase UTC unha soa vez. `night-groups.ts` prega dúas ou máis xanelas seguidas sen luz diúrna nun bloque `aria-expanded` (aberto se contén a xanela seleccionada).

Cada apertura válida fai unha única consulta en directo. Se o `publicationToken` cambia respecto ao estático, anúnciase a publicación vixente (sen afirmar que cambiou o texto, porque rotar a clave tamén o cambia). `useRouteDetailConsultation.ts` é o único dono da consulta, cancelación e par publicación-valoración; `RouteDetail.vue` só xestiona o foco.

## Actualización manual

`RouteForecastContext.vue` amosa consulta e execución. Non hai polling nin reintentos automáticos: só se consulta ao abrir, ao reintentar e ao premer «Actualizar predición» (oculto en `temporary_failure`, onde queda «Reintentar» no resumo).

Mentres actualiza, o par anterior (feitos, valoración, día, xanela e grupos abertos) segue visible e utilizable, con `aria-disabled` no botón. Unha resposta válida (non `temporary_failure`) substitúe todo á vez. Calquera fallo ou `temporary_failure` conserva o par anterior, avisa e converte o botón en «Reintentar». Un `400`/`404` retira o par e mostra ruta non dispoñible (movendo o foco á mensaxe só se estaba no botón). Cambiar de ruta ou desmontar cancela a petición pendente.

## Mapa

O mapa do trazado usa `runtimeConfig.public.routeMapStyleUrl` (sen estilo non se mostra). Unha actualización pendente, fallida ou co mesmo `publicationToken` conserva o mapa e a vista; outro token, outra ruta ou unha retirada elimínano. Consulta [cartografía das rutas](route-cartography.md).

## Metodoloxía

`RouteMethodology.vue` remata o detalle co despregable «Como valoramos as condicións». En estados sen execución ou duración non admitida explica `hiking-v1` como política documentada aclarando que esta consulta non ten execución aplicada; con `ready`, `no_horizon` ou `insufficient_horizon` mostra a versión aplicada. Cada nova valoración aceptada (ou cambio de ruta) péchao mantendo o foco no título.

## Límites

Os feitos corresponden á consulta actual. Unha páxina aberta non detecta unha retirada posterior ata volver consultar; a garda estática comproba a dispoñibilidade ao servir cada documento.

Volver ás [explicacións](README.md).
