# SDK Metric data

[![PkgGoDev](https://pkg.go.dev/badge/go.opentelemetry.io/otel/sdk/metric/metricdata)](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/metricdata)

This package is the metric SDK data model used during collection and export.
[`ManualReader.Collect`] fills a [`ResourceMetrics`] from the SDK, and an
[`Exporter`] receives that same value to send it on.

[`ResourceMetrics`]: https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric/metricdata#ResourceMetrics
[`ManualReader.Collect`]: https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric#ManualReader.Collect
[`Exporter`]: https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric#Exporter
