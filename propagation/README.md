# Propagation

[![PkgGoDev](https://pkg.go.dev/badge/go.opentelemetry.io/otel/propagation)](https://pkg.go.dev/go.opentelemetry.io/otel/propagation)

To set up propagation, register a propagator with
[`otel.SetTextMapPropagator`](https://pkg.go.dev/go.opentelemetry.io/otel#SetTextMapPropagator).
The [registration example](./example_test.go) shows a composite propagator
being set as the global one. Then choose a carrier for your transport:
[`HeaderCarrier`](https://pkg.go.dev/go.opentelemetry.io/otel/propagation#HeaderCarrier)
adapts `http.Header` for HTTP propagation, while
[`MapCarrier`](https://pkg.go.dev/go.opentelemetry.io/otel/propagation#MapCarrier)
provides an in-memory map implementation.
