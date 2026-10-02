# Glosario de predición, valoración e rutas

Estes termos distinguen o que se solicita, o que a fonte devolve, o que se
conserva, como se valoran as condicións e como se publica unha ruta. A columna
técnica sinala o tipo, función ou táboa que materializa hoxe cada concepto; non implica que exista
unha pantalla pública para el.

| Termo | Significado neste código | Identificador técnico |
|---|---|---|
| Consulta puntual | Petición efémera para unha coordenada; a caché usa o centro dunha cela. | `pointquery.Service.Query` |
| Obxectivo de predición | Coordenada aprobada para a captura continuada, cunha ou máis procedencias. | `forecast_target_references` |
| Revisión do obxectivo de predición | Identidade dunha coordenada solicitada; as asociacións gardan a súa vixencia. | `forecast_target_revisions` |
| Punto efectivo de predición | Coordenada usada pola fonte para un valor, que pode diferir da solicitada. | `NumericValue.EffectivePoint` |
| Predición | Estimación futura atribuída a unha execución dun modelo. | `forecast.NumericValue` |
| Variable de predición | Magnitude canónica independente do nome da fonte. | `forecast.CanonicalVariable` |
| Ausencia de predición | Falta explícita dun valor esperado cunha causa coñecida cando é posible. | `forecast.NumericAbsence` |
| Execución do modelo | Identidade de modelo, malla e instante de referencia. | `forecast_runs` |
| Execución observada | Execución detectada na fonte e rexistrada como a máis recente observada. | `forecast_observed_runs` |
| Execución promovida | Execución aceptada como vixente tras intentar os obxectivos activos. | `forecast_promoted_runs` |
| Execución parcial | Execución con só parte dos obxectivos, variables ou instantes dispoñibles. | `operations.SyncOutcomePartial` |
| Oco do arquivo | Salto entre dúas execucións observadas, sen causa meteorolóxica inferida. | `forecast_archive_gaps` |
| Serie de predición | Datos do mesmo modelo e malla ao longo dos instantes válidos. | `forecast_values` |
| Serie vixente | Serie da última execución promovida, aínda que sexa parcial. | `forecast_promoted_runs` |
| Horizonte de predición | Intervalo de instantes válidos efectivamente dispoñibles. | `valueHorizon` |
| Información solar | Saída, mediodía e posta do sol por data civil; non é unha variable WRF. | `forecast.SolarDay` |
| Arquivo meteorolóxico | Histórico que hoxe conserva predicións e as súas ausencias explícitas. | `forecast_values` |
| Xanela candidata | Intervalo da duración prevista que comeza nunha hora en punto e sempre recibe unha valoración. | `hiking.Window` |
| Xanela de actividade | Xanela candidata cunha valoración favorable para o sendeirismo; non certifica a seguridade. | `hiking.CategoryFavorable` |
| Valoración de condicións | Interpretación explicable da predición con criterios visibles. | `windows.Evaluate` |
| Indicador de condición | Valoración independente da precipitación, vento, temperatura ou luz diúrna. | `hiking.IndicatorResult` |
| Condición limitante | Observación principal que determina unha categoría mixta ou desfavorable. | `hiking.Window.LimitingCondition` |
| Valoración incompleta | Resultado sen categoría global definitiva porque falta un valor obrigatorio que podería cambiala. | `hiking.CategoryIncomplete` |
| Aviso informativo | Dato relevante que non altera a categoría da xanela. | `hiking.WarningCode` |
| Política de valoración | Criterios versionados e comúns para interpretar as condicións. | `windows.PolicyVersion` |
| Punto de avaliación | Punto valorado durante toda a xanela candidata, sen simular o avance pola ruta. | `hiking.PointForecast` |

## Catálogo de rutas

| Termo | Significado neste código | Identificador técnico |
|---|---|---|
| Ruta | Percorrido curado de sendeirismo cunha identidade estable. | `routes` |
| Revisión de ruta | Versión editorial que conserva o seu contido e decisións sen substituír automaticamente a pública. | `route_revisions` |
| Ruta en borrador | Revisión importada e privada que aínda require validación e revisión humana. | `route_revisions` |
| Ruta publicada | Ruta cuxa revisión aprobada foi publicada expresamente e segue sendo elixible. | `routes.current_public_revision_id` |
| Ruta retirada | Ruta que deixou de aparecer no catálogo sen perder identidade nin historia. | `route_withdrawal_decisions` |
| Duración prevista | Minutos editoriais positivos, sen límite de publicación por duración; a valoración admite un teito de ata 12 horas. | `route_revisions` |

O [ciclo editorial](../explanation/route-lifecycle.md) explica a conxelación
das revisións, os permisos e a recuperación dos efectos pendentes.

Véxanse o [modelo de predición](../explanation/forecast-model.md) e as
[variables canónicas](weather-variables.md). A
[valoración do sendeirismo](../explanation/hiking-evaluation.md) explica os
novos termos e os códigos do seu resultado.
