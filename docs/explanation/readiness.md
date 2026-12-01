# Vida, dispoñibilidade e versión do esquema

`/api/v1/health/live` indica que o proceso HTTP responde, mesmo cando a base
de datos non está dispoñible. `/api/v1/health/ready` comproba PostgreSQL e que
a última migración Goose aplicada coincida exactamente coa última migración
incluída no binario. Un esquema atrasado ou adiantado dá `503`.

A comprobación de dispoñibilidade ten un límite de dous segundos. Un fallo
esperable dunha dependencia produce unha resposta xenérica; non publica URL,
versións nin detalles internos. Ambos os extremos devolven
`Cache-Control: no-store` para evitar estados operativos obsoletos.

O proceso valida as migracións incrustadas antes de iniciar e crea o pool sen
probar a conexión. Así pode ofrecer a comprobación de vida cando PostgreSQL
cae. A [referencia HTTP](../reference/http-api.md) enumera respostas e corpos.

A páxina Estado do servizo consulta readiness e o [resumo da execución
promovida](../reference/http-api.md#estado-do-arquivo-de-prognósticos) por
separado. A antigüidade do modelo non forma parte de readiness.
