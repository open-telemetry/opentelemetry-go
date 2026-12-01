# Log API

[![PkgGoDev](https://pkg.go.dev/badge/go.opentelemetry.io/otel/log)](https://pkg.go.dev/go.opentelemetry.io/otel/log)

The Log API is separate from its implementation, so instrumentation built from
it is reusable. See
[go.opentelemetry.io/otel/sdk/log](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/log)
for the official OpenTelemetry implementation of this API.

Use the Log API to create a bridge between an existing logging library and
OpenTelemetry. Available log bridges are listed in the
[OpenTelemetry registry](https://opentelemetry.io/ecosystem/registry/?language=go&component=log-bridge).
