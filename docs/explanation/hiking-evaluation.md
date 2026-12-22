# Valoración das condicións para o sendeirismo

[English](../en/explanation/hiking-evaluation.md)

Sae Fora interpreta predicións cos criterios visibles da política `hiking-v1`. Unha valoración favorable non garante o tempo futuro nin certifica que a actividade ou a ruta sexan seguras: só avalía o tempo previsto, non o estado do percorrido.

## Xanelas candidatas e datos utilizados

Unha **xanela candidata** comeza nunha hora UTC en punto (a primeira igual ou posterior á consulta) e dura entre 1 e 12 horas completas. As seguintes avanzan hora a hora mentres o seu final non pase o último instante con algún valor numérico. Todas reciben categoría; só unha favorable é unha **xanela de actividade**.

Se non hai ningún valor numérico desde a primeira xanela candidata, o resultado baleiro é `no_horizon`. Se hai datos pero non cabe a duración pedida, é `horizon_shorter_than_duration`.

Para unha xanela `[S, E]`, a política revisa en cada punto a temperatura, o vento medio e a cota de neve desde `S` ata `E` (ambos incluídos). A precipitación de cada instante corresponde á hora anterior, así que se mira desde `S+1 h` ata `E`. A luz diúrna usa a saída e a posta do sol da data UTC de `S`. Avalíase toda a xanela en todos os puntos, sen simular o avance pola ruta.

Unha valoración admite de 1 a 5 **puntos de avaliación**. Varios puntos poden compartir o mesmo obxectivo monitorizado (a serie lese unha soa vez), pero cada un conserva posición, altitude e evidencia propia: por iso ausencias, condicións limitantes e avisos de neve sinalan o punto orixinal, e dous puntos con distinta altitude poden ter avisos distintos. O límite de cinco conta puntos, non obxectivos.

## Criterios da política `hiking-v1`

Os límites inferiores de cada tramo son inclusivos. As categorías son `favorable`, `mixed` (mixta) e `unfavorable` (desfavorable).

| Indicador | Favorable | Mixta | Desfavorable |
|---|---|---|---|
| Precipitación da hora anterior (`precipitation`) | < 0,2 mm | ≥ 0,2 e < 2 mm | ≥ 2 mm |
| Vento medio (`wind`) | < 20 km/h | ≥ 20 e < 35 km/h | ≥ 35 km/h |
| Temperatura do aire (`temperature`) | ≥ 5 e < 25 °C | ≥ 0 e < 5 °C, ou ≥ 25 e < 30 °C | < 0 ou ≥ 30 °C |

O vento chega en m/s: multiplícase por `3,6` e redondéase a `0,1 km/h` antes de comparar. A dirección pode acompañar unha condición limitante de vento, pero non cambia a categoría. Non hai refachos nesta política.

A luz diúrna (`daylight`) é favorable se `S` é igual ou posterior á saída do sol e `E` igual ou anterior á posta. É mixta se non cumpre iso pero `S` non precede a saída máis de 30 minutos nin `E` supera a posta máis de 30 minutos. Fóra desas marxes (ou se a xanela cruza á seguinte data UTC) é desfavorable.

## Categoría e explicación do resultado

Cada indicador valórase por separado sobre os seus puntos e instantes:

- Unha condición desfavorable coñecida manda mesmo se faltan outros datos.
- Sen desfavorable, se falta un dato obrigatorio o indicador queda `incomplete` (podería cambiar a categoría), conservando a peor categoría e observación coñecidas.
- Sen ausencias, `mixed` prevalece sobre `favorable`.

A categoría global da xanela segue a mesma orde: `unfavorable`, `incomplete`, `mixed` e `favorable`.

A **condición limitante** principal dunha xanela mixta ou desfavorable é unha observación coa categoría global escollida polo primeiro instante, despois por orde de indicador (`precipitation`, `wind`, `temperature`, `daylight`) e despois pola orde dos puntos. Cada indicador garda tamén a súa peor observación para que os empates sigan visibles. As xanelas favorables e incompletas non teñen condición limitante principal. Na luz diúrna a observación sitúase en `S` se falla o inicio, ou en `E` no resto dos casos (incluído cruzar de día UTC).

As ausencias sinalan indicador, punto e instante esperado (ou data solar) coa súa causa (`source_absent`, `target_error`, `normalization_rejected`, `unprocessed`, `attempt_failed`, `not_attempted` ou `missing`). Nunca equivalen a cero nin a mal tempo.

A cota de neve (`snow_level`) é opcional: móstrase pero non forma un quinto indicador nin volve incompleta a xanela. O aviso `snow_level_near_point` salta cando unha lectura é estritamente menor ca a altitude coñecida dun punto máis 200 m (sinalando o primeiro punto/instante e a cota máis baixa; sen altitude non hai aviso). `stale_run` aparece unha vez por resultado se a execución supera as 36 horas, incluso sen xanelas. Os avisos nunca cambian categorías.

## Códigos do resultado

| Código | Significado |
|---|---|
| `hiking-v1` | Versión da política aplicada. |
| `favorable`, `mixed`, `unfavorable`, `incomplete` | Categorías posibles. |
| `precipitation`, `wind`, `temperature`, `daylight` | Os catro indicadores. |
| `snow_level` | Cota de neve opcional (non é un indicador categorizado). |
| `no_horizon` | Non hai valores numéricos desde o primeiro inicio candidato. |
| `horizon_shorter_than_duration` | Hai horizonte, pero non cabe a duración pedida. |
| `source_absent` | A fonte non devolveu o valor esperado. |
| `target_error` | A fonte devolveu un erro para o punto. |
| `normalization_rejected` | O dato incumpriu o contrato de normalización. |
| `unprocessed` | O intento rematou antes de normalizar o dato. |
| `attempt_failed` | Ningún intento rexistrado para o punto tivo éxito. |
| `not_attempted` | Ningunha pasada incluíu o punto. |
| `missing` | Falta un valor esperado sen causa explícita. |
| `snow_level_near_point` | Cota de neve próxima á altitude dun punto. |
| `stale_run` | Execución do modelo con máis de 36 horas. |

Estes códigos describen estimacións dun modelo, non garantías do tempo nin da seguridade dunha ruta.

## Explicación dos criterios na web

A web le os límites desta política desde `web/app/hikingevaluation/methodology-policy.ts`, un único ficheiro de presentación compartido entre rutas e localizacións (só describe os criterios, non avalía xanelas). A proba `internal/hiking/windows/methodology_contract_test.go` compáraa coas constantes do avaliador (versión, límites, conversión/redondeo do vento e marxe solar) e falla se diverxen. Se unha valoración trae outra versión, a web mostra ese identificador sen atribuírlle as regras de `hiking-v1`.
