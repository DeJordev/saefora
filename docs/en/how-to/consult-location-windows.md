# Check weather windows for a point

[Galego](../../how-to/consult-location-windows.md)

Explains how to check 2-, 4-, or 6-hour hiking windows for any point in Galicia (entered as coordinates, picked from a place name, or clicked on the map) with no account required. Available in all five languages (`gl`, `es`, `en`, `fr`, `de`).

Evaluations interpret forecasts (estimates with uncertainty, not observations) and never certify safety or access. Full rules live in [Location consultation](../explanation/location-consultation.md).

## 1. Open the page and search by name

Visit `/en/locations/` (`en`), `/localizacions/` (`gl`), `/es/localizaciones/` (`es`), `/fr/lieux/` (`fr`), or `/de/orte/` (`de`). The form requires JavaScript; the four informational pages (Methodology, Sources and licenses, Privacy and terms, Service status) remain readable without JavaScript in all five languages.

Typing in "Search a place by name" sends nothing. Pressing "Search" or Enter queries CartoCiudad through Sae Fora's server and lists up to 10 candidates (populations or NGBE features). Picking one resolves its representative point and fills both coordinate inputs **without fetching weather or checking Galicia**. Editing the fields or searching again clears the chosen name.

## 2. Enter coordinates and confirm

Enter "Latitude" and "Longitude" in WGS 84 decimal degrees (dot or comma, e.g. `42.8806` and `-8.5457`; no DMS or altitude). Click "Consult point" or press Enter. Axes are never swapped and signs are never flipped.

## 3. Pick duration and read results

"Window duration" offers 2, 4, or 6 hours (default 2). Changing it before confirming triggers no call; after confirming, it re-queries the confirmed point and cancels any in-flight request.

"Day slots" shows one day at a time in Galicia local time (UTC offset beside the buttons; per-row offsets appear on DST transition days). Two or more consecutive no-daylight slots collapse together. Select any row or timeline bar to inspect the four indicators (`2 × 2`) without extra requests. Snow level appears separately with no altitude warning since altitude is not entered.

Accepted results offer **Refresh**, keeping the prior result labeled while loading or after temporary failures (`busy`, `eligibility_unavailable`, network, or `temporary_failure`).

## 4. Empty results and errors

| Message | Meaning | Refresh | Retry |
|---|---|---|---|
| No forecast yet for this point | No usable forecast run. | Yes | No |
| Forecast covers past hours only | Current horizon expired. | Yes | No |
| Horizon too short for full duration | Remaining forecast is shorter than 2, 4, or 6 h. | Yes | No |
| Point is outside Galicia | Outside the official boundary. | No | No |
| Request not accepted | Server rejected the payload. | No | No |
| Forecast temporarily unavailable | Transient evaluation failure. | No | Yes |
| Could not verify Galicia boundary | Eligibility check failed. | No | Yes |
| Service busy | Too many concurrent requests. | No | Yes |
| Connection, parse, or timeout error | Network error, bad response, or > 10 s. | No | Yes |

There are no automatic retries or browser storage (apart from the manual theme preference in `localStorage`).

## 5. Share and reopen links

Selections live in the URL fragment (after `#`, never sent to the server), e.g. `/en/locations/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22`. Opening or reloading fetches the forecast available right then. Confirming adds a history entry (`pushState`); changing duration or day replaces it (`replaceState`). Invalid values are cleaned in place with a notice.

"Copy link" copies coordinates, duration, language, and displayed day (never drafts or results). If clipboard access fails or takes over 3 seconds, a read-only input appears for manual copying.

## 6. Prepare a point on the map

"Point map" loads on open using IGN tiles (receiving your IP and viewed area). The legend distinguishes the solid circle (confirmed point) from the dashed hollow square (valid draft in the fields) by shape. Clicking or tapping the map (a tap waits 0.5 s to distinguish double-tap) fills the coordinate inputs without confirming, checking Galicia, or moving focus. "Hide map" and "Retry map" leave text and coordinate lookup working.

## 7. Historical observations and privacy

After confirming, "Historical observations" opens the station picker without sending your coordinates (see [historical observations](consult-observations.md)).

- Exact coordinates are never stored in the database or logs: only the 500 m cell technical cache is used ([point-query cache](../explanation/point-cache-and-privacy.md)).
- Search text goes to CartoCiudad through the server; NGBE receives IDs only. Aggregate logs exclude query text and individual results.
- Attribution: MeteoGalicia (MeteoSIX), CartoCiudad (CC BY 4.0, scne.es), NGBE Continua (CC BY 4.0, ign.es), and IGN cartography (CC BY 4.0, scne.es).

Details live in [Location consultation](../explanation/location-consultation.md) and [Geographic name search](../explanation/geographic-name-search.md).
