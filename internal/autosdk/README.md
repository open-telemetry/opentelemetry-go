# Auto SDK

This internal package provides the in-process tracing SDK used by the default
global tracer when a compatible Go auto-instrumentation agent attaches to the
application. The agent exports the telemetry.

Applications using the global provider can create spans through `otel.Tracer`.
Applications that require a separate Auto SDK provider can continue using
`TracerProvider()` from published versions of `go.opentelemetry.io/auto/sdk`.

The SDK hooks used by agents, including their symbols, signatures, and struct
layouts, are implementation details outside the API stability guarantees in the
[OpenTelemetry Go versioning policy](../../VERSIONING.md). Agent maintainers
should validate the probes and any required offsets for the OpenTelemetry Go
versions they support.
