# Busca por nome xeográfico

[English](../en/explanation/geographic-name-search.md)

A busca por nome xeográfico obtén candidatos transitorios de poboacións e do Nomenclátor Xeográfico Básico de España (NGBE). Un candidato nunca é unha localización confirmada: primeiro hai que resolvelo a un punto e despois confirmar se está dentro de Galicia.

## Estado actual

Os adaptadores viven en [`internal/locationexperience/cartociudad`](../../internal/locationexperience/cartociudad) e [`internal/locationexperience/ngbe`](../../internal/locationexperience/ngbe), os casos de uso en [`internal/locationexperience/search`](../../internal/locationexperience/search) e [`internal/locationexperience/resolve`](../../internal/locationexperience/resolve), e o límite compartido en [`internal/locationexperience/searchlimit`](../../internal/locationexperience/searchlimit). A API expón `POST /api/v1/geographic-name-searches` e `POST /api/v1/geographic-name-resolutions` por defecto, sen variables de ambiente ([referencia da API](../reference/http-api.md#busca-de-nomes-xeográficos)).

## Proxección dunha resolución

A resposta pública conserva fonte, identificador, clase oficial NGBE, etiquetas dispoñibles e punto representativo (tamén fóra de Galicia: a confirmación é quen o rexeita). Un cero nun só eixe é válido; `0,0` é un marcador e rexéitase. Calquera discrepancia (ID distinto ignorando ceros á esquerda, nome baleiro, UTF-8 inválido, clase excluída ou punto inutilizable) falla sen resposta parcial nin valores privados no erro.

## Candidatos de CartoCiudad

Cada petición consulta unha soa provincia galega (A Coruña, Lugo, Ourense ou Pontevedra) en `https://www.cartociudad.es/geocoder/api/geocoder/candidates`, enviando só o texto recortado, o filtro de provincia, límite `35` e exclusión de tipos salvo `poblacion` e `ngbe` (non usa o filtro de comunidade autónoma porque non é fiable).

- As poboacións admítense polo tipo e conservan o nome, pero nunca devolven o seu marcador `0,0`.
- Os candidatos `ngbe` conservan o ID numérico (sen `ngbe_`) e o punto para confirmalo no NGBE; o nome vén do NGBE oficial porque CartoCiudad o mestura co enderezo.
- Os tipos excluídos coñecidos descártanse sen marcar incompletitude; entradas nulas ou descoñecidas descártanse marcando `mayBeIncomplete`.
- A fonte devolve como máximo 2 poboacións e 3 candidatos `ngbe`; acadar o límite ou superar 35 entradas decodificadas marca a lista como quizais incompleta.

## Resolución dunha poboación de CartoCiudad

Un cliente separado chama a `https://www.cartociudad.es/geocoder/api/geocoder/find` só co identificador exacto e `poblacion` (nunca con texto de busca). Valida identidade exacta, tipo `poblacion`, nome e punto representativo distinto de `0,0` (sen usar a xeometría da área). `204` ou `404` indican poboación inexistente, distinto dun fallo da fonte.

## Elementos oficiais do NGBE

Cada candidato `ngbe` confírmase en `https://api-features.ign.es/collections/namedplace/items` cun ID de 1 a 20 díxitos. Só le identificador, `codigo_ngbe`, nome oficial `etiqueta` e un único punto WGS 84 (ignora o resto e non segue ligazóns). ID distinto, campos baleiros ou xeometría inválida márcano como inválido; `404` infórmase á parte.

Atribución obrigatoria: **NGBE Continua CC-BY 4.0 ign.es** e CartoCiudad (CC BY 4.0, scne.es).

## Admisión de candidatos

Regra pura (sen rede nin logs):

- Poboación: admítese se ten ID e nome, sempre sen punto ata resolvela.
- `ngbe`: admítese se o elemento oficial coincide en ID, o punto está a `≤ 5 m` (haversine) e o código pertence ás familias permitidas do Anexo II (`2.1.x`, `4.x`, `5.x`, `6.x`). Exclúense `1.x`, `2.2.x`, `2.3.x` e `3.x` sen marcar incompletitude. Códigos descoñecidos ou cruces a máis de 5 m descártanse marcando incompletitude (e cóntanse á parte sen nomes nin coordenadas). Só se aceptan códigos completos de ata 3 niveis decimais (`4` ou `2.1` sós son descoñecidos). Non se fusionan candidatos de distinta fonte.

## Coordinación dunha busca

Valida texto e contexto, pide as catro provincias á vez e xúntaas en orde fixa (A Coruña, Lugo, Ourense, Pontevedra). Considera ata `20` candidatos, le ata `12` elementos NGBE (4 á vez, sen paxinación nin reintentos) e devolve ata `10` resultados. Se se acada calquera límite, falla unha fonte ou hai cruce fallido, `mayBeIncomplete` pasa a `true`. Sen resultados admitidos, un fallo ou timeout devolve «busca non dispoñible», nunca «sen coincidencias». Prazo propio: 5 segundos (a cancelación do cliente gaña sempre).

## Límites e privacidade

Prazo por petición: 3 segundos. Tamaños máximos: `256 KiB` (candidatos), `1 MiB` (`find`), `64 KiB` (NGBE). Sen reintentos nin redireccións (para non enviar o texto a outro destino). Só envía `User-Agent: saefora` (sen IP, cookies, cabeceiras nin credenciais do visitante). Os erros nunca conteñen texto, ID, URL nin corpo.

Máximo **4 operacións simultáneas** compartidas entre busca e resolución (a 5.ª devolve `busy` de inmediato sen chamar á rede). O único log estruturado, `location.search`, rexistra resultado, número de resultados, contadores de lecturas/fallos/cruces e duración. Todo o comportamento está verificado con probas deterministas locais contra mostras públicas recollidas en novembro de 2026 (observacións datadas, non garantía permanente do formato dos provedores).

Volver ás [explicacións](README.md).
