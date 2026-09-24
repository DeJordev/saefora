# Variables meteorolóxicas canónicas

O adaptador MeteoSIX acepta estes campos da predición WRF `1km`. A columna
canónica é a identidade gardada no arquivo; a procedencia conserva tamén o
nome do campo orixinal e a versión do contrato da fonte.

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

O módulo do vento convértese de km/h a m/s dividindo entre `3.6`. `sky_state`
gárdase como código categórico en `forecast_sky_conditions`, non como valor
numérico nin como unha novena variable canónica. A información solar ten
táboas e procedencia propias e non pertence a unha execución WRF. Un valor
ausente gárdase na táboa de ausencias coa súa causa; véxase o
[esquema](schema.md#valores-controlados).
