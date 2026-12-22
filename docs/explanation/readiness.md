# Vida, dispoñibilidade e versión do esquema

[English](../en/explanation/readiness.md)

`/api/v1/health/live` confirma que o proceso HTTP responde, aínda que caia a base de datos. `/api/v1/health/ready` comproba PostgreSQL e que a última migración Goose aplicada coincida exactamente coa incrustada no binario: un esquema atrasado ou adiantado devolve `503`.

A comprobación ten un prazo de dous segundos. Ante calquera fallo esperable da dependencia devolve unha resposta xenérica, sen URLs, versións nin detalles internos. Ambos os endpoints envían `Cache-Control: no-store`.

O proceso valida as migracións incrustadas antes de arrincar e crea o pool sen probalo: así `/live` pode responder mesmo se PostgreSQL está caído. A [referencia HTTP](../reference/http-api.md) lista as respostas exactas.

A páxina Estado do servizo mostra `ready` e o [estado da execución promovida](../reference/http-api.md#estado-do-arquivo-de-prognósticos) por separado. A antigüidade da predición non fai fallar `ready`.
