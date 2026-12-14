// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdkmetricx "go.opentelemetry.io/otel/sdk/metric/x"
)

type recordingHistogramReservoir struct {
	record func()
	offers atomic.Int64
}

func (r *recordingHistogramReservoir) Offer(context.Context, time.Time, exemplar.Value, []attribute.KeyValue) {
	r.offers.Add(1)
}

func (r *recordingHistogramReservoir) Collect(*[]exemplar.Exemplar) { r.record() }

func TestHistogramRecordDuringExemplarCollection(t *testing.T) {
	t.Run("Int64", testHistogramRecordDuringExemplarCollection[int64])
	t.Run("Float64", testHistogramRecordDuringExemplarCollection[float64])
}

func testHistogramRecordDuringExemplarCollection[N int64 | float64](t *testing.T) {
	for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
		t.Run(temporality.String(), func(t *testing.T) {
			var histogram histogramRecorder[N]
			var called atomic.Bool
			opts := []metric.RecordOption{metric.WithAttributes(attribute.String("entity", "one"))}
			reservoir := &recordingHistogramReservoir{record: func() {
				if called.CompareAndSwap(false, true) {
					histogram.Record(t.Context(), 3, opts...)
				}
			}}
			reader := sdkmetric.NewManualReader(
				sdkmetric.WithTemporalitySelector(
					func(sdkmetric.InstrumentKind) metricdata.Temporality { return temporality },
				),
			)
			provider := sdkmetric.NewMeterProvider(
				sdkmetric.WithReader(reader), sdkmetricx.WithFinish(),
				// A custom rejecting filter keeps the custom reservoir enabled.
				sdkmetric.WithExemplarFilter(func(context.Context) bool { return false }),
				sdkmetric.WithView(sdkmetric.NewView(sdkmetric.Instrument{Name: "duration"}, sdkmetric.Stream{
					ExemplarReservoirProviderSelector: func(sdkmetric.Aggregation) exemplar.ReservoirProvider {
						return func(attribute.Set) exemplar.Reservoir { return reservoir }
					},
				})),
			)
			t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
			histogram = newFinishHistogram[N](t, provider.Meter("test"), "duration")
			histogram.Record(t.Context(), 7, opts...)
			first := collectHistogramPoints[N](t, reader)
			require.Len(t, first, 1)
			assert.True(t, called.Load())
			assert.Equal(t, N(7), first[0].Sum)
			second := collectHistogramPoints[N](t, reader)
			require.Len(t, second, 1)
			want := N(3)
			if temporality == metricdata.CumulativeTemporality {
				want = 10
			}
			assert.Equal(t, want, second[0].Sum)
			assert.Zero(t, reservoir.offers.Load(), "the exemplar filter must still exclude measurements")
		})
	}
}
