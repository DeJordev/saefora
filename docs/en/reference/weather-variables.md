# Canonical weather variables

[Galego](../../reference/weather-variables.md)

The MeteoSIX adapter accepts these fields from the WRF `1km` forecast. The canonical column is what gets stored in the archive; provenance also keeps the original source field name and contract version.

| Source field | Canonical variable | Stored unit |
|---|---|---|
| `temperature` | `air_temperature` | `degrees_celsius` (°C) |
| `precipitation_amount` | `hourly_precipitation` | `millimetres` (mm) |
| `wind` speed | `wind_speed` | `metres_per_second` (m/s) |
| `wind` direction | `wind_direction` | `degrees` (°) |
| `relative_humidity` | `relative_humidity` | `percent` (%) |
| `cloud_area_fraction` | `cloud_cover` | `percent` (%) |
| `air_pressure_at_sea_level` | `sea_level_pressure` | `hectopascals` (hPa) |
| `snow_level` | `snow_level` | `metres` (m) |

Wind speed is converted from km/h to m/s by dividing by `3.6`. `sky_state` is stored as a categorical code in `forecast_sky_conditions`, not as a numeric value or a ninth canonical variable. Solar data uses its own tables and provenance and is not part of a WRF run. Missing values are recorded in the absences table along with their cause; see [controlled values](schema.md#controlled-values).

Back to the [reference index](README.md).
