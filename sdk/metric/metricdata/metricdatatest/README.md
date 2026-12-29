# SDK Metric data test

[![PkgGoDev](https://pkg.go.dev/badge/go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest)](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest)

This package provides helpers for testing metric data collected from the SDK.
The [`AssertEqual` example] compares collected metrics with the expected
values, and the [`AssertAggregationsEqual` example] compares only their
aggregations. Pass [`IgnoreTimestamp`] or [`IgnoreValue`] to leave timestamps
or measured values out of a comparison.

[`AssertEqual` example]: https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest#example-AssertEqual
[`AssertAggregationsEqual` example]: https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest#example-AssertAggregationsEqual
[`IgnoreTimestamp`]: https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest#IgnoreTimestamp
[`IgnoreValue`]: https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest#IgnoreValue
