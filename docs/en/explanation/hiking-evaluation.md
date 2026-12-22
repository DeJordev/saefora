# Hiking condition evaluation

[Galego](../../explanation/hiking-evaluation.md)

Sae Fora interprets forecasts using the visible `hiking-v1` policy. A favorable rating does not guarantee the weather or certify that a trail or activity is safe: it only rates the forecast, never trail conditions.

## Candidate windows and inputs

A **candidate window** starts on a whole UTC hour (the first one at or after consultation time) and lasts 1 to 12 full hours. Following windows advance hourly while their end stays within the last instant carrying a numeric value. Every candidate window gets a category; only a favorable one is an **activity window**.

If no numeric value exists from the first candidate start, the empty result carries `no_horizon`. If values exist but end before the requested duration fits, it carries `horizon_shorter_than_duration`.

For a window `[S, E]`, each evaluation point is checked for temperature, mean wind speed, and snow level from `S` through `E` (inclusive). Precipitation at each timestamp represents the prior hour's accumulation, so it is checked from `S+1 h` through `E`. Daylight uses sunrise and sunset on the UTC date of `S`. The full window is checked across every point without simulating movement along a trail.

An evaluation accepts 1 to 5 **evaluation points**. Multiple points can share one monitored forecast target (its series is read once), while keeping their own position, altitude, and evidence: absences, limiting conditions, and snow warnings always identify the original point, and two points sharing a target at different altitudes can get different snow warnings. The cap of five counts points, not distinct targets.

## `hiking-v1` thresholds

Lower bounds of each range are inclusive. Categories are `favorable`, `mixed`, and `unfavorable`.

| Indicator | Favorable | Mixed | Unfavorable |
|---|---|---|---|
| Prior-hour precipitation (`precipitation`) | < 0.2 mm | ≥ 0.2 and < 2 mm | ≥ 2 mm |
| Mean wind (`wind`) | < 20 km/h | ≥ 20 and < 35 km/h | ≥ 35 km/h |
| Air temperature (`temperature`) | ≥ 5 and < 25 °C | ≥ 0 and < 5 °C, or ≥ 25 and < 30 °C | < 0 or ≥ 30 °C |

Wind speed arrives in m/s: it is multiplied by `3.6` and rounded to `0.1 km/h` before comparison. Wind direction can accompany a limiting observation without changing the category. Wind gusts are not included in this policy.

Daylight (`daylight`) is favorable when `S` is at or after sunrise and `E` is at or before sunset. It is mixed when outside that span yet `S` is no earlier than 30 minutes before sunrise and `E` is no later than 30 minutes after sunset. Outside those margins (or if the window crosses into the next UTC date) it is unfavorable.

## Category precedence and result codes

Each indicator is scored across its points and timestamps:

- Any known unfavorable reading wins even if other values are missing.
- Without unfavorable readings, a missing required value marks the indicator `incomplete` (since it could change the category), while keeping the worst known category and observation.
- Without absences, `mixed` wins over `favorable`.

The overall window category follows the same order: `unfavorable`, `incomplete`, `mixed`, `favorable`.

A mixed or unfavorable window's primary **limiting condition** picks an observation matching the overall category by earliest timestamp, then indicator order (`precipitation`, `wind`, `temperature`, `daylight`), then point order. Each indicator also keeps its own worst observation so ties stay visible. Favorable and incomplete windows have no primary limiting condition. Daylight points to `S` if the start breaks the bound, or `E` otherwise (including crossing into the next UTC date).

Absences name the indicator, point, and expected instant (or solar date) plus their cause (`source_absent`, `target_error`, `normalization_rejected`, `unprocessed`, `attempt_failed`, `not_attempted`, or `missing`). Absences never mean zero or bad weather.

Snow level (`snow_level`) is optional: readings and absences stay visible without creating a fifth indicator or making a window incomplete. `snow_level_near_point` triggers when a reading is strictly below a point's known altitude plus 200 m (reporting the first matching point/instant and lowest level; omitted when altitude is unknown). `stale_run` fires once per result when the model run is older than 36 hours, even with zero windows. Warnings never change categories.

## Result codes

| Code | Meaning |
|---|---|
| `hiking-v1` | Policy version applied. |
| `favorable`, `mixed`, `unfavorable`, `incomplete` | Possible categories. |
| `precipitation`, `wind`, `temperature`, `daylight` | The four condition indicators. |
| `snow_level` | Optional snow level (not a categorized indicator). |
| `no_horizon` | No numeric values from the first candidate start. |
| `horizon_shorter_than_duration` | Horizon exists, but the requested duration does not fit. |
| `source_absent` | Provider did not return the expected value. |
| `target_error` | Provider returned an error for the point. |
| `normalization_rejected` | Value failed normalization rules. |
| `unprocessed` | Attempt ended before normalizing the value. |
| `attempt_failed` | No recorded attempt for the point succeeded. |
| `not_attempted` | No pass included the point. |
| `missing` | Expected value absent with no explicit cause. |
| `snow_level_near_point` | Snow level close to a point's altitude. |
| `stale_run` | Model run older than 36 hours. |

These codes describe model estimates, never weather or safety guarantees.

## Policy explanation on the web

The web app reads thresholds from a single presentation file shared by routes and locations, `web/app/hikingevaluation/methodology-policy.ts` (descriptive only, never evaluates windows). `internal/hiking/windows/methodology_contract_test.go` checks its version, thresholds, wind conversion/rounding, and daylight margin against the evaluator constants and fails on drift. If a response reports an unknown version, the UI displays that identifier without attaching `hiking-v1` rules.

Back to [explanations](README.md).
