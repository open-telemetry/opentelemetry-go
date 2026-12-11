# Experimental Metric SDK

<!--
Adding/uncommenting the following after initial PR merge:
[![PkgGoDev](https://pkg.go.dev/badge/go.opentelemetry.io/otel/sdk/metric/x)](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/x)
-->

This package contains experimental SDK-level features for the OpenTelemetry metric SDK.
These types are currently under development and not part of the stable API.
They may be changed in backwards-incompatible ways, or removed entirely.

## Features

- [Finish](#finish)
- [MeterConfigurator](#meterconfigurator)
- [View Enabled and Opt-In Instruments](#view-enabled-and-opt-in-instruments)

### Finish

`WithFinish()` enables the optional `go.opentelemetry.io/otel/metric/x.Finisher` interface on all eight synchronous instrument types created directly from the configured provider.
Finish supports Sum aggregation on Counters, UpDownCounters, and Histograms; LastValue on Gauges; and explicit bucket Histogram aggregation on every synchronous instrument, including streams selected through Views.
Exponential Histogram streams do not yet support Finish.

Pass the complete recording attributes to `Finish(ctx, attrs...)`.
For supported streams, Finish applies each stream's attribute filter and makes any remaining aggregation available for one final collection per reader before releasing the series.
A measurement before that collection cancels the pending Finish.
Calling Finish without attributes selects only the series recorded without attributes, and shared cardinality overflow cannot be finished.

Use a type assertion to detect `Finisher`, as shown in the [Histogram example](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/x#example-WithFinish-Histogram).
Global proxy instruments obtained before provider registration cannot acquire the optional interface later.
Combining `WithFinish()` with `WithBinding()` or `WithMeterConfigurator()` is not supported.

### MeterConfigurator

`WithMeterConfigurator` enables or disables Meters by instrumentation scope, following the specification's [MeterConfigurator](https://opentelemetry.io/docs/specs/otel/metrics/sdk/#meterconfigurator).
The configuration can be updated at runtime with `MeterConfiguratorHandle.Set`.

#### Disabled meter behavior

- A disabled Meter drops new measurements and skips callback invocations.
- Instrument creation still validates arguments.
  The SDK keeps callbacks that users register while the Meter is disabled.
  These callbacks can run when the Meter becomes enabled again.
- The SDK continues to export earlier cumulative data while the Meter is disabled.

This behavior differs from the specification's current requirement that a disabled Meter behaves as a no-op, and it can change.
That difference needs to be resolved before stabilization; see [specification issue #5301](https://github.com/open-telemetry/opentelemetry-specification/issues/5301).

### View Enabled and Opt-In Instruments

`WithView`, `NewView`, `View`, and `Stream.Enabled` allow enabling or disabling metric streams via Views, including opting in instruments created with `go.opentelemetry.io/otel/metric/x.WithOptIn`.

- If `Stream.Enabled` is `nil` (unset), standard instruments use their configured or default aggregation, while opt-in instruments created with `WithOptIn` default to `sdkmetric.AggregationDrop`.
- If `Stream.Enabled` points to `true`, the stream is enabled (including for opt-in instruments).
- If `Stream.Enabled` points to `false`, the stream is disabled and uses `sdkmetric.AggregationDrop`.

## Compatibility and Stability

Experimental features do not fall within the scope of the OpenTelemetry Go versioning and stability [policy](../../../VERSIONING.md).
These features may be removed or modified in successive version releases, including patch versions.
