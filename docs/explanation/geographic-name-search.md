# Busca por nome xeográfico

A busca por nome xeográfico obtén candidatos transitorios de poboacións e
de nomes do Nomenclátor Xeográfico Básico de España (NGBE) para que quen
consulta escolla un punto. Un candidato non é unha localización confirmada:
despois de escollelo hai que resolvelo a un punto e ese punto ten que pasar
a súa propia comprobación de elixibilidade en Galicia.

## Estado actual

Existen os adaptadores internos de CartoCiudad,
[`internal/locationexperience/cartociudad`](../../internal/locationexperience/cartociudad),
e do NGBE, [`internal/locationexperience/ngbe`](../../internal/locationexperience/ngbe),
o caso de uso que coordina unha busca e admite os seus candidatos en
[`internal/locationexperience/search`](../../internal/locationexperience/search),
o que resolve un candidato escollido a un punto en
[`internal/locationexperience/resolve`](../../internal/locationexperience/resolve),
e o límite de operacións simultáneas en
[`internal/locationexperience/searchlimit`](../../internal/locationexperience/searchlimit).
A busca ten ademais a operación HTTP `POST /api/v1/geographic-name-searches`,
descrita na [referencia da API](../reference/http-api.md#busca-de-nomes-xeográficos).
A resolución ten a operación HTTP
`POST /api/v1/geographic-name-resolutions` e o adaptador
`publicapi.ResolutionHandler`, que une o caso de uso coa súa proxección
pública. A aplicación constrúe os provedores oficiais e compón ambas por
defecto, sen variables de ambiente, e a páxina de localizacións úsaas para
buscar un nome e obter o punto do resultado escollido. Un punto resolto
aínda non é unha localización confirmada: a confirmación posterior comproba
a súa elixibilidade en Galicia.

## Proxección dunha resolución

A proxección pública conserva a identidade escollida, a clase oficial do NGBE,
as etiquetas subministradas e o punto da fonte, e omite as etiquetas que
faltan. Resolver só obtén o punto: un punto utilizable fóra de Galicia
proxéctase igual e é a confirmación quen o rexeita. Un cero nun só eixe é un
punto real; 0,0 é un marcador e non se acepta.

Unha resolución que non é a selección pedida (outra fonte ou outro
identificador, sen ignorar ceros á esquerda) ou que trae un nome baleiro,
UTF-8 non válido, unha clase non admitida, un código do NGBE nunha poboación
ou un punto inutilizable é un defecto interno: non produce resposta parcial,
non se repara e o erro só nomea a regra incumprida, nunca os valores.

## Candidatos de CartoCiudad

Cada petición pide os candidatos dunha soa provincia galega (A Coruña, Lugo,
Ourense ou Pontevedra) ao punto fixo
`https://www.cartociudad.es/geocoder/api/geocoder/candidates`. Envía só o
texto recortado tal como se escribiu, o filtro de provincia, o límite
documentado de 35 e a exclusión de todos os tipos agás `poblacion` e `ngbe`.
Non usa o filtro de comunidade autónoma, porque se observou que non é fiable.
Un filtro de provincia non proba que un punto estea en Galicia.

- Unha poboación admítese polo seu tipo documentado e conserva o seu nome.
  O seu punto 0,0 é un marcador sen valor e nunca se devolve.
- Un candidato `ngbe` conserva o seu identificador numérico, sen o prefixo
  `ngbe_`, e o seu punto, que o elemento oficial do NGBE terá que confirmar.
  O seu nome queda baleiro: CartoCiudad só o ofrece mesturado co enderezo, e
  o nome oficial virá do propio NGBE.
- Nunca se clasifica nin se nomea polo enderezo, polo tipo de vía nin por
  unha parte do texto. Os tipos excluídos coñecidos descártanse sen marcar
  incompletitude; unha entrada nula, sen tipo ou cun tipo descoñecido
  descártase e marca a lista como quizais incompleta, conservando os
  candidatos válidos.
- Municipio e provincia gárdanse cando a fonte os dá; se faltan, quedan
  baleiros e non se inventan.
- A fonte devolve como máximo dúas poboacións e tres candidatos `ngbe`.
  Chegar a ese máximo, ou descartar unha entrada inutilizable, marca a lista
  como quizais incompleta; as entradas por riba do máximo descártanse.
- Antes de ler os campos compróbase que todo o documento sexa JSON válido.
  Só se decodifican as primeiras 35 entradas, incluídas as excluídas ou
  inutilizables; se hai máis, descártanse e márcase a lista como quizais
  incompleta. Así, o límite de bytes tamén se acompaña dun límite de entradas
  en memoria, sen ocultar JSON mal formado nin datos sobrantes ao final.

## Resolución dunha poboación de CartoCiudad

Un cliente propio, distinto do dos candidatos, le unha poboación escollida
co punto fixo `https://www.cartociudad.es/geocoder/api/geocoder/find`. Envía
só o identificador exacto, sen recortalo nin cambialo, e o tipo fixo
`poblacion`; nunca envía texto de busca. Úsao só o caso de uso de resolución.

- A resposta só vale se o seu identificador coincide exactamente co pedido,
  o tipo é `poblacion` e trae nome de poboación. Municipio e provincia
  gárdanse cando a fonte os dá; se faltan, quedan baleiros.
- O punto é a latitude e a lonxitude representativas que a fonte dá á
  parte. A xeometría da área, sexa un punto ou un multipolígono grande, nunca
  se decodifica nin cambia ese punto, e o punto nunca se calcula a partir
  dela nin do enderezo.
- Un punto ausente, fóra de rango ou o marcador 0,0 fan a resposta
  inutilizable; un cero nun só eixo é un punto válido. Un punto fóra de
  Galicia tamén se devolve: a elixibilidade compróbase despois, ao confirmar.
- Unha resposta 204 ou 404 é unha poboación inexistente. Unha resposta ben
  formada sen poboación utilizable infórmase á parte. Ambas son distintas dun
  fallo da fonte.

## Elementos oficiais do NGBE

Cada candidato `ngbe` confírmase co seu elemento oficial da colección
`namedplace` da OGC API Features do IGN, no punto fixo
`https://api-features.ign.es/collections/namedplace/items`. Só se pide un
identificador de 1 a 20 díxitos; calquera outro valor falla sen facer ningunha
petición, polo que nin rutas nin URL chegan ao camiño.

- Do elemento léense só o identificador, o código de clase `codigo_ngbe`, o
  nome oficial `etiqueta` e un único punto WGS 84 (lonxitude, latitude).
  Ignóranse as demais propiedades e as ligazóns, que nunca se seguen.
- Un identificador distinto do pedido, un código ou nome baleiros, ou unha
  xeometría que non sexa un único punto dentro de rango fan o elemento
  inválido. Un elemento inexistente (404) infórmase á parte e conta como
  consulta fallida, non como exclusión. Decidir que códigos se admiten
  correspóndelle ao paso seguinte, non ao adaptador.
- Un elemento inexistente ou inválido son ausencias do elemento escollido,
  distintas dun fallo da fonte (transporte, estado, tamaño ou JSON non
  válido), para que a resolución as poida diferenciar. A busca segue
  contando ambas como consultas fallidas.
- O nome oficial é o único nome que mostra un resultado do NGBE.

Os datos do NGBE recoñécense como **NGBE Continua CC-BY 4.0 ign.es**
(Instituto Geográfico Nacional), segundo a táboa de produtos do SCNE
consultada o 2 de novembro de 2026. A páxina de localizacións mostra esa
atribución ligada xunto á de CartoCiudad (CC BY 4.0, scne.es).

## Admisión de candidatos

A admisión decide que candidatos poden ser resultados. É unha regra pura:
non fai peticións, non consulta o pronóstico nin a elixibilidade e non
rexistra nada.

- Unha poboación admítese polo seu tipo se ten identificador e nome. Nunca
  leva punto: queda sen resolver ata que se escolla.
- Un candidato `ngbe` admítese só se o seu elemento oficial ten o mesmo
  identificador, un punto a 5 metros ou menos do do candidato (distancia
  haversine, incluído o límite) e un código das familias permitidas do
  Anexo II da memoria do NGBE: poboacións (2.1.x), orografía e áreas
  xeográficas (4.x), hidrografía continental (5.x) e relevo e hidrografía
  costeira (6.x). O resultado mostra o nome, o código e o punto oficiais; do
  candidato só conserva o identificador, o municipio e a provincia.
- Un código das familias excluídas (1.x, 2.2.x, 2.3.x e 3.x) deixa o
  candidato fóra sen máis: é unha resposta coñecida.
- Un código descoñecido ou mal formado, un rexistro sen identidade, nome ou
  punto WGS 84 finito, e un cruce cun punto a máis de 5 metros tamén deixan
  o candidato fóra, pero marcan a lista como quizais incompleta. Os cruces
  fallidos cóntanse á parte, sen nomes nin coordenadas.
- Un elemento do NGBE que responde con outro identificador non chega a
  cruzarse: o adaptador rexéitao como inválido, así que conta como lectura
  fallida e non como cruce fallido. Por iso o reconto de cruces fallidos só
  recolle puntos a máis de 5 metros.
- Un código só se recoñece completo, de ata tres niveis decimais separados
  por puntos e estendendo a familia polo menos un nivel; «4» ou «2.1» sós
  son descoñecidos. Nada se rescata polo nome, a etiqueta ou a provincia.
- Non se fusionan candidatos: unha poboación e un nome do NGBE co mesmo
  texto seguen sendo dous resultados distinguibles pola súa fonte.

## Coordinación dunha busca

Unha busca valida o texto e o contexto de quen chama antes de facer ningunha
petición. Despois pide as catro provincias á vez e, cando todas responderon,
xúntaas sempre na orde A Coruña, Lugo, Ourense e Pontevedra, conservando a
orde de cada resposta, sexa cal sexa a que remata antes.

- Considera como moito 20 candidatos e le como moito 12 elementos do NGBE,
  catro de cada vez, sen paxinar, reintentar nin completar despois. Os
  candidatos que quedan fóra destes límites marcan a lista como quizais
  incompleta.
- Devolve como moito 10 resultados admitidos na orde estable; se había máis,
  a lista márcase como quizais incompleta. A posición nunca escolle por quen
  consulta.
- Unha provincia ou unha lectura do NGBE fallidas, un máximo da fonte, un
  código descoñecido ou un cruce fallido marcan a lista como quizais
  incompleta. Unha clase excluída documentada non o fai.
- Sen ningún resultado admitido, un fallo ou o fin do prazo propio dan
  «busca non dispoñible», nunca «sen coincidencias». Unha lista baleira só
  significa que non houbo coincidencias cando nada fallou nin quedou fóra.

A busca ten un prazo propio de cinco segundos, ou menos se quen chama ten un
prazo anterior. Se o prazo propio remata, non se empeza ningunha petición
nova, cancélanse as que están en curso e devólvense só os resultados xa
admitidos, marcados como quizais incompletos. A cancelación ou o prazo de
quen chama gañan sempre: devólvese o erro do seu contexto e descártase
calquera resultado. A busca agarda sempre a que remate cada petición antes de
devolver. Os diagnósticos só conteñen recontos de lecturas, lecturas
fallidas e cruces fallidos, e o caso de uso non rexistra nada.

## Límites e privacidade

Cada petición dura como moito tres segundos, ou menos se quen chama ten un
prazo anterior, e a resposta non pode superar 256 KiB nos candidatos, 1 MiB
na resolución dunha poboación nin 64 KiB nun elemento do NGBE. Un estado
distinto de 2xx e das ausencias xa descritas, unha redirección,
unha resposta demasiado grande ou un JSON non válido, incompleto ou con
datos sobrantes fan fallar a petición. Non hai reintentos
nin se seguen redireccións, para que o texto non chegue a outro destino.
A cancelación e o prazo de quen chama devólvense como os erros do seu propio
contexto, distintos do límite da petición. O corpo péchase sempre.

As peticións identifícanse só co `User-Agent: saefora` e non levan cabeceiras,
enderezo IP, cookies nin credenciais de quen consulta. Os erros nunca inclúen
o texto, o identificador, o URL nin o corpo da resposta, e os adaptadores non
rexistran nada.

Como moito catro operacións de nome xeográfico corren á vez por cada límite
construído; a quinta rexéitase de inmediato como ocupada, sen facer ningunha
petición. A busca e a resolución dun candidato escollido teñen que compartir
o mesmo límite; as probas compoñen ambas cunha soa instancia e comproban que
compiten polas mesmas catro prazas, tamén a través das súas copias, que unha
operación cancelada conserva a súa praza ata que remata o traballo delegado e
que as prazas se poden volver usar.

As probas da busca composta usan os adaptadores reais, o caso de uso e o
límite contra provedores locais. Comproban que o texto, os identificadores,
as coordenadas, os URL e os corpos hostís non chegan aos erros, aos
diagnósticos nin aos rexistros, que as peticións só levan a identidade fixa
e que nunca se alcanza outro destino. O único rexistro estruturado da busca,
`location.search`, escríbeo a operación HTTP que decide o seu resultado e só
leva o resultado, o número de resultados, os recontos de lecturas, lecturas
fallidas e cruces fallidos e a duración.

As probas da operación HTTP compoñen o servidor, a opción explícita da API,
o adaptador da operación, o caso de uso real e un único límite contra fontes
deterministas en memoria, sen repetir as probas dos adaptadores de cada
fonte. Comproban que chegan a quen chama, sen caché e cun só rexistro, a
busca sen coincidencias, a que deixa fóra unha clase excluída, a lectura
fallida ou sen cruce, máis de dez resultados admisibles, o éxito parcial e a
fonte non dispoñible. As peticións non válidas rexéitanse antes de pedir
nada, e nin elas, nin as causas hostís dunha fonte nin un resultado imposible
de presentar deixan o texto, identificadores, coordenadas ou URL nas
respostas nin nos rexistros. Quen abandona a petición non recibe nada e quen
esgota o seu prazo recibe o 500 xenérico, nunca a resposta tardía. Copias da
mesma busca compostas en dous servidores comparten as catro prazas: a quinta
busca recibe `busy` sen facer ningunha petición, unha cancelada conserva a
súa praza ata que remata o seu traballo e despois todas as prazas se volven
usar. Estas probas non cobren os provedores reais, a activación na
aplicación, a resolución por HTTP nin ningunha interface ou navegador.

As probas da resolución composta fan o mesmo coas dúas fontes: cada
resolución fai exactamente unha petición, ou ningunha se a selección non é
válida, distingue un elemento ausente ou inutilizable dun fallo da fonte e
rexeita unha clase oficial do NGBE que deixou de admitirse e o marcador 0,0.
Os identificadores, nomes, coordenadas, corpos e URL hostís non chegan aos
erros nin aos rexistros, as peticións só levan a identidade fixa e ningún
outro texto da fonte, como o enderezo ou o municipio, substitúe un nome
oficial ausente.

As probas da aplicación completa percorren o ensamblado de produción e os
clientes reais contra respostas locais, sen rede. Unha busca ofrece unha
poboación e un nome do NGBE, e reenviar cada un tal como chegou resólveo cunha
soa petición. Comproban cada resultado da resolución e o contrato publicado das
respostas; que unha resposta tardía nunca chega a quen xa rematou; que buscas e
resolucións compiten polas mesmas catro prazas, que quedan libres ao rematar; e
que ás fontes só lles chega a identidade fixa, nunca as cabeceiras, a dirección
nin as credenciais de quen consulta. Estas operacións non fan ningunha petición
ao provedor meteorolóxico nin abren conexións coa base de datos, onde está o
arquivo da predición, de modo que seguen respondendo aínda que a consulta
meteorolóxica non poida facerse. Non se contacta ningún servizo real
nin se cobre ningunha interface: isto proba a operación da aplicación, non a
dispoñibilidade das fontes nin o despregamento.

As probas usan respostas locais construídas a partir de mostras públicas
obtidas o 2 de novembro de 2026: de CartoCiudad para «San Martiño», «Monte
Pindo» e «Santiago de Compostela», e do NGBE para os elementos 55117 e 57145
e o identificador inexistente 0. O nome do elemento 57145 tómase do enderezo
do seu candidato, e as variacións sintéticas (outra clase, outro punto ou
outro identificador) márcanse como tales. A resolución da poboación 1200004099
(San Martiño, Baños de Molgas) segue a mostra pública de `find` obtida o 3 de
novembro de 2026, na que un identificador inexistente e un tipo distinto
responderon 204. Son observacións datadas, non unha
garantía do formato nin da dispoñibilidade do servizo.

Volver ás [explicacións](README.md).
