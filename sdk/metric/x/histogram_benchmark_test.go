// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x_test

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricx "go.opentelemetry.io/otel/metric/x"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdkmetricx "go.opentelemetry.io/otel/sdk/metric/x"
)

func BenchmarkHistogramRecord(b *testing.B) {
	b.Run("Int64", benchmarkHistogramRecord[int64])
	b.Run("Float64", benchmarkHistogramRecord[float64])
}

func benchmarkHistogramRecord[N int64 | float64](b *testing.B) {
	for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
		b.Run(temporality.String(), func(b *testing.B) {
			for _, enabled := range []bool{false, true} {
				name := "stable"
				if enabled {
					name = "finish"
				}
				b.Run(name, func(b *testing.B) {
					reader := sdkmetric.NewManualReader(
						sdkmetric.WithTemporalitySelector(
							func(sdkmetric.InstrumentKind) metricdata.Temporality { return temporality },
						),
					)
					opts := []sdkmetric.Option{
						sdkmetric.WithReader(reader),
						sdkmetric.WithExemplarFilter(exemplar.AlwaysOffFilter),
					}
					if enabled {
						opts = append(opts, sdkmetricx.WithFinish())
					}
					provider := sdkmetric.NewMeterProvider(opts...)
					b.Cleanup(func() { _ = provider.Shutdown(context.WithoutCancel(b.Context())) })
					histogram := newFinishHistogram[N](b, provider.Meter("bench"), "duration")
					attrs := attribute.NewSet(attribute.String("entity", "one"))
					options := []metric.RecordOption{metric.WithAttributeSet(attrs)}
					histogram.Record(b.Context(), 1, options...)
					b.ReportAllocs()
					for b.Loop() {
						histogram.Record(b.Context(), 1, options...)
					}
				})
			}
		})
	}
}

func BenchmarkHistogramFinish(b *testing.B) {
	b.Run("Int64", benchmarkHistogramFinish[int64])
	b.Run("Float64", benchmarkHistogramFinish[float64])
}

func benchmarkHistogramFinish[N int64 | float64](b *testing.B) {
	for _, filtered := range []bool{false, true} {
		name := "unfiltered"
		if filtered {
			name = "filtered"
		}
		b.Run(name, func(b *testing.B) {
			reader := sdkmetric.NewManualReader()
			opts := []sdkmetric.Option{
				sdkmetric.WithReader(reader),
				sdkmetricx.WithFinish(),
				sdkmetric.WithExemplarFilter(exemplar.AlwaysOffFilter),
			}
			if filtered {
				opts = append(
					opts,
					sdkmetric.WithView(
						sdkmetric.NewView(
							sdkmetric.Instrument{Name: "duration"},
							sdkmetric.Stream{AttributeFilter: attribute.NewAllowKeysFilter("entity")},
						),
					),
				)
			}
			provider := sdkmetric.NewMeterProvider(opts...)
			b.Cleanup(func() { _ = provider.Shutdown(context.WithoutCancel(b.Context())) })
			histogram := newFinishHistogram[N](b, provider.Meter("bench"), "duration")
			finisher := histogram.(metricx.Finisher)
			attrs := []attribute.KeyValue{attribute.String("zone", "east"), attribute.String("entity", "one")}
			histogram.Record(b.Context(), 1, metric.WithAttributes(attrs...))
			b.Run("reused-slice", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					finisher.Finish(b.Context(), attrs...)
				}
			})
			b.Run("inline", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					finisher.Finish(b.Context(), attribute.String("zone", "east"), attribute.String("entity", "one"))
				}
			})
		})
	}
}

func BenchmarkHistogramRecordCollect(b *testing.B) {
	b.Run("Int64", benchmarkHistogramRecordCollect[int64])
	b.Run("Float64", benchmarkHistogramRecordCollect[float64])
}

func benchmarkHistogramRecordCollect[N int64 | float64](b *testing.B) {
	for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
		b.Run(temporality.String(), func(b *testing.B) {
			for _, enabled := range []bool{false, true} {
				name := "stable"
				if enabled {
					name = "finish"
				}
				b.Run(name, func(b *testing.B) {
					reader := sdkmetric.NewManualReader(
						sdkmetric.WithTemporalitySelector(
							func(sdkmetric.InstrumentKind) metricdata.Temporality { return temporality },
						),
					)
					opts := []sdkmetric.Option{
						sdkmetric.WithReader(reader),
						sdkmetric.WithExemplarFilter(exemplar.AlwaysOffFilter),
					}
					if enabled {
						opts = append(opts, sdkmetricx.WithFinish())
					}
					provider := sdkmetric.NewMeterProvider(opts...)
					b.Cleanup(func() { _ = provider.Shutdown(context.WithoutCancel(b.Context())) })
					histogram := newFinishHistogram[N](b, provider.Meter("bench"), "duration")
					options := make([][]metric.RecordOption, 128)
					for i := range options {
						options[i] = []metric.RecordOption{metric.WithAttributes(attribute.Int("series", i))}
					}
					var rm metricdata.ResourceMetrics
					cycle := func() {
						for _, opts := range options {
							histogram.Record(b.Context(), 7, opts...)
						}
						if err := reader.Collect(b.Context(), &rm); err != nil {
							b.Fatal(err)
						}
					}
					// Warm both stable delta buffers and the reusable collection output.
					for range 4 {
						cycle()
					}
					b.ReportAllocs()
					for b.Loop() {
						cycle()
					}
				})
			}
		})
	}
}
