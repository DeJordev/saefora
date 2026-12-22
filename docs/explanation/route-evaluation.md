# Valoración dunha ruta publicada

[English](../en/explanation/route-evaluation.md)

`internal/routeexperience` conecta unha ruta publicada coa [valoración do sendeirismo](hiking-evaluation.md) dos seus puntos. Aquí resúmese o caso de uso `evaluate`; [`GET /api/v1/routes/{routeId}/evaluation`](../reference/http-api.md#valoración-dunha-ruta) expón o resultado público sen os campos internos.

## Unha soa revisión por resposta

O caso de uso só recibe o ID da ruta. Le dunha vez a revisión publicada (datos editoriais, duración prevista e obxectivo confirmado de cada punto na orde editorial; consulta o [ciclo editorial](route-lifecycle.md)). Varios puntos poden compartir obxectivo mantendo cada un a súa altitude.

A duración valorada é `ceil(minutos / 60)`: 61 minutos valóranse como 2 horas. Se supera as 12 horas, devolve `unsupported_duration` sen ler ningunha predición. Noutro caso avalía todos os puntos coa mesma execución promovida WRF de 1 km e un único instante de consulta.

Despois comproba de novo que esa mesma revisión segue publicada e elixible. Se se retirou ou caducou, non devolve nada. Se foi substituída, descártao todo e reinténtao unha vez coa nova revisión, o mesmo instante de consulta e o tempo restante; unha segunda substitución falla sen resultado.

## Estados da valoración

| Estado | Significado |
|---|---|
| `ready` | Hai xanelas candidatas (favorables ou non); consérvase o resultado do avaliador. |
| `no_forecast` | `no_promoted_run` (non hai execución promovida) ou `no_horizon` (hai execución pero ningún valor desde o primeiro inicio). |
| `insufficient_horizon` | `horizon_shorter_than_duration`: o horizonte non cobre a duración da ruta. |
| `unsupported_duration` | A duración redondeada supera as 12 horas. |
| `temporary_failure` | O avaliador fallou mentres a ruta seguía publicada (a causa queda no servidor). |

Unha referencia de obxectivo descoñecida ou unha petición rexeitada son defectos de integración, non mal tempo; só saen como `temporary_failure` se a comprobación final confirma a revisión.

## Fallos globais e datos internos

Calquera ruta non dispoñible devolve o mesmo erro sen revelar o motivo. Un fallo lendo ou verificando a ruta tamén remata sen datos. O límite total (reintento incluído) é de 5 segundos (ou o prazo anterior do cliente); cancelación e timeout prevalecen sempre e nunca viran en `temporary_failure`.

O resultado interno garda a identidade da revisión, os IDs dos obxectivos e a causa interna dos fallos temporais. A capa HTTP omíteos todos: identifica cada punto pola súa orde editorial e substitúe a revisión por un token de publicación.
