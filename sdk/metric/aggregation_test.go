// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestAggregationErr(t *testing.T) {
	t.Run("DropOperation", func(t *testing.T) {
		assert.NoError(t, AggregationDrop{}.err())
	})

	t.Run("SumOperation", func(t *testing.T) {
		assert.NoError(t, AggregationSum{}.err())
	})

	t.Run("LastValueOperation", func(t *testing.T) {
		assert.NoError(t, AggregationLastValue{}.err())
	})

	t.Run("ExplicitBucketHistogramOperation", func(t *testing.T) {
		assert.NoError(t, AggregationExplicitBucketHistogram{}.err())

		assert.NoError(t, AggregationExplicitBucketHistogram{
			Boundaries: []float64{0},
			NoMinMax:   true,
		}.err())

		assert.NoError(t, AggregationExplicitBucketHistogram{
			Boundaries: []float64{0, 5, 10, 25, 50, 75, 100, 250, 500, 1000},
		}.err())
	})

	t.Run("NonmonotonicHistogramBoundaries", func(t *testing.T) {
		assert.ErrorIs(t, AggregationExplicitBucketHistogram{
			Boundaries: []float64{2, 1},
		}.err(), errAgg)

		assert.ErrorIs(t, AggregationExplicitBucketHistogram{
			Boundaries: []float64{0, 1, 2, 1, 3, 4},
		}.err(), errAgg)

		for _, bounds := range [][]float64{
			{math.NaN()},
			{math.NaN(), 1},
			{1, math.NaN(), 10},
			{1, 10, math.NaN()},
		} {
			assert.ErrorIs(t, AggregationExplicitBucketHistogram{
				Boundaries: bounds,
			}.err(), errHist)
		}
	})

	t.Run("ExponentialHistogramOperation", func(t *testing.T) {
		assert.NoError(t, AggregationBase2ExponentialHistogram{
			MaxSize:  160,
			MaxScale: 20,
		}.err())

		assert.NoError(t, AggregationBase2ExponentialHistogram{
			MaxSize:  1,
			NoMinMax: true,
		}.err())

		assert.NoError(t, AggregationBase2ExponentialHistogram{
			MaxSize:  1024,
			MaxScale: -3,
		}.err())
	})

	t.Run("InvalidExponentialHistogramOperation", func(t *testing.T) {
		// MazSize must be greater than 0
		assert.ErrorIs(t, AggregationBase2ExponentialHistogram{}.err(), errAgg)

		// MaxScale Must be <=20
		assert.ErrorIs(t, AggregationBase2ExponentialHistogram{
			MaxSize:  1,
			MaxScale: 30,
		}.err(), errAgg)

		// MaxScale must be >=-10
		assert.ErrorIs(t, AggregationBase2ExponentialHistogram{
			MaxSize:  1,
			MaxScale: -11,
		}.err(), errAgg)

		assert.NoError(t, AggregationBase2ExponentialHistogram{
			MaxSize:  1,
			MaxScale: -10,
		}.err())

		// The error reports the offending scale, not the size.
		assert.ErrorContains(t, AggregationBase2ExponentialHistogram{
			MaxSize:  160,
			MaxScale: 21,
		}.err(), "max scale 21 is greater than maximum scale 20")
	})
}

func TestExplicitBucketHistogramDeepCopy(t *testing.T) {
	const orig = 0.0
	b := []float64{orig}
	h := AggregationExplicitBucketHistogram{Boundaries: b}
	cpH := h.copy().(AggregationExplicitBucketHistogram)
	b[0] = orig + 1
	assert.Equal(t, orig, cpH.Boundaries[0], "changing the underlying slice data should not affect the copy")
}

func TestExplicitBucketHistogramNaNBoundariesFallback(t *testing.T) {
	r := NewManualReader()
	mp := NewMeterProvider(WithReader(r))
	defer func() { _ = mp.Shutdown(t.Context()) }()

	h, err := mp.Meter("m").Float64Histogram(
		"h",
		metric.WithExplicitBucketBoundaries(1, math.NaN(), 10),
	)
	require.ErrorIs(t, err, errHist)

	h.Record(t.Context(), 1.5)
	var rm metricdata.ResourceMetrics
	require.NoError(t, r.Collect(t.Context(), &rm))

	require.Len(t, rm.ScopeMetrics, 1)
	require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
	data := rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Histogram[float64])
	defaultBounds := DefaultAggregationSelector(InstrumentKindHistogram).(AggregationExplicitBucketHistogram).Boundaries
	assert.Equal(t, defaultBounds, data.DataPoints[0].Bounds)
}
