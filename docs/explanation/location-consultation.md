# Consulta dunha localización

A consulta dunha localización valora as condicións para o sendeirismo nun
único punto de Galicia, sen asocialo a unha ruta. Esta etapa publica só a
entrada en galego, `/localizacions/`: explica o servizo e a metodoloxía, pero
aínda non ofrece campos de coordenadas, busca por nome nin mapa.

## Que se valora

O punto é o único punto de avaliación. As xanelas candidatas duran dúas,
catro ou seis horas dentro do horizonte da predición e valóranse coa mesma
política de sendeirismo que as rutas, descrita en
[Valoración do sendeirismo](hiking-evaluation.md): precipitación, vento,
temperatura e luz diúrna, coa condición menos favorable como limitante. Se
falta un dato que podería cambiar a categoría, a valoración queda incompleta.

A consulta é puntual: o punto non se engade ao arquivo meteorolóxico, non
crea un obxectivo de predición monitorizado e non se asocia a quen o consulta.
Só se conservan os datos técnicos da [caché puntual](point-cache-and-privacy.md).

## Límites

- A predición é unha estimación con incerteza, non unha observación. Unha
  categoría favorable non garante o tempo futuro nin certifica que a
  actividade sexa segura nin que o lugar sexa practicable.
- Non se pide nin se obtén a altitude do punto, polo que non se compara a
  cota de neve con ela. Que non haxa aviso de neve non significa que non haxa
  neve.

## Páxina estática

A páxina prerenderízase de forma explícita. Sen JavaScript mostra o título, a
navegación entre Rutas e Localizacións, a explicación, a metodoloxía e un
aviso `<noscript>` de que a consulta necesita JavaScript; non hai ningún
formulario que pareza funcionar sen el. A portada segue levando ao catálogo
de rutas.

A cabeceira declara `lang="gl"`, a URL canónica
`https://saefora.com/localizacions/` e a alternativa en castelán
`https://saefora.com/es/localizaciones/`, que se publicará nunha etapa
posterior; mentres tanto non hai ningunha ligazón visible a ela. Tamén emite
`<meta name="referrer" content="same-origin">`, para que as consultas futuras,
que levarán coordenadas, non envíen o seu camiño a outros orixes.
