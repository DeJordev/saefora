# Cambiar o contrato OpenAPI

Un cambio público comeza en [`api/openapi.yaml`](../../api/openapi.yaml), que
hoxe só define liveness e readiness. Antes de editar, identifica a resposta,
os erros e a caché que observará o cliente. Un cambio incompatible require
unha decisión explícita sobre o contrato.

1. Edita a ruta, operación e esquemas en `api/openapi.yaml`. Mantén
   `operationId`, descricións e respostas completas; non uses referencias
   externas.
2. Rexenera o servidor estrito e o cliente TypeScript coa ferramenta fixada.
3. Implementa o handler, adapta o cliente e actualiza as probas de contrato e
   a [referencia HTTP](../reference/http-api.md) no mesmo cambio.

```sh
make generate
git diff -- api/openapi.yaml internal/generated web/generated
make check-generated
make check
```

`make generate` valida o contrato antes de escribir os resultados. Inspecciona
o diff dos dous clientes xerados e nunca os modifiques directamente. O gate
completo proba a interface, os tipos e o build estático. Se a nova ruta precisa
persistencia, executa tamén as [probas de integración](run-tests.md) coa base
migrada.
