# Consultar observacións históricas

[English](../en/how-to/consult-observations.md)

Abre `/observacions/` (`gl`), `/es/observaciones/` (`es`), `/en/observations/` (`en`), `/fr/observations/` (`fr`) ou `/de/beobachtungen/` (`de`). Sen estación nin data na URL, ábrese `Santiago-EOAS` (ou a primeira estación arquivada se falta) no seu último día dispoñible. Para cambiar, filtra polo nome da estación, elixe unha data UTC dentro do intervalo arquivado e preme «Consultar». As observacións son independentes da predición e da valoración das xanelas.

«Estación máis próxima» pide a túa posición só ao premelo e nunca a garda nin a envía a Sae Fora (se o navegador a nega, mantense a estación actual cun aviso).

## Desde unha ruta ou localización

- **Desde unha ruta:** elixe un punto representativo. Se ten altitude, suxírese a estación máis próxima a `≤ 10 km` e `≤ 200 m` de diferenza de cota (podes escoller calquera que cumpra ambos límites).
- **Desde unha localización (ou se falta cota/estación elixible):** abre o selector directo.

Para a mesma estación e data, as tres entradas abren o mesmo rexistro (`station` e `date` na URL).

## Ler o resumo e o detalle horario

O resumo mostra mínima e máxima de temperatura, precipitación acumulada e racha máxima (un cero é medida; «Sen medida» é un oco), indicando se o valor é orixinal válido ou interpolado. «Cobertura do arquivo» mostra por magnitude o primeiro día, o último e cantos días teñen dato, con ordenación por columna.

O detalle horario carga ao abrir o día: gráfica por magnitude (separando orixinais e interpolados, sen unir ocos) e táboa en hora de Galicia co desfase UTC (unha nota xeral indica que son orixinais válidos salvo etiqueta contraria). O día abrangue de `01:00` UTC a `00:00` UTC do día seguinte (incluídas). Podes buscar, ordenar e paxinar a táboa horaria. Se faltan horas ou fallan, o resumo segue visible cun botón de reintento.

## Comparar outros anos

Abre «Comparación interanual e contexto estacional» e escolle a variable (sincronizada coa pestana horaria se existe alí). Compara a mesma data de calendario e unha xanela de `±15` días arredor (o 29 de febreiro céntrase no 28 nos anos non bisestos; exclúese o ano consultado).

Só contan valores orixinais válidos. A gráfica mostra a serie anual, a banda estacional e, cando contribúen polo menos 3 anos, a mediana das medianas anuais.

Consulta a [API de observacións](../reference/http-api.md#observacións-históricas) para ver estados e límites.
