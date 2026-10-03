# Xerar as páxinas estáticas das rutas

A xeración de rutas produce, nun directorio local, o HTML e a carga útil de
cada ruta publicada en galego e castelán. É independente da construción xeral
do sitio, que non contén datos de rutas. Non recibe a clave de sinatura nin
desprega nada: a programación, o cambio da raíz web e o despregamento quedan
fóra desta guía.

## Entrada pública

[`web/scripts/route-detail-input.mjs`](../../web/scripts/route-detail-input.mjs)
le a entrada dunha API local (orixe HTTP de loopback sen ruta, por exemplo
`http://127.0.0.1:8080`). Percorre todas as páxinas de `listRoutes` de 20 en
20, sen duración nin área, co cursor exacto de cada resposta, e despois pide
`getRouteEvaluation` para cada ruta. As peticións son secuenciais, cada unha
ten un límite de 10 segundos e ningunha se reintenta.

Só se conservan a ruta e o seu token de publicación; a valoración, o instante
da consulta e a execución descártanse. Cada ruta queda en `{id}.json` con
claves ordenadas, polo que a mesma publicación produce os mesmos bytes. Unha
ruta listada que xa responde 404 omítese por non ser elixible. Un cursor ou
identificador repetido, unha páxina ou publicación mal formada, unha resposta
distinta de 200 ou 404, un fallo de transporte ou un tempo esgotado fan fallar
toda a xeración. O percorrido le o catálogo vixente, non unha instantánea
transaccional: os cambios posteriores resólveos a garda estática ao servir.

## Directorio de saída

[`web/scripts/build-routes.mjs`](../../web/scripts/build-routes.mjs) só escribe
nunha ruta absoluta que non sexa a raíz do sistema, o directorio persoal nin o
proxecto `web` ou un dos seus antecesores. Un directorio existente debe estar
baleiro ou levar a marca `.saefora-route-pages`:

```text
.saefora-route-pages        marca de propiedade
releases/<nome>/            versións completas e validadas
current -> releases/<nome>  versión activa
staging-*/                  traballo en curso
```

Cada xeración traballa nun `staging-*` propio do mesmo sistema de ficheiros.
Só cando a xeración remata completa móvese a versión a `releases/` e
substitúese `current` cunha ligazón nova renomeada sobre a anterior, unha
operación atómica. Se falla a lectura, a xeración ou a activación, ou se se
cancela, `current` segue apuntando á versión anterior e o `staging-*`
elimínase. A entrada pública nunca forma parte dunha versión. As versións
anteriores consérvanse; borralas é unha decisión de operación.

Volver ás [guías](README.md).
