// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/internal/x"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest"
	"go.opentelemetry.io/otel/trace"
)

func TestBoundExponentialBucketHistogram(t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	t.Run("Int64/Delta", func(t *testing.T) {
		c.Reset()
		testBoundDeltaExpoHist[int64](t)
	})
	t.Run("Float64/Delta", func(t *testing.T) {
		c.Reset()
		testBoundDeltaExpoHist[float64](t)
	})

	for _, maxSize := range []int32{4, 2} {
		suffix := ""
		if maxSize <= 2 {
			suffix = "/MaxSize2"
		}
		for _, enabled := range []bool{false, true} {
			psSuffix := ""
			if enabled {
				psSuffix = "/PerSeriesStartTimeEnabled"
			}
			t.Run("Int64/Cumulative"+suffix+psSuffix, func(t *testing.T) {
				t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", strconv.FormatBool(enabled))
				assert.Equal(t, enabled, x.PerSeriesStartTimestamps.Enabled())
				c.Reset()
				testBoundCumulativeExpoHist[int64](t, maxSize)
			})
			t.Run("Float64/Cumulative"+suffix+psSuffix, func(t *testing.T) {
				t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", strconv.FormatBool(enabled))
				assert.Equal(t, enabled, x.PerSeriesStartTimestamps.Enabled())
				c.Reset()
				testBoundCumulativeExpoHist[float64](t, maxSize)
			})
		}
	}
}

func testBoundDeltaExpoHist[N int64 | float64](t *testing.T) {
	ctx := t.Context()
	agg := Builder[N]{
		Temporality:      metricdata.DeltaTemporality,
		Filter:           attrFltr,
		AggregationLimit: 3,
	}.BoundExponentialBucketHistogram(4, 20, false, false)
	in, out, bind := agg.Measure, agg.ComputeAggregation, agg.Bind

	boundAlice := bind(alice)
	boundBob := bind(bob)

	got := new(metricdata.Aggregation)

	// Step 0: Idle bound handles do not emit data points.
	assert.Equal(t, 0, out(got))
	metricdatatest.AssertAggregationsEqual(t, metricdata.ExponentialHistogram[N]{
		Temporality: metricdata.DeltaTemporality,
		DataPoints:  []metricdata.ExponentialHistogramDataPoint[N]{},
	}, *got)

	// Step 1: Bound + mixed unbound measurements on alice, plus zero value on bob.
	boundAlice(ctx, 4)
	boundAlice(ctx, 4)
	in(ctx, 4, alice)
	boundAlice(ctx, 2)
	in(ctx, 16, alice)
	boundAlice(ctx, 1)
	boundAlice(ctx, -1)
	boundBob(ctx, 0)

	assert.Equal(t, 2, out(got))
	metricdatatest.AssertAggregationsEqual(t, metricdata.ExponentialHistogram[N]{
		Temporality: metricdata.DeltaTemporality,
		DataPoints: []metricdata.ExponentialHistogramDataPoint[N]{
			{
				Attributes: fltrAlice,
				StartTime:  y2kPlus(1),
				Time:       y2kPlus(2),
				Count:      7,
				Min:        metricdata.NewExtrema[N](-1),
				Max:        metricdata.NewExtrema[N](16),
				Sum:        30,
				Scale:      -1,
				PositiveBucket: metricdata.ExponentialBucket{
					Offset: -1,
					Counts: []uint64{1, 4, 1},
				},
				NegativeBucket: metricdata.ExponentialBucket{
					Offset: -1,
					Counts: []uint64{1},
				},
			},
			{
				Attributes: fltrBob,
				StartTime:  y2kPlus(1),
				Time:       y2kPlus(2),
				Count:      1,
				ZeroCount:  1,
				Min:        metricdata.NewExtrema[N](0),
				Max:        metricdata.NewExtrema[N](0),
				Sum:        0,
				Scale:      20,
			},
		},
	}, *got)

	// Step 2: Idle cycle resets and emits 0 data points.
	assert.Equal(t, 0, out(got))
	metricdatatest.AssertAggregationsEqual(t, metricdata.ExponentialHistogram[N]{
		Temporality: metricdata.DeltaTemporality,
		DataPoints:  []metricdata.ExponentialHistogramDataPoint[N]{},
	}, *got)

	// Step 3: Next cycle after reset restores maxScale (20) on alice and enforces
	// cardinality limit across bound (carol) and unbound (dave) overflow series.
	boundCarol := bind(carol)
	boundAlice(ctx, 2)
	boundBob(ctx, 4)
	boundCarol(ctx, 2)
	in(ctx, 4, dave)

	assert.Equal(t, 3, out(got))
	metricdatatest.AssertAggregationsEqual(t, metricdata.ExponentialHistogram[N]{
		Temporality: metricdata.DeltaTemporality,
		DataPoints: []metricdata.ExponentialHistogramDataPoint[N]{
			{
				Attributes: fltrAlice,
				StartTime:  y2kPlus(3),
				Time:       y2kPlus(4),
				Count:      1,
				Min:        metricdata.NewExtrema[N](2),
				Max:        metricdata.NewExtrema[N](2),
				Sum:        2,
				Scale:      20,
				PositiveBucket: metricdata.ExponentialBucket{
					Offset: 1048575,
					Counts: []uint64{1},
				},
			},
			{
				Attributes: fltrBob,
				StartTime:  y2kPlus(3),
				Time:       y2kPlus(4),
				Count:      1,
				Min:        metricdata.NewExtrema[N](4),
				Max:        metricdata.NewExtrema[N](4),
				Sum:        4,
				Scale:      20,
				PositiveBucket: metricdata.ExponentialBucket{
					Offset: 2097151,
					Counts: []uint64{1},
				},
			},
			{
				Attributes: overflowSet,
				StartTime:  y2kPlus(3),
				Time:       y2kPlus(4),
				Count:      2,
				Min:        metricdata.NewExtrema[N](2),
				Max:        metricdata.NewExtrema[N](4),
				Sum:        6,
				Scale:      1,
				PositiveBucket: metricdata.ExponentialBucket{
					Offset: 1,
					Counts: []uint64{1, 0, 1},
				},
			},
		},
	}, *got)
}

func testBoundCumulativeExpoHist[N int64 | float64](t *testing.T, maxSize int32) {
	ctx := t.Context()
	agg := Builder[N]{
		Temporality:      metricdata.CumulativeTemporality,
		Filter:           attrFltr,
		AggregationLimit: 3,
	}.BoundExponentialBucketHistogram(maxSize, 20, false, false)
	in, out, bind := agg.Measure, agg.ComputeAggregation, agg.Bind

	// Pre-bind alice and bob; leave carol to overflow later.
	boundAlice := bind(alice)
	boundBob := bind(bob)

	aliceStartTime := y2kPlus(0)
	bobStartTime := y2kPlus(0)
	overflowStartTime := y2kPlus(0)
	if x.PerSeriesStartTimestamps.Enabled() {
		aliceStartTime = y2kPlus(2)
		bobStartTime = y2kPlus(3)
		overflowStartTime = y2kPlus(7)
	}

	got := new(metricdata.Aggregation)

	// Step 0: Idle bound handles do not emit data points (clock tick 1).
	assert.Equal(t, 0, out(got))
	metricdatatest.AssertAggregationsEqual(t, metricdata.ExponentialHistogram[N]{
		Temporality: metricdata.CumulativeTemporality,
		DataPoints:  []metricdata.ExponentialHistogramDataPoint[N]{},
	}, *got)

	// Step 1: Bound + unbound measurements aggregate into the same series.
	// First measurement on alice -> tick 2; first measurement on bob -> tick 3.
	boundAlice(ctx, 1)
	in(ctx, 2, alice)
	boundAlice(ctx, 4)
	boundAlice(ctx, -1)
	boundBob(ctx, 0)

	wantAliceScale := int32(0)
	wantAlicePosOffset := int32(-1)
	wantAlicePosCounts := []uint64{1, 1, 1}
	if maxSize <= 2 {
		wantAliceScale = -1
		wantAlicePosOffset = -1
		wantAlicePosCounts = []uint64{1, 2}
	}

	// Collect tick 4.
	assert.Equal(t, 2, out(got))
	metricdatatest.AssertAggregationsEqual(t, metricdata.ExponentialHistogram[N]{
		Temporality: metricdata.CumulativeTemporality,
		DataPoints: []metricdata.ExponentialHistogramDataPoint[N]{
			{
				Attributes: fltrAlice,
				StartTime:  aliceStartTime,
				Time:       y2kPlus(4),
				Count:      4,
				Min:        metricdata.NewExtrema[N](-1),
				Max:        metricdata.NewExtrema[N](4),
				Sum:        6,
				Scale:      wantAliceScale,
				PositiveBucket: metricdata.ExponentialBucket{
					Offset: wantAlicePosOffset,
					Counts: wantAlicePosCounts,
				},
				NegativeBucket: metricdata.ExponentialBucket{
					Offset: -1,
					Counts: []uint64{1},
				},
			},
			{
				Attributes: fltrBob,
				StartTime:  bobStartTime,
				Time:       y2kPlus(4),
				Count:      1,
				ZeroCount:  1,
				Min:        metricdata.NewExtrema[N](0),
				Max:        metricdata.NewExtrema[N](0),
				Sum:        0,
				Scale:      20,
			},
		},
	}, *got)

	// Step 2: Idle cycle still reports cumulative state (clock tick 5).
	assert.Equal(t, 2, out(got))
	eh := (*got).(metricdata.ExponentialHistogram[N])
	require.Len(t, eh.DataPoints, 2)

	// Step 3: Additional cumulative measurements accumulate (clock tick 6).
	boundAlice(ctx, 2)
	boundBob(ctx, 2)
	assert.Equal(t, 2, out(got))
	eh = (*got).(metricdata.ExponentialHistogram[N])
	for _, dp := range eh.DataPoints {
		switch dp.Attributes {
		case fltrAlice:
			assert.Equal(t, uint64(5), dp.Count)
			assert.Equal(t, N(8), dp.Sum)
			assert.Equal(t, aliceStartTime, dp.StartTime)
			assert.Equal(t, y2kPlus(6), dp.Time)
		case fltrBob:
			assert.Equal(t, uint64(2), dp.Count)
			assert.Equal(t, uint64(1), dp.ZeroCount)
			assert.Equal(t, N(2), dp.Sum)
			assert.Equal(t, bobStartTime, dp.StartTime)
			assert.Equal(t, y2kPlus(6), dp.Time)
		default:
			t.Fatalf("unexpected attributes: %v", dp.Attributes)
		}
	}

	// Step 4: Exceed cardinality limit via bound (carol) + unbound (dave).
	// First overflow measurement -> tick 7; collect -> tick 8.
	boundCarol := bind(carol)
	boundCarol(ctx, 1)
	in(ctx, 2, dave)

	assert.Equal(t, 3, out(got))
	eh = (*got).(metricdata.ExponentialHistogram[N])
	require.Len(t, eh.DataPoints, 3)
	var foundOverflow bool
	for _, dp := range eh.DataPoints {
		if dp.Attributes != overflowSet {
			continue
		}
		foundOverflow = true
		assert.Equal(t, overflowStartTime, dp.StartTime)
		assert.Equal(t, y2kPlus(8), dp.Time)
		assert.Equal(t, uint64(2), dp.Count)
		assert.Equal(t, N(3), dp.Sum)
	}
	assert.True(t, foundOverflow)
}

func TestBoundExponentialBucketHistogramUnboundToBoundPromotion(t *testing.T) {
	for _, tc := range []struct {
		name    string
		temp    metricdata.Temporality
		maxSize int32
	}{
		{name: "Delta", temp: metricdata.DeltaTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize4", temp: metricdata.CumulativeTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize2", temp: metricdata.CumulativeTemporality, maxSize: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			agg := Builder[int64]{
				Temporality:      tc.temp,
				Filter:           attrFltr,
				AggregationLimit: 2, // 1 concrete + 1 overflow
			}.BoundExponentialBucketHistogram(tc.maxSize, 20, false, false)

			// Record unbound first.
			agg.Measure(ctx, 2, alice)
			// Promote alice to bound in-place without consuming an extra cardinality slot.
			bm := agg.Bind(alice)
			bm(ctx, 4)

			var dest metricdata.Aggregation
			require.Equal(t, 1, agg.ComputeAggregation(&dest))
			eh := dest.(metricdata.ExponentialHistogram[int64])
			require.Len(t, eh.DataPoints, 1)
			assert.Equal(t, fltrAlice, eh.DataPoints[0].Attributes)
			assert.Equal(t, uint64(2), eh.DataPoints[0].Count)
			assert.Equal(t, int64(6), eh.DataPoints[0].Sum)

			// Next cycle: bound handle continues working without re-allocating a slot.
			bm(ctx, 8)
			require.Equal(t, 1, agg.ComputeAggregation(&dest))
			eh = dest.(metricdata.ExponentialHistogram[int64])
			require.Len(t, eh.DataPoints, 1)
			if tc.temp == metricdata.DeltaTemporality {
				assert.Equal(t, uint64(1), eh.DataPoints[0].Count)
				assert.Equal(t, int64(8), eh.DataPoints[0].Sum)
			} else {
				assert.Equal(t, uint64(3), eh.DataPoints[0].Count)
				assert.Equal(t, int64(14), eh.DataPoints[0].Sum)
			}
		})
	}
}

func TestBoundExponentialBucketHistogramNoMinMaxNoSum(t *testing.T) {
	for _, tc := range []struct {
		name    string
		temp    metricdata.Temporality
		maxSize int32
	}{
		{name: "Delta", temp: metricdata.DeltaTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize4", temp: metricdata.CumulativeTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize2", temp: metricdata.CumulativeTemporality, maxSize: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, flags := range []struct {
				name     string
				noMinMax bool
				noSum    bool
			}{
				{name: "NoMinMax", noMinMax: true, noSum: false},
				{name: "NoSum", noMinMax: false, noSum: true},
				{name: "NoMinMaxNoSum", noMinMax: true, noSum: true},
			} {
				t.Run(flags.name, func(t *testing.T) {
					agg := Builder[int64]{
						Temporality: tc.temp,
					}.BoundExponentialBucketHistogram(tc.maxSize, 20, flags.noMinMax, flags.noSum)

					bm := agg.Bind(alice)
					bm(t.Context(), 5)
					bm(t.Context(), 10)

					var dest metricdata.Aggregation
					require.Equal(t, 1, agg.ComputeAggregation(&dest))
					eh := dest.(metricdata.ExponentialHistogram[int64])
					require.Len(t, eh.DataPoints, 1)
					dp := eh.DataPoints[0]

					assert.Equal(t, uint64(2), dp.Count)
					if flags.noSum {
						assert.Zero(t, dp.Sum)
					} else {
						assert.Equal(t, int64(15), dp.Sum)
					}
					minVal, minOK := dp.Min.Value()
					maxVal, maxOK := dp.Max.Value()
					if flags.noMinMax {
						assert.False(t, minOK)
						assert.False(t, maxOK)
					} else {
						assert.True(t, minOK)
						assert.True(t, maxOK)
						assert.Equal(t, int64(5), minVal)
						assert.Equal(t, int64(10), maxVal)
					}
				})
			}
		})
	}
}

func TestBoundExponentialBucketHistogramNaNAndInf(t *testing.T) {
	for _, tc := range []struct {
		name    string
		temp    metricdata.Temporality
		maxSize int32
	}{
		{name: "Delta", temp: metricdata.DeltaTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize4", temp: metricdata.CumulativeTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize2", temp: metricdata.CumulativeTemporality, maxSize: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, withExemplars := range []bool{false, true} {
				exName := "DropExemplars"
				if withExemplars {
					exName = "WithExemplars"
				}
				t.Run(exName, func(t *testing.T) {
					b := Builder[float64]{
						Temporality:      tc.temp,
						AggregationLimit: 2,
					}
					if withExemplars {
						b.ReservoirFunc = func(attribute.Set) FilteredExemplarReservoir[float64] {
							return NewFilteredExemplarReservoir[float64](
								exemplar.AlwaysOnFilter,
								exemplar.NewFixedSizeReservoir(1),
							)
						}
					}
					agg := b.BoundExponentialBucketHistogram(tc.maxSize, 20, false, false)
					ctx := t.Context()

					bm := agg.Bind(alice)
					// NaN and +/-Inf on bound and unbound must not mark series measured or consume slots.
					bm(ctx, math.NaN())
					bm(ctx, math.Inf(1))
					bm(ctx, math.Inf(-1))
					agg.Measure(ctx, math.NaN(), bob)
					agg.Measure(ctx, math.Inf(1), bob)
					agg.Measure(ctx, math.Inf(-1), bob)

					var dest metricdata.Aggregation
					assert.Equal(t, 0, agg.ComputeAggregation(&dest))
					eh := dest.(metricdata.ExponentialHistogram[float64])
					assert.Empty(t, eh.DataPoints)

					// Finite measurement after invalid ones succeeds normally.
					bm(ctx, 2.0)
					bm(ctx, math.NaN())
					assert.Equal(t, 1, agg.ComputeAggregation(&dest))
					eh = dest.(metricdata.ExponentialHistogram[float64])
					require.Len(t, eh.DataPoints, 1)
					assert.Equal(t, uint64(1), eh.DataPoints[0].Count)
					assert.Equal(t, 2.0, eh.DataPoints[0].Sum)
				})
			}
		})
	}
}

func TestBoundExponentialBucketHistogramUnderflow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		temp    metricdata.Temporality
		maxSize int32
		bound   bool
		multi   bool
	}{
		{name: "Delta/MaxSize2/Bound", temp: metricdata.DeltaTemporality, maxSize: 2, bound: true},
		{name: "Delta/MaxSize2/Unbound", temp: metricdata.DeltaTemporality, maxSize: 2, bound: false},
		{name: "Delta/MaxSize1/Bound", temp: metricdata.DeltaTemporality, maxSize: 1, bound: true},
		{name: "Cumulative/MaxSize2/Bound", temp: metricdata.CumulativeTemporality, maxSize: 2, bound: true},
		{name: "Cumulative/MaxSize2/Unbound", temp: metricdata.CumulativeTemporality, maxSize: 2, bound: false},
		{name: "Cumulative/MaxSize2/BoundMultiCycle", temp: metricdata.CumulativeTemporality, maxSize: 2, bound: true, multi: true},
		{name: "Cumulative/MaxSize1/Bound", temp: metricdata.CumulativeTemporality, maxSize: 1, bound: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errs []error
			setErrorHandler(t, otel.ErrorHandlerFunc(func(e error) {
				errs = append(errs, e)
			}))

			agg := Builder[float64]{
				Temporality: tc.temp,
			}.BoundExponentialBucketHistogram(tc.maxSize, 20, false, false)

			ctx := t.Context()
			record := func(v float64) {
				agg.Measure(ctx, v, alice)
			}
			if tc.bound {
				bm := agg.Bind(alice)
				record = func(v float64) {
					bm(ctx, v)
				}
			}

			var dest metricdata.Aggregation
			record(math.MaxFloat64)
			if tc.multi {
				require.Equal(t, 1, agg.ComputeAggregation(&dest))
			}
			record(math.SmallestNonzeroFloat64)

			require.Equal(t, 1, agg.ComputeAggregation(&dest))
			eh := dest.(metricdata.ExponentialHistogram[float64])
			require.Len(t, eh.DataPoints, 1)
			dp := eh.DataPoints[0]

			assert.Equal(t, uint64(1), dp.Count)
			assert.Equal(t, math.MaxFloat64, dp.Sum)
			minVal, minOK := dp.Min.Value()
			maxVal, maxOK := dp.Max.Value()
			assert.True(t, minOK)
			assert.Equal(t, math.MaxFloat64, minVal)
			assert.True(t, maxOK)
			assert.Equal(t, math.MaxFloat64, maxVal)

			require.Len(t, errs, 1)
			assert.EqualError(t, errs[0], "exponential histogram scale underflow")
		})
	}

	t.Run("DeltaMaxSize2PanickingErrorHandlerDoesNotHangCollect", func(t *testing.T) {
		setErrorHandler(t, otel.ErrorHandlerFunc(func(error) {
			panic("error handler panic")
		}))

		agg := Builder[float64]{
			Temporality: metricdata.DeltaTemporality,
		}.BoundExponentialBucketHistogram(2, 20, false, false)

		bm := agg.Bind(alice)
		bm(t.Context(), math.MaxFloat64)
		assert.PanicsWithValue(t, "error handler panic", func() {
			bm(t.Context(), math.SmallestNonzeroFloat64)
		})

		done := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			done <- agg.ComputeAggregation(&dest)
		}()
		select {
		case n := <-done:
			require.Equal(t, 1, n)
			eh := dest.(metricdata.ExponentialHistogram[float64])
			require.Len(t, eh.DataPoints, 1)
			assert.Equal(t, uint64(1), eh.DataPoints[0].Count)
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation hung after ErrorHandler panic on maxSize <= 2")
		}
	})
}

func TestBoundExponentialBucketHistogramDatapointReuse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		temp    metricdata.Temporality
		maxSize int32
	}{
		{name: "Delta", temp: metricdata.DeltaTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize4", temp: metricdata.CumulativeTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize2", temp: metricdata.CumulativeTemporality, maxSize: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()

			// 1. Collect with sum, min/max, and exemplars enabled into a dest initialized
			// with a different aggregation type.
			agg1 := Builder[int64]{
				Temporality: tc.temp,
				ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
					return NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					)
				},
			}.BoundExponentialBucketHistogram(tc.maxSize, 20, false, false)

			bm1 := agg1.Bind(alice)
			bm1(ctx, 5)

			var dest metricdata.Aggregation = metricdata.Sum[int64]{}
			require.Equal(t, 1, agg1.ComputeAggregation(&dest))
			eh := dest.(metricdata.ExponentialHistogram[int64])
			require.Len(t, eh.DataPoints, 1)
			require.Equal(t, int64(5), eh.DataPoints[0].Sum)
			require.Len(t, eh.DataPoints[0].Exemplars, 1)

			// 2. Reuse the same dest with noMinMax=true, noSum=true, and DropReservoir.
			agg2 := Builder[int64]{
				Temporality: tc.temp,
			}.BoundExponentialBucketHistogram(tc.maxSize, 20, true, true)

			bm2 := agg2.Bind(alice)
			bm2(ctx, 7)

			require.Equal(t, 1, agg2.ComputeAggregation(&dest))
			eh = dest.(metricdata.ExponentialHistogram[int64])
			require.Len(t, eh.DataPoints, 1)
			assert.Zero(t, eh.DataPoints[0].Sum, "stale Sum leaked")
			_, minOK := eh.DataPoints[0].Min.Value()
			assert.False(t, minOK, "stale Min leaked")
			_, maxOK := eh.DataPoints[0].Max.Value()
			assert.False(t, maxOK, "stale Max leaked")
			assert.Empty(t, eh.DataPoints[0].Exemplars, "stale Exemplars leaked")
		})
	}
}

func TestBoundExponentialBucketHistogramExemplarDroppedAttributes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		temp    metricdata.Temporality
		maxSize int32
	}{
		{name: "Delta", temp: metricdata.DeltaTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize4", temp: metricdata.CumulativeTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize2", temp: metricdata.CumulativeTemporality, maxSize: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agg := Builder[int64]{
				Temporality: tc.temp,
				Filter:      attrFltr,
				ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
					return NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					)
				},
			}.BoundExponentialBucketHistogram(tc.maxSize, 20, false, false)

			bm := agg.Bind(alice) // alice has userAlice (kept) and adminTrue (dropped by attrFltr)
			bm(t.Context(), 42)

			var dest metricdata.Aggregation
			require.Equal(t, 1, agg.ComputeAggregation(&dest))
			eh, ok := dest.(metricdata.ExponentialHistogram[int64])
			require.True(t, ok)
			require.Len(t, eh.DataPoints, 1)
			assert.Equal(t, fltrAlice, eh.DataPoints[0].Attributes)
			assert.Equal(t, int64(42), eh.DataPoints[0].Sum)
			require.Len(t, eh.DataPoints[0].Exemplars, 1)
			assert.Equal(t, int64(42), eh.DataPoints[0].Exemplars[0].Value)
			assert.Equal(t, []attribute.KeyValue{adminTrue}, eh.DataPoints[0].Exemplars[0].FilteredAttributes)

			// For cumulative, second collection without new measurements preserves the exemplar.
			if tc.temp == metricdata.CumulativeTemporality {
				require.Equal(t, 1, agg.ComputeAggregation(&dest))
				eh = dest.(metricdata.ExponentialHistogram[int64])
				require.Len(t, eh.DataPoints, 1)
				require.Len(t, eh.DataPoints[0].Exemplars, 1)
				assert.Equal(t, int64(42), eh.DataPoints[0].Exemplars[0].Value)
			}
		})
	}
}

func TestBoundExponentialBucketHistogramNilReservoir(t *testing.T) {
	for _, tc := range []struct {
		name    string
		temp    metricdata.Temporality
		maxSize int32
	}{
		{name: "Delta", temp: metricdata.DeltaTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize4", temp: metricdata.CumulativeTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize2", temp: metricdata.CumulativeTemporality, maxSize: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agg := Builder[int64]{
				Temporality: tc.temp,
				ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
					return nil
				},
			}.BoundExponentialBucketHistogram(tc.maxSize, 20, false, false)

			bm := agg.Bind(alice)
			bm(t.Context(), 10)
			agg.Measure(t.Context(), 20, bob)

			var dest metricdata.Aggregation
			require.Equal(t, 2, agg.ComputeAggregation(&dest))
			eh := dest.(metricdata.ExponentialHistogram[int64])
			require.Len(t, eh.DataPoints, 2)
			for _, dp := range eh.DataPoints {
				assert.Empty(t, dp.Exemplars)
			}
		})
	}
}

func TestBoundDeltaExponentialBucketHistogramStaleExemplarsFiltered(t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	t.Run("Int64", func(t *testing.T) {
		c.Reset()
		testBoundDeltaExpoHistStaleExemplarsFiltered[int64](t)
	})
	t.Run("Float64", func(t *testing.T) {
		c.Reset()
		testBoundDeltaExpoHistStaleExemplarsFiltered[float64](t)
	})
}

func testBoundDeltaExpoHistStaleExemplarsFiltered[N int64 | float64](t *testing.T) {
	agg := Builder[N]{
		Temporality: metricdata.DeltaTemporality,
		Filter:      attrFltr,
		ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[N] {
			return &clockFilteredReservoir[N]{
				filter:    exemplar.TraceBasedFilter,
				reservoir: exemplar.NewFixedSizeReservoir(1),
			}
		},
	}.BoundExponentialBucketHistogram(4, 20, false, false)

	bm := agg.Bind(alice)
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x01, 0x02, 0x03, 0x04},
		SpanID:     trace.SpanID{0x05, 0x06, 0x07, 0x08},
		TraceFlags: trace.FlagsSampled,
	})
	sampledCtx := trace.ContextWithSpanContext(t.Context(), sc)

	collectPoint := func() metricdata.ExponentialHistogramDataPoint[N] {
		t.Helper()
		var dest metricdata.Aggregation
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		eh, ok := dest.(metricdata.ExponentialHistogram[N])
		require.True(t, ok)
		require.Len(t, eh.DataPoints, 1)
		return eh.DataPoints[0]
	}

	// Cycle 1 (buffer 0): sampled measurement produces an exemplar.
	bm(sampledCtx, 1)
	dp := collectPoint()
	assert.Equal(t, N(1), dp.Sum)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, N(1), dp.Exemplars[0].Value)
	assert.False(t, dp.Exemplars[0].Time.Before(dp.StartTime))

	// Cycle 2 (buffer 1): sampled measurement produces an exemplar.
	bm(sampledCtx, 2)
	dp = collectPoint()
	assert.Equal(t, N(2), dp.Sum)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, N(2), dp.Exemplars[0].Value)
	assert.False(t, dp.Exemplars[0].Time.Before(dp.StartTime))

	// Cycle 3 (buffer 0 reused): unsampled measurement must not leak cycle 1's exemplar.
	bm(t.Context(), 3)
	dp = collectPoint()
	assert.Equal(t, N(3), dp.Sum)
	assert.Empty(t, dp.Exemplars)

	// Cycle 4 (buffer 1 reused): unsampled measurement must not leak cycle 2's exemplar.
	bm(t.Context(), 4)
	dp = collectPoint()
	assert.Equal(t, N(4), dp.Sum)
	assert.Empty(t, dp.Exemplars)

	// Cycle 5 (buffer 0 reused): new sampled measurement produces a fresh exemplar.
	bm(sampledCtx, 5)
	dp = collectPoint()
	assert.Equal(t, N(5), dp.Sum)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, N(5), dp.Exemplars[0].Value)
	assert.False(t, dp.Exemplars[0].Time.Before(dp.StartTime))
}

func TestBoundDeltaExponentialBucketHistogramTimestampAfterBlockedBind(t *testing.T) {
	t.Run("Int64", testBoundDeltaExpoHistTimestampAfterBlockedBind[int64])
	t.Run("Float64", testBoundDeltaExpoHistTimestampAfterBlockedBind[float64])
}

func testBoundDeltaExpoHistTimestampAfterBlockedBind[N int64 | float64](t *testing.T) {
	origNow := now
	t.Cleanup(func() { now = origNow })

	var ticks atomic.Int64
	now = func() time.Time {
		return y2kPlus(ticks.Add(1) - 1)
	}

	bindEntered := make(chan struct{})
	releaseBind := make(chan struct{})
	var blockOnce sync.Once

	agg := Builder[N]{
		Temporality: metricdata.DeltaTemporality,
		Filter:      attrFltr,
		ReservoirFunc: func(attrs attribute.Set) FilteredExemplarReservoir[N] {
			if attrs.Equals(&fltrBob) {
				blockOnce.Do(func() {
					close(bindEntered)
					<-releaseBind
				})
			}
			return &clockFilteredReservoir[N]{
				filter:    exemplar.AlwaysOnFilter,
				reservoir: exemplar.NewFixedSizeReservoir(1),
			}
		},
	}.BoundExponentialBucketHistogram(4, 20, false, false)

	bmAlice := agg.Bind(alice)

	bindDone := make(chan struct{})
	go func() {
		defer close(bindDone)
		_ = agg.Bind(bob)
	}()
	<-bindEntered

	collectStarted := make(chan struct{})
	collectDone := make(chan metricdata.Aggregation, 1)
	go func() {
		var dest metricdata.Aggregation
		close(collectStarted)
		agg.ComputeAggregation(&dest)
		collectDone <- dest
	}()
	<-collectStarted
	// Give ComputeAggregation time to reach pinMux before recording into the outgoing buffer.
	time.Sleep(10 * time.Millisecond)

	bmAlice(t.Context(), 5)
	close(releaseBind)
	<-bindDone

	select {
	case dest := <-collectDone:
		eh, ok := dest.(metricdata.ExponentialHistogram[N])
		require.True(t, ok)
		require.Len(t, eh.DataPoints, 1)
		dp := eh.DataPoints[0]
		assert.Equal(t, fltrAlice, dp.Attributes)
		assert.Equal(t, N(5), dp.Sum)
		assert.True(t, dp.StartTime.Before(dp.Time), "StartTime %v must be before Time %v", dp.StartTime, dp.Time)
		require.Len(t, dp.Exemplars, 1)
		assert.False(
			t,
			dp.Exemplars[0].Time.Before(dp.StartTime),
			"exemplar time %v must not be before StartTime %v",
			dp.Exemplars[0].Time,
			dp.StartTime,
		)
		assert.False(
			t,
			dp.Exemplars[0].Time.After(dp.Time),
			"exemplar time %v must not be after Time %v",
			dp.Exemplars[0].Time,
			dp.Time,
		)
	case <-time.After(5 * time.Second):
		t.Fatal("ComputeAggregation hung waiting for Bind")
	}
}

type callbackFilteredReservoir[N int64 | float64] struct {
	base      FilteredExemplarReservoir[N]
	onOffer   func(ctx context.Context, val N, lazy lazyFilteredAttributes)
	onCollect func(dest *[]exemplar.Exemplar)
}

func (r *callbackFilteredReservoir[N]) Offer(ctx context.Context, val N, lazy lazyFilteredAttributes) {
	if r.onOffer != nil {
		r.onOffer(ctx, val, lazy)
	}
	if r.base != nil {
		r.base.Offer(ctx, val, lazy)
	}
}

func (r *callbackFilteredReservoir[N]) Collect(dest *[]exemplar.Exemplar) {
	if r.onCollect != nil {
		r.onCollect(dest)
	}
	if r.base != nil {
		r.base.Collect(dest)
	}
}

func TestBoundDeltaExponentialBucketHistogramExemplarCallbacksCanBind(t *testing.T) {
	collectWithTimeout := func(t *testing.T, out ComputeAggregation) metricdata.ExponentialHistogram[int64] {
		t.Helper()
		done := make(chan metricdata.Aggregation, 1)
		go func() {
			var dest metricdata.Aggregation
			out(&dest)
			done <- dest
		}()
		select {
		case dest := <-done:
			eh, ok := dest.(metricdata.ExponentialHistogram[int64])
			require.True(t, ok)
			return eh
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation deadlocked while exemplar callback called Bind")
			return metricdata.ExponentialHistogram[int64]{}
		}
	}

	t.Run("CollectCallsBind", func(t *testing.T) {
		ctx := t.Context()
		var agg BoundExponentialBucketHistogram[int64]
		var bmBob BoundMeasure[int64]
		var bindOnce sync.Once

		agg = Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &callbackFilteredReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onCollect: func(*[]exemplar.Exemplar) {
						bindOnce.Do(func() {
							// Re-bind existing series and bind + record a new series during Collect.
							_ = agg.Bind(alice)
							bmBob = agg.Bind(bob)
							bmBob(ctx, 7)
						})
					},
				}
			},
		}.BoundExponentialBucketHistogram(4, 20, false, false)

		bmAlice := agg.Bind(alice)
		bmAlice(t.Context(), 3)

		eh := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 1)
		assert.Equal(t, fltrAlice, eh.DataPoints[0].Attributes)
		assert.Equal(t, int64(3), eh.DataPoints[0].Sum)
		require.Len(t, eh.DataPoints[0].Exemplars, 1)
		assert.Equal(t, int64(3), eh.DataPoints[0].Exemplars[0].Value)

		// Measurement recorded during Collect appears on the next cycle.
		eh = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 1)
		assert.Equal(t, fltrBob, eh.DataPoints[0].Attributes)
		assert.Equal(t, int64(7), eh.DataPoints[0].Sum)

		// Subsequent cycle exercises the second buffer for bmBob.
		require.NotNil(t, bmBob)
		bmBob(t.Context(), 11)
		eh = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 1)
		assert.Equal(t, fltrBob, eh.DataPoints[0].Attributes)
		assert.Equal(t, int64(11), eh.DataPoints[0].Sum)
	})

	t.Run("OfferCallsBindSameUnboundSeriesPreservesPendingMeasurement", func(t *testing.T) {
		origNow := now
		t.Cleanup(func() { now = origNow })

		var nowCalls atomic.Int32
		collectSwapping := make(chan struct{})
		now = func() time.Time {
			if nowCalls.Add(1) == 2 {
				close(collectSwapping)
			}
			return origNow()
		}

		var agg BoundExponentialBucketHistogram[int64]
		var bmAlice BoundMeasure[int64]
		offerEntered := make(chan struct{})
		var offerTriggered atomic.Bool

		agg = Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &callbackFilteredReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onOffer: func(ctx context.Context, _ int64, _ lazyFilteredAttributes) {
						if offerTriggered.CompareAndSwap(false, true) {
							close(offerEntered)
							<-collectSwapping
							bmAlice = agg.Bind(alice)
							_ = agg.Bind(alice)
							bmAlice(ctx, 20)
						}
					},
				}
			},
		}.BoundExponentialBucketHistogram(4, 20, false, false)

		measureDone := make(chan struct{})
		go func() {
			defer close(measureDone)
			agg.Measure(t.Context(), 10, alice)
		}()
		<-offerEntered

		// Cycle 1 must not deadlock and must preserve the draining unbound measurement.
		eh := collectWithTimeout(t, agg.ComputeAggregation)
		<-measureDone
		require.Len(t, eh.DataPoints, 1)
		assert.Equal(t, fltrAlice, eh.DataPoints[0].Attributes)
		assert.Equal(t, uint64(1), eh.DataPoints[0].Count)
		assert.Equal(t, int64(10), eh.DataPoints[0].Sum)
		require.Len(t, eh.DataPoints[0].Exemplars, 1)
		assert.Equal(t, int64(10), eh.DataPoints[0].Exemplars[0].Value)

		// Cycle 2 reports the bound measurement recorded into the new hot buffer during drain.
		eh = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 1)
		assert.Equal(t, fltrAlice, eh.DataPoints[0].Attributes)
		assert.Equal(t, uint64(1), eh.DataPoints[0].Count)
		assert.Equal(t, int64(20), eh.DataPoints[0].Sum)

		// Cycle 3 exercises the deferred cold entry flushed into buffer 0.
		require.NotNil(t, bmAlice)
		bmAlice(t.Context(), 30)
		eh = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 1)
		assert.Equal(t, fltrAlice, eh.DataPoints[0].Attributes)
		assert.Equal(t, uint64(1), eh.DataPoints[0].Count)
		assert.Equal(t, int64(30), eh.DataPoints[0].Sum)
	})

	t.Run("OfferCallsBindOverflowWhileDrainingPreservesPendingOverflow", func(t *testing.T) {
		origNow := now
		t.Cleanup(func() { now = origNow })

		var nowCalls atomic.Int32
		collectSwapping := make(chan struct{})
		now = func() time.Time {
			if nowCalls.Add(1) == 2 {
				close(collectSwapping)
			}
			return origNow()
		}

		var h *boundDeltaExpoHistogram[int64]
		var agg BoundExponentialBucketHistogram[int64]
		var bmDave BoundMeasure[int64]
		offerEntered := make(chan struct{})
		var offerTriggered atomic.Bool
		var wasDraining atomic.Bool

		b := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 2, // 1 concrete + 1 overflow
			ReservoirFunc: func(attrs attribute.Set) FilteredExemplarReservoir[int64] {
				if !attrs.Equals(&overflowSet) {
					return &dropRes[int64]{}
				}
				return &callbackFilteredReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onOffer: func(ctx context.Context, _ int64, _ lazyFilteredAttributes) {
						if offerTriggered.CompareAndSwap(false, true) {
							close(offerEntered)
							<-collectSwapping
							// Acquire and release pinMux to ensure collect has completed
							// startDrainLocked (flipping the hot buffer) before recording carol.
							h.vals.pinMux.Lock()
							wasDraining.Store(h.vals.draining)
							h.vals.pinMux.Unlock()
							// Fill concrete slot in new hot buffer, then bind dave to overflow.
							agg.Measure(ctx, 3, carol)
							bmDave = agg.Bind(dave)
							bmDave(ctx, 4)
						}
					},
				}
			},
		}
		h = newBoundDeltaExpoHistogram[int64](
			expoHistogramConfig{maxSize: 4, maxScale: 20},
			b.AggregationLimit,
			b.resFunc(),
		)
		agg = BoundExponentialBucketHistogram[int64]{
			Measure:            b.filter(h.measure),
			ComputeAggregation: h.collect,
			Bind:               b.bind(h.bind),
		}

		agg.Measure(t.Context(), 1, alice)
		measureDone := make(chan struct{})
		go func() {
			defer close(measureDone)
			agg.Measure(t.Context(), 2, bob)
		}()
		<-offerEntered

		// Cycle 1 preserves both concrete alice and draining unbound overflow bob.
		eh := collectWithTimeout(t, agg.ComputeAggregation)
		<-measureDone
		assert.True(t, wasDraining.Load())
		require.Len(t, eh.DataPoints, 2)
		gotSums := map[attribute.Set]int64{}
		for _, dp := range eh.DataPoints {
			gotSums[dp.Attributes] = dp.Sum
		}
		assert.Equal(t, map[attribute.Set]int64{
			fltrAlice:   1,
			overflowSet: 2,
		}, gotSums)

		// Cycle 2 reports carol (concrete) and bmDave (bound overflow) from buffer 1.
		eh = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 2)
		gotSums = map[attribute.Set]int64{}
		for _, dp := range eh.DataPoints {
			gotSums[dp.Attributes] = dp.Sum
		}
		assert.Equal(t, map[attribute.Set]int64{
			attribute.NewSet(userCarol): 3,
			overflowSet:                 4,
		}, gotSums)

		// Cycle 3 exercises flushed bound overflow in buffer 0 alongside a free concrete slot.
		require.NotNil(t, bmDave)
		bmDave(t.Context(), 5)
		agg.Measure(t.Context(), 6, alice)
		eh = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 2)
		gotSums = map[attribute.Set]int64{}
		for _, dp := range eh.DataPoints {
			gotSums[dp.Attributes] = dp.Sum
		}
		assert.Equal(t, map[attribute.Set]int64{
			fltrAlice:   6,
			overflowSet: 5,
		}, gotSums)
	})
}

func TestBoundExponentialBucketHistogramOfferPanicDoesNotHangCollect(t *testing.T) {
	collectWithTimeout := func(t *testing.T, out ComputeAggregation) metricdata.ExponentialHistogram[int64] {
		t.Helper()
		done := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			done <- out(&dest)
		}()
		select {
		case n := <-done:
			require.Equal(t, 1, n)
			eh, ok := dest.(metricdata.ExponentialHistogram[int64])
			require.True(t, ok)
			require.Len(t, eh.DataPoints, 1)
			return eh
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation hung after panic in Offer")
			return metricdata.ExponentialHistogram[int64]{}
		}
	}

	for _, mode := range []struct {
		name    string
		temp    metricdata.Temporality
		maxSize int32
	}{
		{name: "Delta", temp: metricdata.DeltaTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize4", temp: metricdata.CumulativeTemporality, maxSize: 4},
		{name: "Cumulative/MaxSize2", temp: metricdata.CumulativeTemporality, maxSize: 2},
	} {
		t.Run(mode.name, func(t *testing.T) {
			for _, tc := range []struct {
				name  string
				setup func(agg BoundExponentialBucketHistogram[int64]) func(ctx context.Context, v int64)
			}{
				{
					name: "Bound",
					setup: func(agg BoundExponentialBucketHistogram[int64]) func(ctx context.Context, v int64) {
						return agg.Bind(alice)
					},
				},
				{
					name: "Unbound",
					setup: func(agg BoundExponentialBucketHistogram[int64]) func(ctx context.Context, v int64) {
						return func(ctx context.Context, v int64) {
							agg.Measure(ctx, v, alice)
						}
					},
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					var shouldPanic atomic.Bool
					shouldPanic.Store(true)
					panicFilter := func(context.Context) bool {
						if shouldPanic.Load() {
							panic("offer panic")
						}
						return false
					}
					agg := Builder[int64]{
						Temporality: mode.temp,
						Filter:      attrFltr,
						ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
							return NewFilteredExemplarReservoir[int64](
								panicFilter,
								exemplar.NewFixedSizeReservoir(1),
							)
						},
					}.BoundExponentialBucketHistogram(mode.maxSize, 20, false, false)

					record := tc.setup(agg)
					assert.PanicsWithValue(t, "offer panic", func() {
						record(t.Context(), 5)
					})

					eh := collectWithTimeout(t, agg.ComputeAggregation)
					assert.Equal(t, int64(5), eh.DataPoints[0].Sum)

					// Subsequent non-panicking cycle must also stay balanced.
					shouldPanic.Store(false)
					record(t.Context(), 7)
					eh = collectWithTimeout(t, agg.ComputeAggregation)
					if mode.temp == metricdata.DeltaTemporality {
						assert.Equal(t, int64(7), eh.DataPoints[0].Sum)
					} else {
						assert.Equal(t, int64(12), eh.DataPoints[0].Sum)
					}
				})
			}
		})
	}

	t.Run("Delta/MixedDropExemplarsBuffers", func(t *testing.T) {
		var calls atomic.Int32
		panicFilter := func(context.Context) bool {
			panic("offer panic")
		}
		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				if calls.Add(1) == 1 {
					return &dropRes[int64]{}
				}
				return NewFilteredExemplarReservoir[int64](
					panicFilter,
					exemplar.NewFixedSizeReservoir(1),
				)
			},
		}.BoundExponentialBucketHistogram(4, 20, false, false)

		bm := agg.Bind(alice)
		// Cycle 1 uses buffer 0 (dropRes): does not panic.
		bm(t.Context(), 3)
		eh := collectWithTimeout(t, agg.ComputeAggregation)
		assert.Equal(t, int64(3), eh.DataPoints[0].Sum)

		// Cycle 2 uses buffer 1 (panicking reservoir): must still release wait group via defer.
		assert.PanicsWithValue(t, "offer panic", func() {
			bm(t.Context(), 9)
		})
		eh = collectWithTimeout(t, agg.ComputeAggregation)
		assert.Equal(t, int64(9), eh.DataPoints[0].Sum)
	})
}

func TestBoundExponentialBucketHistogramReservoirPanicSafety(t *testing.T) {
	fltrCarol := attribute.NewSet(userCarol)
	collectWithTimeout := func(t *testing.T, out ComputeAggregation) metricdata.ExponentialHistogram[int64] {
		t.Helper()
		done := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			done <- out(&dest)
		}()
		select {
		case <-done:
			eh, ok := dest.(metricdata.ExponentialHistogram[int64])
			require.True(t, ok)
			return eh
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation hung after ReservoirFunc panic")
			return metricdata.ExponentialHistogram[int64]{}
		}
	}

	for _, maxSize := range []int32{4, 2} {
		t.Run(fmt.Sprintf("CumulativeMaxSize%dDoesNotLeakCardinalitySlot", maxSize), func(t *testing.T) {
			var shouldPanic atomic.Bool
			shouldPanic.Store(true)
			agg := Builder[int64]{
				Temporality:      metricdata.CumulativeTemporality,
				Filter:           attrFltr,
				AggregationLimit: 3, // 2 concrete + 1 overflow
				ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
					if shouldPanic.Load() {
						panic("reservoir panic")
					}
					return &dropRes[int64]{}
				},
			}.BoundExponentialBucketHistogram(maxSize, 20, false, false)

			assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(alice) })
			assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(bob) })

			shouldPanic.Store(false)
			bmAlice := agg.Bind(alice)
			bmBob := agg.Bind(bob)
			bmAlice(t.Context(), 1)
			bmBob(t.Context(), 2)

			eh := collectWithTimeout(t, agg.ComputeAggregation)
			require.Len(t, eh.DataPoints, 2)
			attrs := []attribute.Set{eh.DataPoints[0].Attributes, eh.DataPoints[1].Attributes}
			assert.ElementsMatch(t, []attribute.Set{fltrAlice, fltrBob}, attrs)
		})
	}

	t.Run("DeltaHotBufferPanicReleasesLockAndSlot", func(t *testing.T) {
		var shouldPanic atomic.Bool
		shouldPanic.Store(true)
		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				if shouldPanic.Load() {
					panic("reservoir panic")
				}
				return &dropRes[int64]{}
			},
		}.BoundExponentialBucketHistogram(4, 20, false, false)

		assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(alice) })
		assert.Empty(t, collectWithTimeout(t, agg.ComputeAggregation).DataPoints)
		assert.Empty(t, collectWithTimeout(t, agg.ComputeAggregation).DataPoints)

		shouldPanic.Store(false)
		bmAlice := agg.Bind(alice)
		bmBob := agg.Bind(bob)
		bmAlice(t.Context(), 1)
		bmBob(t.Context(), 2)

		eh := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 2)
		attrs := []attribute.Set{eh.DataPoints[0].Attributes, eh.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrAlice, fltrBob}, attrs)
	})

	t.Run("DeltaColdBufferPanicIsAtomicAndPreservesLimit", func(t *testing.T) {
		var calls atomic.Int32
		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				if calls.Add(1) == 2 {
					panic("cold reservoir panic")
				}
				return &dropRes[int64]{}
			},
		}.BoundExponentialBucketHistogram(4, 20, false, false)

		assert.PanicsWithValue(t, "cold reservoir panic", func() { agg.Bind(alice) })

		bmBob := agg.Bind(bob)
		bmCarol := agg.Bind(carol)
		bmBob(t.Context(), 1)
		bmCarol(t.Context(), 2)

		eh := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 2)
		attrs := []attribute.Set{eh.DataPoints[0].Attributes, eh.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrBob, fltrCarol}, attrs)
	})

	t.Run("DeltaUnboundPromotionColdPanicDoesNotPinHot", func(t *testing.T) {
		var shouldPanic atomic.Bool
		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				if shouldPanic.Load() {
					panic("reservoir panic")
				}
				return &dropRes[int64]{}
			},
		}.BoundExponentialBucketHistogram(4, 20, false, false)

		agg.Measure(t.Context(), 5, alice)

		shouldPanic.Store(true)
		assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(alice) })

		eh := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 1)
		assert.Equal(t, fltrAlice, eh.DataPoints[0].Attributes)
		assert.Equal(t, int64(5), eh.DataPoints[0].Sum)

		assert.Empty(t, collectWithTimeout(t, agg.ComputeAggregation).DataPoints)
		shouldPanic.Store(false)
		bmBob := agg.Bind(bob)
		bmCarol := agg.Bind(carol)
		bmBob(t.Context(), 1)
		bmCarol(t.Context(), 2)

		eh = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, eh.DataPoints, 2)
		attrs := []attribute.Set{eh.DataPoints[0].Attributes, eh.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrBob, fltrCarol}, attrs)
	})
}

func TestBoundCumulativeExponentialBucketHistogramDelayedFirstMeasurement(t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	for _, maxSize := range []int32{4, 2} {
		for _, enabled := range []bool{false, true} {
			name := fmt.Sprintf("MaxSize%d/PerSeriesStartTime=%t", maxSize, enabled)
			t.Run(name, func(t *testing.T) {
				t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", strconv.FormatBool(enabled))
				c.Reset()

				agg := Builder[float64]{
					Temporality: metricdata.CumulativeTemporality,
					Filter:      attrFltr,
				}.BoundExponentialBucketHistogram(maxSize, 20, false, false)

				// Bind while clock is at tick 0; must not stamp startTime before first finite measurement.
				boundAlice := agg.Bind(alice)

				var got metricdata.Aggregation
				require.Equal(t, 0, agg.ComputeAggregation(&got))
				// Invalid measurements during idle cycles must not stamp startTime.
				boundAlice(t.Context(), math.NaN())
				boundAlice(t.Context(), math.Inf(1))
				require.Equal(t, 0, agg.ComputeAggregation(&got))

				// First finite measurement after delayed idle cycles.
				measurementTime := y2kPlus(c.ticks.Load())
				boundAlice(t.Context(), 42.0)

				require.Equal(t, 1, agg.ComputeAggregation(&got))
				eh, ok := got.(metricdata.ExponentialHistogram[float64])
				require.True(t, ok)
				require.Len(t, eh.DataPoints, 1)

				expectedStartTime := y2kPlus(0)
				if enabled {
					expectedStartTime = measurementTime
				}
				assert.Equal(t, expectedStartTime, eh.DataPoints[0].StartTime)
				assert.Equal(t, 42.0, eh.DataPoints[0].Sum)
			})
		}
	}
}

func TestBoundCumulativeExponentialBucketHistogramDefersStartTimeAtOrAfterCollect(t *testing.T) {
	for _, maxSize := range []int32{4, 2} {
		for _, tc := range []struct {
			name      string
			startTick int64
		}{
			{name: "AfterCollect", startTick: 2},
			{name: "EqualCollect", startTick: 1},
		} {
			t.Run(fmt.Sprintf("Int64/MaxSize%d/%s", maxSize, tc.name), func(t *testing.T) {
				testBoundCumulativeExpoHistDefersStartTimeAtOrAfterCollect[int64](t, maxSize, tc.startTick)
			})
			t.Run(fmt.Sprintf("Float64/MaxSize%d/%s", maxSize, tc.name), func(t *testing.T) {
				testBoundCumulativeExpoHistDefersStartTimeAtOrAfterCollect[float64](t, maxSize, tc.startTick)
			})
		}
	}
}

func testBoundCumulativeExpoHistDefersStartTimeAtOrAfterCollect[N int64 | float64](
	t *testing.T,
	maxSize int32,
	startTick int64,
) {
	t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
	require.True(t, x.PerSeriesStartTimestamps.Enabled())

	origNow := now
	t.Cleanup(func() { now = origNow })

	var calls atomic.Int64
	var triggerRecord func()
	var triggered atomic.Bool

	now = func() time.Time {
		call := calls.Add(1) - 1
		// Call 0: aggregator construction -> tick 0.
		// Call 1: first ComputeAggregation samples t -> tick 1, then triggers first measurement.
		// Call 2: first measurement stamps startTime -> startTick (1 equal, or 2 after).
		// Call 3: second ComputeAggregation samples t -> tick 3.
		if call == 1 {
			if triggerRecord != nil && triggered.CompareAndSwap(false, true) {
				triggerRecord()
			}
			return y2kPlus(1)
		}
		if call == 2 {
			return y2kPlus(startTick)
		}
		return y2kPlus(call)
	}

	agg := Builder[N]{
		Temporality: metricdata.CumulativeTemporality,
		Filter:      attrFltr,
		ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[N] {
			return NewFilteredExemplarReservoir[N](
				exemplar.AlwaysOnFilter,
				exemplar.NewFixedSizeReservoir(1),
			)
		},
	}.BoundExponentialBucketHistogram(maxSize, 20, false, false)

	boundAlice := agg.Bind(alice)
	triggerRecord = func() {
		boundAlice(t.Context(), 5)
	}

	// First collection samples t = y2kPlus(1); boundAlice starts at y2kPlus(startTick) >= t
	// and must be deferred rather than exported with StartTime >= Time.
	var got metricdata.Aggregation
	require.Equal(t, 0, agg.ComputeAggregation(&got))
	eh, ok := got.(metricdata.ExponentialHistogram[N])
	require.True(t, ok)
	assert.Empty(t, eh.DataPoints)

	// Next collection samples t = y2kPlus(3) > startTime and exports the deferred point and exemplar.
	require.Equal(t, 1, agg.ComputeAggregation(&got))
	eh, ok = got.(metricdata.ExponentialHistogram[N])
	require.True(t, ok)
	require.Len(t, eh.DataPoints, 1)
	dp := eh.DataPoints[0]
	assert.Equal(t, fltrAlice, dp.Attributes)
	assert.Equal(t, y2kPlus(startTick), dp.StartTime)
	assert.Equal(t, y2kPlus(3), dp.Time)
	assert.True(t, dp.StartTime.Before(dp.Time))
	assert.Equal(t, uint64(1), dp.Count)
	assert.Equal(t, N(5), dp.Sum)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, N(5), dp.Exemplars[0].Value)
}

func TestBoundExponentialBucketHistogramConcurrentSafe(t *testing.T) {
	t.Run("Int64/Delta", testBoundExpoHistConcurrentSafe[int64](metricdata.DeltaTemporality, 4))
	t.Run("Float64/Delta", testBoundExpoHistConcurrentSafe[float64](metricdata.DeltaTemporality, 4))
	t.Run("Int64/Cumulative", testBoundExpoHistConcurrentSafe[int64](metricdata.CumulativeTemporality, 4))
	t.Run("Float64/Cumulative", testBoundExpoHistConcurrentSafe[float64](metricdata.CumulativeTemporality, 4))
	t.Run("Int64/CumulativeMaxSize2", testBoundExpoHistConcurrentSafe[int64](metricdata.CumulativeTemporality, 2))
	t.Run("Float64/CumulativeMaxSize2", testBoundExpoHistConcurrentSafe[float64](metricdata.CumulativeTemporality, 2))
	t.Run("Int64/Cumulative/PerSeriesStartTimeEnabled", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
		testBoundExpoHistConcurrentSafe[int64](metricdata.CumulativeTemporality, 4)(t)
	})
	t.Run("Int64/CumulativeMaxSize2/PerSeriesStartTimeEnabled", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
		testBoundExpoHistConcurrentSafe[int64](metricdata.CumulativeTemporality, 2)(t)
	})
}

func testBoundExpoHistConcurrentSafe[N int64 | float64](
	temp metricdata.Temporality,
	maxSize int32,
) func(t *testing.T) {
	return func(t *testing.T) {
		agg := Builder[N]{
			Temporality:      temp,
			Filter:           attrFltr,
			AggregationLimit: 3,
		}.BoundExponentialBucketHistogram(maxSize, 20, false, false)
		in, out, bind := agg.Measure, agg.ComputeAggregation, agg.Bind

		ctx := t.Context()
		var wg sync.WaitGroup

		attrs := make([]attribute.Set, concurrentNumGoroutines)
		for i := range attrs {
			attrs[i] = attribute.NewSet(attribute.String(keyUser, strconv.Itoa(i)), adminTrue)
		}

		vals := getConcurrentVals[N]()

		// Pre-bind half the attribute sets before concurrent writes, and bind the
		// other half dynamically from inside the worker goroutines while also
		// mixing bound and unbound measurements.
		prebound := make([]BoundMeasure[N], concurrentNumGoroutines/2)
		for i := range prebound {
			prebound[i] = bind(attrs[i])
		}

		wg.Add(concurrentNumGoroutines)
		for i := range concurrentNumGoroutines {
			go func(id int) {
				defer wg.Done()
				attr := attrs[id]
				var bm BoundMeasure[N]
				if id < len(prebound) {
					bm = prebound[id]
				}

				for j := range concurrentNumRecords {
					v := vals[j%len(vals)]
					if bm == nil && j == len(vals) {
						bm = bind(attr)
					}
					if bm != nil && j%2 == 0 {
						bm(ctx, v)
					} else {
						in(ctx, v, attr)
					}
				}
			}(i)
		}

		var results []metricdata.Aggregation
		wg.Go(func() {
			for range concurrentNumRecords {
				got := new(metricdata.Aggregation)
				out(got)
				results = append(results, *got)
			}
		})

		wg.Wait()

		if temp == metricdata.CumulativeTemporality && x.PerSeriesStartTimestamps.Enabled() {
			// Ensure the clock advances past the last writer's startTime on
			// coarse-clock platforms (such as Windows) so the final collection
			// emits every series.
			for end := now(); !end.Before(now()); {
				time.Sleep(time.Millisecond)
			}
		}

		got := new(metricdata.Aggregation)
		out(got)
		results = append(results, *got)

		validateExponentialHistogram[N](t, results)
		if temp == metricdata.CumulativeTemporality && x.PerSeriesStartTimestamps.Enabled() {
			for _, res := range results {
				eh, ok := res.(metricdata.ExponentialHistogram[N])
				require.True(t, ok)
				for _, dp := range eh.DataPoints {
					assert.True(
						t,
						dp.StartTime.Before(dp.Time),
						"StartTime %v must be strictly before Time %v",
						dp.StartTime,
						dp.Time,
					)
				}
			}
		}
	}
}

func TestBoundExponentialBucketHistogramConcurrentMaxSize2Underflow(t *testing.T) {
	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		for _, maxSize := range []int32{1, 2} {
			t.Run(fmt.Sprintf("%s/maxSize=%d", temp, maxSize), func(t *testing.T) {
				var errCount atomic.Int64
				setErrorHandler(t, otel.ErrorHandlerFunc(func(error) {
					errCount.Add(1)
				}))

				agg := Builder[float64]{
					Temporality:      temp,
					Filter:           attrFltr,
					AggregationLimit: 3,
				}.BoundExponentialBucketHistogram(maxSize, 20, false, false)

				bm := agg.Bind(alice)
				ctx := t.Context()
				var wg sync.WaitGroup
				const numWriters = 6
				const numRecords = 50
				wg.Add(numWriters + 1)
				for i := range numWriters {
					go func(id int) {
						defer wg.Done()
						for j := range numRecords {
							switch (id + j) % 3 {
							case 0:
								bm(ctx, 0)
							case 1:
								bm(ctx, math.SmallestNonzeroFloat64)
							case 2:
								agg.Measure(ctx, math.MaxFloat64, alice)
							}
						}
					}(i)
				}
				go func() {
					defer wg.Done()
					dest := new(metricdata.Aggregation)
					for range 10 {
						agg.ComputeAggregation(dest)
					}
				}()
				wg.Wait()
				assert.Positive(t, errCount.Load(), "expected at least one scale underflow error")
			})
		}
	}
}

func TestBoundExponentialBucketHistogramOutOfRangeMaxScaleDoesNotHangCollect(t *testing.T) {
	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		for _, maxScale := range []int32{math.MinInt32, expoMaxScale + 1} {
			t.Run(fmt.Sprintf("%s/maxScale=%d", temp, maxScale), func(t *testing.T) {
				agg := Builder[float64]{
					Temporality: temp,
				}.BoundExponentialBucketHistogram(4, maxScale, false, false)

				bm := agg.Bind(alice)
				assert.Panics(t, func() {
					bm(t.Context(), 2.0)
				})
				// Record zero to bypass scale lookup and mark the series measured so
				// cumulative collection exercises its per-series wait group.
				bm(t.Context(), 0)

				done := make(chan int, 1)
				var dest metricdata.Aggregation
				go func() {
					done <- agg.ComputeAggregation(&dest)
				}()
				select {
				case n := <-done:
					require.Equal(t, 1, n)
					eh, ok := dest.(metricdata.ExponentialHistogram[float64])
					require.True(t, ok)
					require.Len(t, eh.DataPoints, 1)
					assert.Equal(t, uint64(1), eh.DataPoints[0].ZeroCount)
				case <-time.After(5 * time.Second):
					t.Fatal("ComputeAggregation hung after out-of-range maxScale panic")
				}
			})
		}
	}
}

func BenchmarkBoundExponentialBucketHistogram(b *testing.B) {
	const (
		maxSize  = 160
		maxScale = 20
		noMinMax = false
		noSum    = false
	)

	b.Run(
		"Int64/Cumulative",
		benchmarkBoundAggregate(func() (Measure[int64], ComputeAggregation, Binder[int64]) {
			h := Builder[int64]{
				Temporality: metricdata.CumulativeTemporality,
			}.BoundExponentialBucketHistogram(maxSize, maxScale, noMinMax, noSum)
			return h.Measure, h.ComputeAggregation, h.Bind
		}),
	)
	b.Run(
		"Int64/Delta",
		benchmarkBoundAggregate(func() (Measure[int64], ComputeAggregation, Binder[int64]) {
			h := Builder[int64]{
				Temporality: metricdata.DeltaTemporality,
			}.BoundExponentialBucketHistogram(maxSize, maxScale, noMinMax, noSum)
			return h.Measure, h.ComputeAggregation, h.Bind
		}),
	)
	b.Run(
		"Float64/Cumulative",
		benchmarkBoundAggregate(func() (Measure[float64], ComputeAggregation, Binder[float64]) {
			h := Builder[float64]{
				Temporality: metricdata.CumulativeTemporality,
			}.BoundExponentialBucketHistogram(maxSize, maxScale, noMinMax, noSum)
			return h.Measure, h.ComputeAggregation, h.Bind
		}),
	)
	b.Run(
		"Float64/Delta",
		benchmarkBoundAggregate(func() (Measure[float64], ComputeAggregation, Binder[float64]) {
			h := Builder[float64]{
				Temporality: metricdata.DeltaTemporality,
			}.BoundExponentialBucketHistogram(maxSize, maxScale, noMinMax, noSum)
			return h.Measure, h.ComputeAggregation, h.Bind
		}),
	)
}
