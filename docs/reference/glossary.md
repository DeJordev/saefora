# Glosario de predición, valoración e rutas

[English](../en/reference/glossary.md)

Estes termos diferencian o que se pide, o que devolve a fonte, o que se garda, como se valoran as condicións e como se publica unha ruta. A columna técnica apunta ao tipo, función ou táboa que representa hoxe cada concepto no código (non implica que haxa unha pantalla pública para el).

| Termo | Significado neste código | Identificador técnico |
|---|---|---|
| Consulta puntual | Petición efémera para unha coordenada; a caché usa o centro dunha cela. | `pointquery.Service.Query` |
| Obxectivo de predición | Coordenada aprobada para captura continuada, cunha ou máis procedencias. | `forecast_target_references` |
| Revisión do obxectivo de predición | Identidade dunha coordenada solicitada; as asociacións gardan a súa vixencia. | `forecast_target_revisions` |
| Punto efectivo de predición | Coordenada que usou a fonte para un valor; pode diferir da solicitada. | `NumericValue.EffectivePoint` |
| Predición | Estimación futura atribuída a unha execución dun modelo. | `forecast.NumericValue` |
| Variable de predición | Magnitude canónica independente do nome da fonte. | `forecast.CanonicalVariable` |
| Ausencia de predición | Falta explícita dun valor esperado, coa causa cando se coñece. | `forecast.NumericAbsence` |
| Execución do modelo | Identidade de modelo, malla e instante de referencia. | `forecast_runs` |
| Execución observada | Execución detectada na fonte e gardada como a máis recente vista. | `forecast_observed_runs` |
| Execución promovida | Execución aceptada como vixente tras intentar todos os obxectivos activos. | `forecast_promoted_runs` |
| Execución parcial | Execución con só parte dos obxectivos, variables ou instantes dispoñibles. | `operations.SyncOutcomePartial` |
| Oco do arquivo | Salto entre dúas execucións observadas, sen asumir unha causa. | `forecast_archive_gaps` |
| Serie de predición | Datos do mesmo modelo e malla ao longo dos instantes válidos. | `forecast_values` |
| Serie vixente | Serie da última execución promovida, aínda que sexa parcial. | `forecast_promoted_runs` |
| Horizonte de predición | Intervalo de instantes válidos dispoñibles. | `valueHorizon` |
| Información solar | Saída, mediodía e posta do sol por data civil; non é unha variable WRF. | `forecast.SolarDay` |
| Arquivo meteorolóxico | Histórico que garda predicións e as súas ausencias explícitas. | `forecast_values` |
| Xanela candidata | Intervalo da duración prevista que comeza nunha hora en punto e sempre se valora. | `hiking.Window` |
| Xanela de actividade | Xanela candidata con valoración favorable para sendeirismo; non certifica seguridade. | `hiking.CategoryFavorable` |
| Valoración de condicións | Interpretación explicable da predición con criterios visibles. | `windows.Evaluate` |
| Indicador de condición | Valoración independente de precipitación, vento, temperatura ou luz diúrna. | `hiking.IndicatorResult` |
| Condición limitante | Lectura principal que determina unha categoría mixta ou desfavorable. | `hiking.Window.LimitingCondition` |
| Valoración incompleta | Resultado sen categoría global porque falta un dato obrigatorio que podería cambiala. | `hiking.CategoryIncomplete` |
| Aviso informativo | Dato útil que non cambia a categoría da xanela. | `hiking.WarningCode` |
| Política de valoración | Criterios versionados e comúns para interpretar as condicións. | `windows.PolicyVersion` |
| Punto de avaliación | Punto valorado durante toda a xanela candidata, sen simular o avance pola ruta. | `hiking.PointForecast` |

## Catálogo de rutas

| Termo | Significado neste código | Identificador técnico |
|---|---|---|
| Ruta | Percorrido de sendeirismo cunha identidade estable. | `routes` |
| Revisión de ruta | Versión editorial que garda contido e decisións sen substituír automaticamente a pública. | `route_revisions` |
| Ruta en borrador | Revisión importada e privada que aínda precisa validación e revisión humana. | `route_revisions` |
| Ruta publicada | Ruta cuxa revisión aprobada se publicou expresamente e segue sendo elixible. | `routes.current_public_revision_id` |
| Etapa dun Camiño | Tramo dun Camiño de Santiago que a fonte publica como percorrido independente. | `publicroute.SyncedText.Camino` |
| Nome de presentación | Forma lexible do nome da fonte; só axusta maiúsculas, separadores e espazos, e o orixinal consérvase. | `publicroute.SyncedText.DisplayName` |
| Ruta retirada | Ruta que saíu do catálogo sen perder identidade nin historia. | `route_withdrawal_decisions` |
| Duración prevista | Minutos editoriais positivos, sen límite de publicación por duración; a valoración chega ata 12 horas. | `route_revisions` |

O [ciclo editorial](../explanation/route-lifecycle.md) explica como se conxelan as revisións, os permisos e a recuperación de efectos pendentes.

Consulta tamén o [modelo de predición](../explanation/forecast-model.md), as [variables canónicas](weather-variables.md) e a [valoración do sendeirismo](../explanation/hiking-evaluation.md).
