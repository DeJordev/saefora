# Executar as probas

Desde a raíz do repositorio, usa o gate completo antes de propoñer un cambio:

```sh
make check
```

O gate non inicia PostgreSQL nin executa as probas de integración. Para estas,
inicia e migra primeiro a base de desenvolvemento:

```sh
make dev-db
make migrate
make test-integration
```

Para acoutar a suite, `RUN` recibe un patrón de `go test -run`. Aínda usa a
mesma base e os mesmos argumentos fixos que a suite completa:

```sh
make test-integration RUN='TestForecastRead(Current|Exact)'
```

Cando cambies código concorrente, executa os tests unitarios de Go co detector
de carreiras. O gate de CI usa esa opción:

```sh
make test GO_TEST_FLAGS=-race
```

A proba real de MeteoSIX é manual e queda fóra do gate. Execútaa só cunha
clave propia no ambiente; sen `METEOSIX_API_KEY` omítese antes da chamada á
rede:

```sh
go test -count=1 -tags=live ./tests/provider/...
```

Consulta [Make e os gates](../reference/make-and-quality.md) para escoller
unha comprobación individual.
