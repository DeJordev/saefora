# Modelo de datos da predición

[English](../en/explanation/forecast-model.md)

Un **obxectivo de predición** é unha coordenada que se consulta de forma continuada. `forecast_target_revisions` garda cada coordenada exacta unha vez; `forecast_target_references` rexistra que orixe a usa e durante que período. Varias referencias poden compartir a mesma revisión. Se cambia a coordenada, péchase a asociación anterior e ábrese outra: os datos xa arquivados seguen ligados ao punto que se pediu entón.

Cada valor numérico e cada estado do ceo gardan modelo, malla, instante da execución e instante válido, máis o campo orixinal e o punto efectivo devolto pola fonte. As ausencias son filas coa súa causa, nunca ceros nin mal tempo. A información solar vai por data civil e coordenada, fóra das execucións WRF.

`forecast_runs` identifica cada execución por modelo, malla e instante. A **observada** máis recente pode vir dunha sincronización ou dunha consulta puntual; a **promovida** avanza só cando a sincronización intenta todos os obxectivos activos ao comezo da pasada. `forecast_archive_gaps` anota os saltos entre execucións observadas sen supoñer a causa. Se unha execución é parcial, os seus ocos quedan visibles: ningunha lectura os enche con outra execución ou malla.

Os [diagramas do esquema](../reference/schema.md) mostran as relacións e as restricións SQL.
