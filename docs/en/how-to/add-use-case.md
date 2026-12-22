# Add a use case

[Galego](../../how-to/add-use-case.md)

Place the use case in a direct subpackage of the capability that owns the behavior. In forecast, examples include [`targets`](../../../internal/forecast/targets), [`pointquery`](../../../internal/forecast/pointquery), and [`prune`](../../../internal/forecast/prune). Read one existing use case and its tests before choosing names or contracts; the [package map](../reference/packages.md) shows the current boundaries.

1. Define the operation in the use-case package and, when isolating a real effect, a narrow consumer-owned port. Keep shared types at the capability root only when several use cases need them.
2. Write tests for the observable behavior first, including error and boundary cases. Implement the smallest change that passes, then simplify while tests stay green.
3. Put SQL or external provider access inside a capability adapter and wire the command in `adminapp` or `workerapp`. If it touches the database, add a local integration test.
4. Update public documentation when behavior or workflow changes.

For forecast work, test the affected package first, then the broader suite:

```sh
go test ./internal/forecast/...
make test-integration
make check
```

See the [architecture explanation](../explanation/architecture.md) for why transport types and SQL queries stay outside the use case.
