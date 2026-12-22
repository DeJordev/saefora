# Browse historical observations

[Galego](../../how-to/consult-observations.md)

Open `/en/observations/` (`en`), `/observacions/` (`gl`), `/es/observaciones/` (`es`), `/fr/observations/` (`fr`), or `/de/beobachtungen/` (`de`). Without `station` or `date` in the URL, the page opens `Santiago-EOAS` (or the first archived station if missing) on its latest archived day. Filter by station name, pick a UTC date inside the archived range, and click "Consult". Observations are independent of forecasts and hiking evaluations.

"Nearest station" asks the browser for your location only when clicked, using it locally to pick the closest archived station without sending or storing it in Sae Fora.

## From a route or location

- **From a route:** pick a representative point. When altitude is known, the page suggests the nearest station within `≤ 10 km` and `≤ 200 m` elevation difference (you can choose any qualifying station).
- **From a location (or when altitude is missing / no station qualifies):** use the direct picker.

All three paths open the same record for a given `station` and `date`.

## Daily summary and hourly detail

The summary shows min/max temperature, total precipitation, and max wind gust (zero is a valid reading; "No reading" marks a gap), plus quality flags (original valid vs. interpolated). "Archive coverage" lists first date, last date, and day count per variable with sortable columns.

Hourly detail loads when a day opens: a chart per variable (separating original and interpolated readings without bridging gaps) and a table in Galicia local time with UTC offsets (one note states values are original valid unless labeled otherwise). Each archive day runs from `01:00` UTC through `00:00` UTC the next day (inclusive). Search, sort, and paginate the hourly table. If hourly loading fails, the daily summary stays readable with a retry button.

## Year-over-year comparison

Open "Interannual comparison and seasonal context" and choose a variable (synced with the hourly tab when available). It compares the exact calendar date plus a `±15`-day seasonal window (Feb 29 centers on Feb 28 in non-leap years; the queried year is excluded).

Only original valid readings count. The chart plots the annual series, seasonal band, and (when at least 3 years contribute) the median of annual medians.

See the [historical observations API reference](../reference/http-api.md#historical-observations) for exact limits and responses.

Back to [how-to guides](README.md).
