# Normalización de MeteoSIX

O adaptador acepta a serie WRF de malla `1km` e traduce os campos orixinais
ás [variables canónicas](../reference/weather-variables.md). Por exemplo,
o módulo do vento pasa de km/h a m/s. Cada valor conserva nome e versión do
campo de orixe, modelo, malla e punto efectivo: este pode ser distinto do
punto solicitado por como a fonte resolve a súa grella.

Un elemento mal formado crea, cando se pode identificar, unha ausencia con
causa `normalization_rejected`; non invalida automaticamente os seus irmáns.
Un erro localizado de coordenada ou a falta dun valor tamén se representa
mediante unha ausencia. Unha resposta estruturalmente inutilizable fai fallar
o lote; nunca se transforma un dato dubidoso nun cero meteorolóxico.

Os instantes solares de saída, mediodía e posta do sol, e a duración do día,
teñen procedencia propia e data civil. Non se presentan como variables dunha
execución WRF. O [esquema](../reference/schema.md) separa ambas as familias.
