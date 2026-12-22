# Variables meteorolóxicas canónicas

[English](../en/reference/weather-variables.md)

O adaptador MeteoSIX acepta estes campos da predición WRF `1km`. A columna canónica é o nome gardado no arquivo; a procedencia conserva tamén o nome orixinal do campo e a versión do contrato da fonte.

| Campo da fonte | Variable canónica | Unidade gardada |
|---|---|---|
| `temperature` | `air_temperature` | `degrees_celsius` (°C) |
| `precipitation_amount` | `hourly_precipitation` | `millimetres` (mm) |
| `wind` módulo | `wind_speed` | `metres_per_second` (m/s) |
| `wind` dirección | `wind_direction` | `degrees` (°) |
| `relative_humidity` | `relative_humidity` | `percent` (%) |
| `cloud_area_fraction` | `cloud_cover` | `percent` (%) |
| `air_pressure_at_sea_level` | `sea_level_pressure` | `hectopascals` (hPa) |
| `snow_level` | `snow_level` | `metres` (m) |

O módulo do vento convértese de km/h a m/s dividindo entre `3.6`. `sky_state` gárdase como código categórico en `forecast_sky_conditions`, non como número nin como novena variable canónica. A información solar ten táboas e procedencia propias e non forma parte dunha execución WRF. Os valores ausentes van á táboa de ausencias coa súa causa; consulta o [esquema](schema.md#valores-controlados).
