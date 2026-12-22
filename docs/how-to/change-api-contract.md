# Cambiar o contrato OpenAPI

[English](../en/how-to/change-api-contract.md)

Calquera cambio na API pública comeza en [`api/openapi.yaml`](../../api/openapi.yaml), que define o contrato completo: saúde, estado da predición, rutas, valoración de rutas, valoración de localizacións, busca e resolución de nomes xeográficos e observacións históricas. Antes de editar, decide a resposta, os erros e a política de caché. Un cambio incompatible require unha decisión explícita.

1. Engade ou modifica a ruta, a operación e os esquemas en `api/openapi.yaml`. Mantén `operationId`, descricións e respostas completas, sen referencias externas.
2. Rexenera o servidor estrito de Go e o cliente TypeScript coa ferramenta fixada.
3. Implementa o handler, adapta o cliente e actualiza as probas de contrato e a [referencia HTTP](../reference/http-api.md) no mesmo cambio.

```sh
make generate
git diff -- api/openapi.yaml internal/generated web/generated
make check-generated
make check
```

`make generate` valida o contrato antes de escribir ficheiros. Revisa o diff dos dous extremos xerados e non os edites á man. `make check` executa a interface, os tipos e a compilación estática. Se o cambio usa a base de datos, pasa tamén as [probas de integración](run-tests.md) coa base migrada.
