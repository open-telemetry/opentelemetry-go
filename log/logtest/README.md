# Log Test

[![PkgGoDev](https://pkg.go.dev/badge/go.opentelemetry.io/otel/log/logtest)](https://pkg.go.dev/go.opentelemetry.io/otel/log/logtest)

To get started, see the [package example](https://pkg.go.dev/go.opentelemetry.io/otel/log/logtest#example-package),
which uses [`NewRecorder`](https://pkg.go.dev/go.opentelemetry.io/otel/log/logtest#NewRecorder)
to create a test `LoggerProvider`, record the logs emitted by the code under
test, and assert on the result. To construct SDK log records for testing a
processor or exporter instead, use
[`RecordFactory`](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/log/logtest#RecordFactory)
from the `sdk/log/logtest` package.
