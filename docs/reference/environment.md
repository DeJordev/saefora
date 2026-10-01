# Variables de ambiente

A aplicación le o ambiente do proceso; non carga ficheiros `.env`.
[`.env.example`](../../.env.example) mostra nomes e un valor local de exemplo.

| Variable | Uso |
|---|---|
| `DATABASE_URL` | Obrigatoria para a API e as ordes de predición, valoración e catálogo que acceden á base de datos. `make migrate` usa por defecto a base local de desenvolvemento. |
| `HTTP_ADDR` | Enderezo da API; por defecto `127.0.0.1:8080`. |
| `METEOSIX_API_KEY` | Obrigatoria para `worker forecast sync` e `admin forecast point`; a proba en vivo úsaa só cando se invoca expresamente. |

Non gardes unha clave real en ficheiros rastrexados. As variables de Make que
modifican as comprobacións ou o bootstrap figuran na
[referencia de Make](make-and-quality.md).
