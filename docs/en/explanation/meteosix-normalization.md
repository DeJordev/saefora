# MeteoSIX normalization

[Galego](../../explanation/meteosix-normalization.md)

The adapter accepts the `1km` WRF series and maps source fields to [canonical weather variables](../reference/weather-variables.md) (for example, converting wind speed from km/h to m/s). Every stored value keeps the source field name and version, model, grid, and effective coordinate, which may differ from the requested point depending on how the provider snaps to its grid.

When an individual bad item can be identified, it becomes a `normalization_rejected` absence without dropping valid sibling values. Missing values and localized coordinate errors become absences too. Only a structurally broken response fails the batch. Doubtful values are never turned into zero.

Sunrise, solar noon, sunset, and day length carry their own provenance and civil date; they are not WRF variables. The [schema](../reference/schema.md) keeps them in separate tables.
