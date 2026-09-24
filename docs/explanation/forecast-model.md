# Modelo de datos da predición

Un **obxectivo de predición** é unha coordenada solicitada que se consulta de
forma continuada. `forecast_target_revisions` conserva a identidade dunha
coordenada exacta; `forecast_target_references` indica que orixe a utiliza e
durante que intervalo. Varias referencias poden compartir a mesma revisión.
Un cambio de coordenada pecha a asociación anterior e abre outra: os datos
arquivados seguen atribuídos ao punto que se pediu daquela.

Cada valor numérico e cada estado do ceo conserva modelo, malla, instante da
execución e instante válido, ademais do campo orixinal e do punto efectivo
devolto pola fonte. Unha ausencia é unha fila con causa, non un valor cero nin
unha condición desfavorable. A información solar gárdase por día civil e
coordenada, fóra das execucións WRF.

`forecast_runs` identifica unha execución por modelo, malla e instante. A
**execución observada** máis recente pode proceder dunha sincronización ou
dunha consulta puntual; a **promovida** é a que a sincronización completou
tras intentar todos os obxectivos activos ao comezo da pasada. O arquivo
permite comparar execucións ao longo do tempo. `forecast_archive_gaps`
identifica saltos na cadencia entre execucións observadas, sen inventar a súa
causa. Unha execución parcial conserva os seus ocos; ningunha lectura debe
completalos silenciosamente con outra execución ou malla.

Os [ERD](../reference/schema.md) mostran as relacións físicas e as
restricións SQL.
