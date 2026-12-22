# Location consultation

[Galego](../../explanation/location-consultation.md)

This page evaluates hiking conditions for any single point in Galicia without tying it to a route. Published in all five languages (`/localizacions/`, `/es/localizaciones/`, `/en/locations/`, `/fr/lieux/`, and `/de/orte/`), it explains the service and methodology and, with JavaScript, queries 2-, 4-, or 6-hour windows from coordinates, name search, or an optional map click.

## What is evaluated and limits

The confirmed point is the only evaluation point, using the same `hiking-v1` policy as routes (see [hiking evaluation](hiking-evaluation.md)). It creates no monitored target and never stores the coordinate; only the technical [point-query cache](point-cache-and-privacy.md) is written.

- Forecasts carry uncertainty: a favorable window never guarantees weather, safety, or access.
- Altitude is not requested, so `snow_level_near_point` warnings never trigger (no warning does not mean no snow).
- Forecasts come from the center of the containing 500 m cell (up to ~354 m away), and each variable may report its own effective coordinate ([geographic provenance](#geographic-provenance)). Headers round to 4 decimals for display only.

## Name search and chosen point

`LocationSearch.vue` is a sibling form (never nested) that sends `POST /api/v1/geographic-name-searches` same-origin with the query in the JSON body only. `useLocationNameSearch` revokes authority before canceling on edit, resubmit, language switch, or unmount. Search state never clears the displayed weather result.

Picking a candidate sends only source and ID to `POST /api/v1/geographic-name-resolutions`. `useLocationNameResolution` and `useLocationNamedPoint` write both coordinate fields only on success (no weather call, Galicia check, or URL write). The name is review metadata only: cleared on field edit, new search, history traversal, language switch, or unmount, and never written to the URL, history, or copied link. Temporary failures support retry; coordinates are never guessed.

## Coordinates, request, and refresh

Fields take WGS 84 decimal degrees (dot or comma, optional `-`, 1–3 integer digits, 1–15 decimals; range checked on exact digits, never swapping axes or flipping sign). `useLocationCoordinateEntry` reports `empty`, `malformed`, or `out_of_range` and focuses the first invalid input.

Confirming sends `POST /api/v1/location-evaluations` (2, 4, or 6 h; 10 s client timeout over the 8 s server budget, no auto-retry or browser storage). One consultation is active at a time: confirming a new point or switching duration clears the previous result and revokes its authority before canceling.

The latest accepted result (even with zero windows) offers **Refresh**: it keeps the prior result labeled while loading or after temporary failures (`busy`, `eligibility_unavailable`, network, or `temporary_failure`), swaps atomically on acceptance, and clears it on `outside_galicia` or `invalid_request`. Responses are validated as a whole (point, duration, `pointOrder: 1`, indicators, absences, snow, warnings); any mismatch fails cleanly without partial lists.

## Shareable links and copy

Selections live in the URL fragment (never sent to the server or in `Referer`), e.g. `/en/locations/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22`. `navigation-query.ts` and `useLocationLink.ts` validate each field independently, repair invalid entries via `replaceState` while keeping foreign entries, and fetch on open:

- Confirming a point calls `pushState` without `date`.
- Changing duration or picking a day calls `replaceState`.
- Back/Forward reopen each entry and fetch the forecast available right then.

"Copy link" copies only coordinates, duration, language, and displayed day (never drafts or results). If the clipboard is unavailable or takes over 3 seconds, a read-only input lets users copy manually.

## Days, conditions, and policy

`LocationCandidateDays.vue` and `CandidateConditions.vue` reuse the shared `hikingevaluation/` components (`Europe/Madrid` start dates, `aria-pressed`, local times with UTC offset, native `<details>` closed by default). Day selection belongs to the confirmed point: same point retains the day if still available; another point resets to the first day.

## Geographic provenance

`LocationProvenance.vue` distinguishes chosen coordinate, 500 m cell center, and per-variable effective coordinates (warning if any falls outside Galicia). `LocationMethodology.vue` names the applied policy version and discloses `methodology-policy.ts` thresholds (never attributing `hiking-v1` rules to unknown versions).

## Optional map

`LocationMap.vue` loads after hydration using `routeMapStyleUrl` (see [route cartography](route-cartography.md)), sending no `Referer` or site cookies to IGN. It separates the confirmed marker from the dashed square marking a valid draft (both decorative, non-draggable). Only confirmed changes recenter; clicking or tapping prepares coordinates in the fields without confirming, moving focus, or clearing current results. Failures show "Retry map" while keeping search and coordinates usable.

## Static pages

All five entry pages prerender without active forms until hydration (`<noscript>` explains JavaScript is required). They share `site-head.ts` (canonical, `hreflang` for `gl`/`es`/`en`/`fr`/`de` plus `x-default`, `same-origin` referrer), and `print.css` hides controls and map when printing while keeping the result and windows. The header language switcher preserves query and fragment after hydration.

| Entry | `lang` | Canonical | Alternates (`hreflang`) |
|---|---|---|---|
| `/localizacions/` | `gl` | `https://saefora.com/localizacions/` | `gl`, `es`, `en`, `fr`, `de`, and `x-default` (`gl`) |
| `/es/localizaciones/` | `es` | `https://saefora.com/es/localizaciones/` | `gl`, `es`, `en`, `fr`, `de`, and `x-default` (`gl`) |
| `/en/locations/` | `en` | `https://saefora.com/en/locations/` | `gl`, `es`, `en`, `fr`, `de`, and `x-default` (`gl`) |
| `/fr/lieux/` | `fr` | `https://saefora.com/fr/lieux/` | `gl`, `es`, `en`, `fr`, `de`, and `x-default` (`gl`) |
| `/de/orte/` | `de` | `https://saefora.com/de/orte/` | `gl`, `es`, `en`, `fr`, `de`, and `x-default` (`gl`) |

`npm --prefix web run verify-static` checks metadata, copy, chrome, and pre-hydration markup across all five entries.

Back to [explanations](README.md).
