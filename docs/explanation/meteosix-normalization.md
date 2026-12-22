# Normalización de MeteoSIX

[English](../en/explanation/meteosix-normalization.md)

O adaptador acepta a serie WRF `1km` e converte os campos orixinais ás [variables canónicas](../reference/weather-variables.md) (por exemplo, vento de km/h a m/s). Cada valor conserva o nome e versión do campo da fonte, o modelo, a malla e o punto efectivo, que pode diferir do solicitado segundo a grella da fonte.

Un dato mal formado que se pode identificar vira nunha ausencia `normalization_rejected` sen tombar os seus irmáns; a falta de dato ou o erro de coordenada tamén se gardan como ausencias. Só unha resposta estruturalmente inutilizable fai fallar o lote. Nunca convertemos un dato dubidoso en cero.

A saída, mediodía, posta do sol e duración do día teñen procedencia propia e data civil; non son variables WRF. O [esquema](../reference/schema.md) mantenas separadas.
