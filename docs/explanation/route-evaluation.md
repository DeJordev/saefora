# Valoración dunha ruta publicada

`internal/routeexperience` une unha ruta publicada coa
[valoración do sendeirismo](hiking-evaluation.md) dos seus puntos. Esta páxina
describe o contrato interno do caso de uso `evaluate`.
[`GET /api/v1/routes/{routeId}/evaluation`](../reference/http-api.md#valoración-dunha-ruta)
publica o seu resultado sen os datos só para o servidor.

## Unha soa revisión en cada resultado

O caso de uso recibe só o identificador da ruta. Le dunha vez a entrada de
valoración da revisión publicada: datos editoriais, duración prevista e o
obxectivo de predición confirmado de cada punto, na orde editorial. Ese
contrato pertence ao [ciclo editorial](route-lifecycle.md). Varios puntos poden
compartir obxectivo e cada un conserva a súa altitude.

A duración da valoración é a duración editorial en minutos dividida entre 60
e redondeada cara arriba: 61 minutos valóranse como 2 horas. Se o resultado
supera as 12 horas, a valoración é `unsupported_duration` e non se le ningunha
predición. Noutro caso valóranse todos os puntos coa mesma execución
promovida WRF de 1 km e cun único instante de consulta, que tamén fixa a
antigüidade da execución.

Despois da valoración, unha comprobación nova confirma que a mesma revisión
segue publicada e elixible. Se a revisión xa non está dispoñible, por retirada
ou caducidade do permiso, non se devolve ningún dato da ruta nin da
valoración, mesmo se a valoración tivo éxito. Se foi substituída, descártase
todo e repítese unha vez coa nova revisión, o mesmo instante de consulta e o
tempo restante. Unha segunda substitución remata sen resultado. O resultado é
vixente no instante desa comprobación, non despois.

## Estados da valoración

| Estado | Significado |
|---|---|
| `ready` | Hai xanelas candidatas, favorables ou non. O resultado do avaliador consérvase sen cambios. |
| `no_forecast` | `no_promoted_run`: non hai execución promovida; ou `no_horizon`: hai execución, cuxos metadatos se conservan, pero ningún valor desde o primeiro inicio candidato. |
| `insufficient_horizon` | `horizon_shorter_than_duration`: o horizonte non dá para a duración da ruta. |
| `unsupported_duration` | A duración redondeada supera as 12 horas. |
| `temporary_failure` | O avaliador fallou mentres a ruta seguía publicada. A causa queda só no servidor. |

Unha referencia de obxectivo descoñecida ou unha petición rexeitada polo
avaliador son defectos de integración, non mal tempo. Só se informan como
`temporary_failure` se a comprobación final confirma a revisión.

## Fallos de toda a operación

Unha ruta non dispoñible é sempre o mesmo erro, sen distinguir por que non o
está. Unha lectura ou comprobación da ruta que falla, ou datos que incumpren
a publicación, rematan sen resultado: nunca se devolven datos dunha ruta cuxa
vixencia non se puido verificar. Toda a operación, reintento incluído, ten un
límite de 5 segundos, ou o prazo anterior de quen chama. A cancelación e o
vencemento do prazo prevalecen sobre calquera outro resultado e nunca se
converten en `temporary_failure`. Non quedan tarefas en segundo plano.

## Datos só para o servidor

O resultado interno contén a identidade da revisión, os identificadores dos
obxectivos de predición dentro dos puntos valorados e a causa interna dun
fallo temporal. Ningún deles forma parte dunha representación pública: a
operación HTTP proxéctao, identifica cada punto pola súa orde editorial e
substitúe a revisión por un token de publicación.
