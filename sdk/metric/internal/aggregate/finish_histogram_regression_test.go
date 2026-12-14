// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestFinishHistogramFinishAfterCollectionTimestamp(t *testing.T) {
	for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
		t.Run(temporality.String(), func(t *testing.T) {
			var c clock
			t.Cleanup(c.Register())
			agg := Builder[int64]{
				Temporality: temporality,
			}.FinishExplicitBucketHistogram(
				finishHistogramBounds,
				false,
				false,
			)
			agg.Measure(t.Context(), 7, alice)
			var collectionAt time.Time
			now = func() time.Time {
				now = c.Now
				collectionAt = c.Now()
				agg.Finish(alice.Equivalent(), c.Now())
				return collectionAt
			}
			first := finishHistogramPoints[int64](t, agg.ComputeAggregation)
			require.Len(t, first, 1)
			assert.False(
				t,
				first[0].Time.After(collectionAt),
				"a concurrent Finish must not extend this collection's interval",
			)
			agg.Measure(t.Context(), 3, alice)
			second := finishHistogramPoints[int64](t, agg.ComputeAggregation)
			require.Len(t, second, 1)
			if temporality == metricdata.DeltaTemporality {
				assert.False(t, second[0].StartTime.Before(first[0].Time), "delta intervals overlap")
				assert.Equal(t, int64(3), second[0].Sum)
			} else {
				assert.False(t, second[0].Time.Before(first[0].Time))
				assert.Equal(t, int64(10), second[0].Sum, "recording cancels a Finish deferred past the snapshot")
			}
		})
	}
}

func TestFinishHistogramDelayedFinishAfterCollection(t *testing.T) {
	var c clock
	t.Cleanup(c.Register())
	agg := Builder[int64]{}.FinishExplicitBucketHistogram(finishHistogramBounds, false, false)
	agg.Measure(t.Context(), 7, alice)
	delayed := c.Now()
	first := finishHistogramPoints[int64](t, agg.ComputeAggregation)
	require.Len(t, first, 1)
	require.True(t, first[0].Time.After(delayed))
	agg.Finish(alice.Equivalent(), delayed)
	final := finishHistogramPoints[int64](t, agg.ComputeAggregation)
	require.Len(t, final, 1)
	assert.False(t, final[0].Time.Before(first[0].Time), "a delayed Finish moved the cumulative end backwards")
	assert.Empty(t, finishHistogramPoints[int64](t, agg.ComputeAggregation))
}

type recordingHistogramReservoir[N int64 | float64] struct {
	record func()
}

func (*recordingHistogramReservoir[N]) Offer(context.Context, N, lazyFilteredAttributes) {}
func (r *recordingHistogramReservoir[N]) Collect(*[]exemplar.Exemplar)                   { r.record() }

func TestFinishHistogramRecordDuringExemplarCollection(t *testing.T) {
	t.Run("Int64", testFinishHistogramRecordDuringExemplarCollection[int64])
	t.Run("Float64", testFinishHistogramRecordDuringExemplarCollection[float64])
}

func testFinishHistogramRecordDuringExemplarCollection[N int64 | float64](t *testing.T) {
	for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
		t.Run(temporality.String(), func(t *testing.T) {
			var agg FinishExplicitBucketHistogram[N]
			var called atomic.Bool
			reservoir := &recordingHistogramReservoir[N]{record: func() {
				if called.CompareAndSwap(false, true) {
					agg.Measure(t.Context(), 3, alice)
				}
			}}
			agg = Builder[N]{
				Temporality:   temporality,
				ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[N] { return reservoir },
			}.FinishExplicitBucketHistogram(finishHistogramBounds, false, false)
			agg.Measure(t.Context(), 7, alice)
			first := finishHistogramPoints[N](t, agg.ComputeAggregation)
			require.Len(t, first, 1)
			assert.True(t, called.Load())
			assert.Equal(t, N(7), first[0].Sum, "the callback's measurement belongs to a subsequent snapshot")
			second := finishHistogramPoints[N](t, agg.ComputeAggregation)
			require.Len(t, second, 1)
			want := N(3)
			if temporality == metricdata.CumulativeTemporality {
				want = 10
			}
			assert.Equal(t, want, second[0].Sum)
		})
	}
}

func TestFinishHistogramDeferredFinish(t *testing.T) {
	var c clock
	t.Cleanup(c.Register())
	agg := Builder[int64]{}.FinishExplicitBucketHistogram(finishHistogramBounds, false, false)
	agg.Measure(t.Context(), 7, alice)
	var finishAt time.Time
	now = func() time.Time {
		now = c.Now
		at := c.Now()
		finishAt = c.Now()
		agg.Finish(alice.Equivalent(), finishAt)
		return at
	}
	first := finishHistogramPoints[int64](t, agg.ComputeAggregation)
	require.Len(t, first, 1)
	require.True(t, first[0].Time.Before(finishAt))
	final := finishHistogramPoints[int64](t, agg.ComputeAggregation)
	require.Len(t, final, 1)
	assert.Equal(t, finishAt, final[0].Time)
	assert.Equal(t, first[0].StartTime, final[0].StartTime)
	assert.Equal(t, int64(7), final[0].Sum)
	assert.Empty(t, finishHistogramPoints[int64](t, agg.ComputeAggregation))
}
