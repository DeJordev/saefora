# Forecast data model

[Galego](../../explanation/forecast-model.md)

A **forecast target** is a coordinate polled continuously. `forecast_target_revisions` stores each exact coordinate once; `forecast_target_references` records which source uses it and when. Multiple references can share a revision. Changing a coordinate closes the old association and opens a new one, so archived rows stay tied to the point that was actually requested.

Every numeric value and sky state carries model, grid, run reference time, and valid time, plus the original source field name and the effective coordinate returned by the provider. Absences are explicit rows with a cause, never zeros or bad weather. Solar data is keyed by civil date and coordinate, outside WRF runs.

`forecast_runs` identifies each run by model, grid, and reference time. The latest **observed** run can come from a sync or a point query; the **promoted** run advances only after a sync finishes attempting every target that was active when the pass began. `forecast_archive_gaps` records jumps between observed runs without guessing why they happened. Partial runs keep their holes visible: reads never fill gaps from another run or grid.

See the [database schema](../reference/schema.md) for tables and SQL constraints.
