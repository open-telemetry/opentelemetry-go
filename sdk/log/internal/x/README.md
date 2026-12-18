# Experimental Features

The Logs SDK contains features that have not yet stabilized in the OpenTelemetry specification.
These features are added to the OpenTelemetry Go Logs SDK prior to stabilization in the specification so that users can start experimenting with them and provide feedback.

These feature may change in backwards incompatible ways as feedback is applied.
See the [Compatibility and Stability](#compatibility-and-stability) section for more information.

## Features

- [Observability](#observability)

### Observability

The Logs SDK can be configured to provide observability about itself using OpenTelemetry metrics.

To opt in, set `OTEL_GO_X_OBSERVABILITY` to `true`. Each `LoggerProvider`,
including a zero-value provider, checks the flag for `otel.sdk.log.created`
on its first `Logger` call. `NewBatchProcessor` and `NewSimpleProcessor` check
the flag when they create a processor.

When enabled, `otel.sdk.log.created` registers with the current global
`MeterProvider`. If registration returns an error, a later `Logger` call can
retry with the global `MeterProvider` at that time. A counter registered
through the default forwarding provider follows the first `SetMeterProvider`
call. After binding to an installed provider, the counter stays with that
provider through later global replacements.

Concurrent `Logger` calls and reentrant `Logger` calls from registration
callbacks can proceed while registration is in progress. The SDK processes
emitted records as usual. Records emitted before the counter is available may
be omitted from `otel.sdk.log.created`.

When enabled, the SDK will create the following metrics using the global `MeterProvider`:

- `otel.sdk.log.created`
- `otel.sdk.processor.log.queue.capacity`
- `otel.sdk.processor.log.queue.size`
- `otel.sdk.processor.log.processed`

Please see the [Semantic conventions for OpenTelemetry SDK metrics] documentation for more details on these metrics.

[Semantic conventions for OpenTelemetry SDK metrics]: https://github.com/open-telemetry/semantic-conventions/blob/v1.36.0/docs/otel/sdk-metrics.md

## Compatibility and Stability

Experimental features do not fall within the scope of the OpenTelemetry Go versioning and stability [policy](../../../../VERSIONING.md).
These features may be removed or modified in successive version releases, including patch versions.

When an experimental feature is promoted to a stable feature, a migration path will be included in the changelog entry of the release.
There is no guarantee that any environment variable feature flags that enabled the experimental feature will be supported by the stable version.
If they are supported, they may be accompanied with a deprecation notice stating a timeline for the removal of that support.
