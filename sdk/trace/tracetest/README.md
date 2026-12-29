# SDK Trace test

[![PkgGoDev](https://pkg.go.dev/badge/go.opentelemetry.io/otel/sdk/trace/tracetest)](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/trace/tracetest)

Use [SpanRecorder](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/trace/tracetest#SpanRecorder)
to inspect started and ended spans at the `SpanProcessor` boundary, or
[InMemoryExporter](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/trace/tracetest#InMemoryExporter)
to inspect spans received at the exporter boundary.
See the [SpanRecorder example](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/trace/tracetest#example-SpanRecorder) for usage.
