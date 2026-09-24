# Glosario de predición

Estes termos distinguen o que se solicita, o que a fonte devolve e o que se
conserva. A columna técnica sinala o tipo, función ou táboa que materializa
hoxe cada concepto; non implica que exista unha pantalla pública para el.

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

Véxanse o [modelo de predición](../explanation/forecast-model.md) e as
[variables canónicas](weather-variables.md).
