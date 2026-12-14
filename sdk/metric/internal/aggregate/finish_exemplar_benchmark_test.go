// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func BenchmarkFinishExemplar(b *testing.B) {
	for _, kind := range []string{"Histogram", "Sum", "LastValue"} {
		for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
			b.Run(kind+"/"+temporality.String(), func(b *testing.B) {
				builder := Builder[int64]{
					Temporality: temporality,
					ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
						return NewFilteredExemplarReservoir[int64](
							exemplar.AlwaysOnFilter,
							exemplar.NewFixedSizeReservoir(1),
						)
					},
				}
				var measure Measure[int64]
				var compute ComputeAggregation
				switch kind {
				case "Histogram":
					agg := builder.FinishExplicitBucketHistogram(finishHistogramBounds, false, false)
					measure, compute = agg.Measure, agg.ComputeAggregation
				case "Sum":
					agg := builder.FinishSum(false)
					measure, compute = agg.Measure, agg.ComputeAggregation
				case "LastValue":
					agg := builder.FinishLastValue()
					measure, compute = agg.Measure, agg.ComputeAggregation
				}
				var data metricdata.Aggregation
				b.ReportAllocs()
				for b.Loop() {
					for range 128 {
						measure(b.Context(), 7, alice)
					}
					compute(&data)
				}
			})
		}
	}
}
