# Datos de proba da Xunta de Galicia

`xunta-0049.kmz` é o ficheiro distribuído por [Abert@s para o conxunto
0049, Ruta do Camiño Inglés](https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0049/ruta-del-camino-ingles).
O ficheiro recuperouse o 23/11/2026 e conserva os bytes orixinais.
O provedor describe a ruta como non oficial. A etapa clasifícase como
turística.

Autor dos datos: Turismo de Galicia. [Fonte dos datos: Xunta de
Galicia](https://abertos.xunta.gal). Licenza [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).
A cabeceira `Last-Modified` da distribución daba o 26/10/2020.

SHA-256: `a3fc605ed8133cb3aff93a951452d05854083a6cd7bae51403911b38340e2853`.

`xunta-0049.html` é unha mostra reducida da [ficha de Abert@s do conxunto
0049](https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0049/ruta-del-camino-ingles),
arquivada o 23/11/2026. Conserva a descrición co inventario de etapas e os
campos de autoría, licenza e actualización. O resto da páxina omitiuse.
As probas reproducen a redirección da descarga ao ficheiro `CIN.kmz` de
`www.caminodesantiago.gal` e a súa cabeceira `Last-Modified`.

SHA-256 da mostra HTML: `a5545bc3a593caaa256539df56b4a3b7042019a07c143b9e6c695e1078ce9f7b`.

`xunta-0004.kmz` e `xunta-0076.kmz` son os ficheiros distribuídos por
Abert@s para os conxuntos [0004, Ruta do Camiño
Francés](https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0004/ruta-camino-frances)
e [0076, Ruta do Camiño
Primitivo](https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0076/ruta-camino-primitivo).
Recuperáronse o 23/11/2026, conservan os bytes orixinais e coincidían byte a
byte cos descargados o 10/12/2026. Teñen o mesmo autor, licenza e
cualificación de ruta non oficial que o conxunto 0049. As súas cabeceiras
`Last-Modified` daban o 28/10/2020 e o 14/03/2022.

SHA-256 de `xunta-0004.kmz`: `48c650f78de820cc7acc56028b9d68b0fe291b18030d8a67dc0135e252162cb1`.

SHA-256 de `xunta-0076.kmz`: `d6ad2e10317ba331a081be5636f47c2b4fbcdcd1dbd4a855b6d716b91ad2831a`.

## Lonxitudes oficiais

Unha etapa ensamblada só se publica se a súa lonxitude está entre o 85 % e
o 115 %, ambos incluídos, da lonxitude oficial que Turismo de Galicia
publica para ela en [caminodesantiago.gal](https://www.caminodesantiago.gal/gl/planifica/as-rutas).
As cifras consultáronse o 16/12/2026 na páxina de cada etapa e quedan
fixadas en `lengths.go`. Unha etapa sen cifra única fixada omítese como
`unverified_length`; unha fóra da banda, como `length_out_of_range`.

A banda detecta os prefixos truncados: algúns KMZ gardan o último tramo
dunha etapa nun subcartafol de alternativas que o ensamblado non le. Así,
`0076/e02` remata en O Cádavo e mide o 61,45 % da cifra oficial, e
`0076/e08` remata no Monte do Gozo e mide o 77,22 %. As etapas completas
das distribucións consultadas quedan entre o 94,51 % e o 104,10 %.

Nas etapas `0255/e03a` e `0255/e06a` a cifra é a dun tramo único que a
páxina da etapa publica coa súa propia lonxitude: Olveiroa–Hospital, 5 km,
e Fisterra–Faro de Fisterra, 3,3 km.

| Etapa | Ensamblada | Oficial | Proporción | Fonte |
|---|---|---|---|---|
| `0004/e02` Triacastela–Sarria por Samos | 25 027 m | 25,1 km | 99,71 % | [páxina](https://www.caminodesantiago.gal/gl/planifica/as-rutas/camino-frances/etapa-triacastela-sarria-por-samos?vid=V2) |
| `0004/e04` Portomarín–Palas de Rei | 25 012 m | 25,1 km | 99,65 % | [páxina](https://www.caminodesantiago.gal/gl/planifica/as-rutas/camino-frances/etapa-portomarin-palas-de-rei?vid=V1) |
| `0004/e05` Palas de Rei–Melide | 14 624 m | 14,6 km | 100,17 % | [páxina](https://www.caminodesantiago.gal/gl/planifica/as-rutas/camino-frances/etapa-palas-de-rei-melide?vid=V1) |
| `0049/e05` Sigüeiro–Santiago | 16 139 m | 16,1 km | 100,24 % | [páxina](https://www.caminodesantiago.gal/gl/planifica/as-rutas/camino-ingles/etapa-sigueiro-santiago-de-compostela?vid=V1) |
| `0076/e02` Paradavella–Castroverde | 12 168 m | 19,8 km | 61,45 % | [páxina](https://www.caminodesantiago.gal/gl/planifica/as-rutas/camino-primitivo/etapa-paradavella-castroverde?vid=V1) |
| `0076/e05` San Romao da Retorta–Melide | 28 420 m | 28,4 km | 100,07 % | [páxina](https://www.caminodesantiago.gal/gl/planifica/as-rutas/camino-primitivo/etapa-san-romao-da-retorta-melide?vid=V1) |
| `0076/e08` Arca–Santiago | 15 598 m | 20,2 km | 77,22 % | [páxina](https://www.caminodesantiago.gal/gl/planifica/as-rutas/camino-primitivo/etapa-arca-santiago-de-compostela?vid=V1) |
