# Auto SDK

[![Go Reference](https://pkg.go.dev/badge/go.opentelemetry.io/otel/auto/sdk.svg)](https://pkg.go.dev/go.opentelemetry.io/otel/auto/sdk)

This package provides the in-process tracing SDK used by the default global
tracer when a compatible Go auto-instrumentation agent attaches to the
application. Without an attached agent, it does not export telemetry.

It was moved here from the `go.opentelemetry.io/auto/sdk` module.
Applications that import `go.opentelemetry.io/auto/sdk` directly should use
`go.opentelemetry.io/otel/auto/sdk` with a compatible agent release.

The Auto SDK is a package in the root `go.opentelemetry.io/otel` module and
follows the [OpenTelemetry Go versioning policy](../../VERSIONING.md).
