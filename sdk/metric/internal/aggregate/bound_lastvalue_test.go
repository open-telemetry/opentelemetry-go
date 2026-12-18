// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/internal/x"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest"
	"go.opentelemetry.io/otel/trace"
)

func assertLastValueDeltaEntrySmaller[N int64 | float64](t *testing.T) {
	t.Helper()
	resFunc := func(attribute.Set) FilteredExemplarReservoir[N] {
		return &dropRes[N]{}
	}
	dlv := newBoundDeltaLastValue[N](0, resFunc)
	clv := newBoundCumulativeLastValue[N](0, resFunc)
	lazy := newLazyFilteredAttributes(alice, nil)

	deltaEntry := dlv.vals.pin(lazy, dlv.initValue)[0]
	cumEntry := clv.values.pin(lazy, clv.initValue)
	require.NotNil(t, deltaEntry)
	require.NotNil(t, cumEntry)

	assert.Less(t, unsafe.Sizeof(*deltaEntry), unsafe.Sizeof(*cumEntry))
	assert.Less(
		t,
		unsafe.Sizeof(*deltaEntry)-unsafe.Sizeof(deltaEntry.val),
		unsafe.Sizeof(sync.Once{}),
	)
}

func TestBoundLastValueEntryDeltaSmallerThanCumulative(t *testing.T) {
	t.Run("Int64", assertLastValueDeltaEntrySmaller[int64])
	t.Run("Float64", assertLastValueDeltaEntrySmaller[float64])
}

func TestBoundLastValue(t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	t.Run("Int64/DeltaLastValue", testBoundDeltaLastValue[int64]())
	c.Reset()

	t.Run("Float64/DeltaLastValue", testBoundDeltaLastValue[float64]())
	c.Reset()

	t.Run("Int64/CumulativeLastValue", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "false")
		assert.False(t, x.PerSeriesStartTimestamps.Enabled())
		testBoundCumulativeLastValue[int64]()(t)
	})
	c.Reset()

	t.Run("Int64/CumulativeLastValue/PerSeriesStartTimeEnabled", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
		assert.True(t, x.PerSeriesStartTimestamps.Enabled())
		testBoundCumulativeLastValue[int64]()(t)
	})
	c.Reset()

	t.Run("Float64/CumulativeLastValue", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "false")
		assert.False(t, x.PerSeriesStartTimestamps.Enabled())
		testBoundCumulativeLastValue[float64]()(t)
	})
	c.Reset()

	t.Run("Float64/CumulativeLastValue/PerSeriesStartTimeEnabled", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
		assert.True(t, x.PerSeriesStartTimestamps.Enabled())
		testBoundCumulativeLastValue[float64]()(t)
	})
	c.Reset()
}

func testBoundDeltaLastValue[N int64 | float64]() func(t *testing.T) {
	return func(t *testing.T) {
		ctx := t.Context()
		agg := Builder[N]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3,
		}.BoundLastValue()
		in, out, bind := agg.Measure, agg.ComputeAggregation, agg.Bind

		boundAlice := bind(alice)
		boundBob := bind(bob)

		got := new(metricdata.Aggregation)

		// Step 0: Idle bound handles before any measurements do not report.
		assert.Equal(t, 0, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{},
		}, *got)

		// Step 1: Bound measurements + mixed unbound measurement on alice (last write wins).
		boundAlice(ctx, 1)
		boundBob(ctx, -1)
		in(ctx, 2, alice)
		boundBob(ctx, -10)

		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{
				{
					Attributes: fltrAlice,
					StartTime:  y2kPlus(1),
					Time:       y2kPlus(2),
					Value:      2,
				},
				{
					Attributes: fltrBob,
					StartTime:  y2kPlus(1),
					Time:       y2kPlus(2),
					Value:      -10,
				},
			},
		}, *got)

		// Step 2: Explicit zero measurements MUST still report, while an idle cycle does not.
		boundAlice(ctx, 5)
		boundAlice(ctx, 0)
		boundBob(ctx, 0)

		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{
				{
					Attributes: fltrAlice,
					StartTime:  y2kPlus(2),
					Time:       y2kPlus(3),
					Value:      0,
				},
				{
					Attributes: fltrBob,
					StartTime:  y2kPlus(2),
					Time:       y2kPlus(3),
					Value:      0,
				},
			},
		}, *got)

		// Step 3: Idle cycle resets and reports 0 data points.
		assert.Equal(t, 0, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{},
		}, *got)

		// Step 4: Cardinality limit enforcement across bound and unbound measurements.
		// alice and bob already hold the 2 concrete slots; carol (bound) and dave (unbound) overflow
		// into the same overflow series where the last write wins.
		boundCarol := bind(carol)
		boundAlice(ctx, 1)
		boundBob(ctx, 2)
		boundCarol(ctx, 3)
		in(ctx, 4, dave)

		assert.Equal(t, 3, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{
				{
					Attributes: fltrAlice,
					StartTime:  y2kPlus(4),
					Time:       y2kPlus(5),
					Value:      1,
				},
				{
					Attributes: fltrBob,
					StartTime:  y2kPlus(4),
					Time:       y2kPlus(5),
					Value:      2,
				},
				{
					Attributes: overflowSet,
					StartTime:  y2kPlus(4),
					Time:       y2kPlus(5),
					Value:      4,
				},
			},
		}, *got)

		// Step 5: Reverse overflow order (unbound before bound) verifies bound overwrites overflow.
		in(ctx, 9, dave)
		boundCarol(ctx, 6)

		assert.Equal(t, 1, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{
				{
					Attributes: overflowSet,
					StartTime:  y2kPlus(5),
					Time:       y2kPlus(6),
					Value:      6,
				},
			},
		}, *got)
	}
}

func testBoundCumulativeLastValue[N int64 | float64]() func(t *testing.T) {
	return func(t *testing.T) {
		ctx := t.Context()
		agg := Builder[N]{
			Temporality:      metricdata.CumulativeTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3,
		}.BoundLastValue()
		in, out, bind := agg.Measure, agg.ComputeAggregation, agg.Bind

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

		// Step 0: Idle bound handles before any measurements do not report.
		assert.Equal(t, 0, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{},
		}, *got)

		// Step 1: Bound + unbound measurements share the same series (last write wins).
		boundAlice(ctx, 1)
		boundBob(ctx, -1)
		in(ctx, 2, alice)
		boundBob(ctx, -10)

		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{
				{
					Attributes: fltrAlice,
					StartTime:  aliceStartTime,
					Time:       y2kPlus(4),
					Value:      2,
				},
				{
					Attributes: fltrBob,
					StartTime:  bobStartTime,
					Time:       y2kPlus(4),
					Value:      -10,
				},
			},
		}, *got)

		// Step 2: Cumulative temporality retains last values across idle cycles.
		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{
				{
					Attributes: fltrAlice,
					StartTime:  aliceStartTime,
					Time:       y2kPlus(5),
					Value:      2,
				},
				{
					Attributes: fltrBob,
					StartTime:  bobStartTime,
					Time:       y2kPlus(5),
					Value:      -10,
				},
			},
		}, *got)

		// Step 3: Subsequent measurements overwrite previous values (including explicit zero).
		boundAlice(ctx, 0)
		boundBob(ctx, 3)

		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{
				{
					Attributes: fltrAlice,
					StartTime:  aliceStartTime,
					Time:       y2kPlus(6),
					Value:      0,
				},
				{
					Attributes: fltrBob,
					StartTime:  bobStartTime,
					Time:       y2kPlus(6),
					Value:      3,
				},
			},
		}, *got)

		// Step 4: Exceed cardinality limit via bound + unbound measurements (last write wins).
		boundCarol := bind(carol)
		boundCarol(ctx, 1)
		in(ctx, 5, dave)

		assert.Equal(t, 3, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
			DataPoints: []metricdata.DataPoint[N]{
				{
					Attributes: fltrAlice,
					StartTime:  aliceStartTime,
					Time:       y2kPlus(8),
					Value:      0,
				},
				{
					Attributes: fltrBob,
					StartTime:  bobStartTime,
					Time:       y2kPlus(8),
					Value:      3,
				},
				{
					Attributes: overflowSet,
					StartTime:  overflowStartTime,
					Time:       y2kPlus(8),
					Value:      5,
				},
			},
		}, *got)
	}
}

func TestBoundLastValueUnboundPromotion(t *testing.T) {
	t.Run("Delta", func(t *testing.T) {
		c := new(clock)
		t.Cleanup(c.Register())

		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3,
		}.BoundLastValue()

		// Record unbound first, then promote mid-cycle via Bind.
		agg.Measure(t.Context(), 10, alice)
		bm := agg.Bind(alice)

		var got metricdata.Aggregation
		require.Equal(t, 1, agg.ComputeAggregation(&got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[int64]{
			DataPoints: []metricdata.DataPoint[int64]{
				{
					Attributes: fltrAlice,
					StartTime:  y2kPlus(0),
					Time:       y2kPlus(1),
					Value:      10,
				},
			},
		}, got)

		// Next idle cycle must emit nothing (promoted bound handle was reset).
		require.Equal(t, 0, agg.ComputeAggregation(&got))

		// Subsequent bound measurement uses the promoted resident handle.
		bm(t.Context(), 25)
		require.Equal(t, 1, agg.ComputeAggregation(&got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[int64]{
			DataPoints: []metricdata.DataPoint[int64]{
				{
					Attributes: fltrAlice,
					StartTime:  y2kPlus(2),
					Time:       y2kPlus(3),
					Value:      25,
				},
			},
		}, got)
	})

	t.Run("CumulativePreservesStartTime", func(t *testing.T) {
		c := new(clock)
		t.Cleanup(c.Register())
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")

		agg := Builder[int64]{
			Temporality: metricdata.CumulativeTemporality,
			Filter:      attrFltr,
		}.BoundLastValue()

		// Unbound first measurement stamps start time at tick 1 (tick 0 is agg.start).
		agg.Measure(t.Context(), 10, alice)
		bm := agg.Bind(alice)

		var got metricdata.Aggregation
		require.Equal(t, 1, agg.ComputeAggregation(&got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[int64]{
			DataPoints: []metricdata.DataPoint[int64]{
				{
					Attributes: fltrAlice,
					StartTime:  y2kPlus(1),
					Time:       y2kPlus(2),
					Value:      10,
				},
			},
		}, got)

		// Bound update overwrites value while preserving the original series start time.
		bm(t.Context(), 20)
		require.Equal(t, 1, agg.ComputeAggregation(&got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[int64]{
			DataPoints: []metricdata.DataPoint[int64]{
				{
					Attributes: fltrAlice,
					StartTime:  y2kPlus(1),
					Time:       y2kPlus(3),
					Value:      20,
				},
			},
		}, got)
	})
}

func TestBoundLastValueExemplarDroppedAttributes(t *testing.T) {
	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		for _, mode := range []string{"Bound", "Unbound"} {
			t.Run(temp.String()+"/"+mode, func(t *testing.T) {
				agg := Builder[int64]{
					Temporality: temp,
					Filter:      attrFltr,
					ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
						return NewFilteredExemplarReservoir[int64](
							exemplar.AlwaysOnFilter,
							exemplar.NewFixedSizeReservoir(1),
						)
					},
				}.BoundLastValue()

				if mode == "Bound" {
					bm := agg.Bind(alice) // alice has userAlice (kept) and adminTrue (dropped by attrFltr)
					bm(t.Context(), 42)
				} else {
					agg.Measure(t.Context(), 42, alice)
				}

				var dest metricdata.Aggregation
				require.Equal(t, 1, agg.ComputeAggregation(&dest))
				g, ok := dest.(metricdata.Gauge[int64])
				require.True(t, ok)
				require.Len(t, g.DataPoints, 1)
				assert.Equal(t, fltrAlice, g.DataPoints[0].Attributes)
				assert.Equal(t, int64(42), g.DataPoints[0].Value)
				require.Len(t, g.DataPoints[0].Exemplars, 1)
				assert.Equal(t, int64(42), g.DataPoints[0].Exemplars[0].Value)
				assert.Equal(t, []attribute.KeyValue{adminTrue}, g.DataPoints[0].Exemplars[0].FilteredAttributes)
			})
		}
	}
}

func TestBoundDeltaLastValueStaleExemplarsFiltered(t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	t.Run("Int64", func(t *testing.T) {
		c.Reset()
		testBoundDeltaLastValueStaleExemplarsFiltered[int64](t)
	})
	t.Run("Float64", func(t *testing.T) {
		c.Reset()
		testBoundDeltaLastValueStaleExemplarsFiltered[float64](t)
	})
}

func testBoundDeltaLastValueStaleExemplarsFiltered[N int64 | float64](t *testing.T) {
	agg := Builder[N]{
		Temporality: metricdata.DeltaTemporality,
		Filter:      attrFltr,
		ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[N] {
			return &clockFilteredReservoir[N]{
				filter:    exemplar.TraceBasedFilter,
				reservoir: exemplar.NewFixedSizeReservoir(1),
			}
		},
	}.BoundLastValue()

	bm := agg.Bind(alice)
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x01, 0x02, 0x03, 0x04},
		SpanID:     trace.SpanID{0x05, 0x06, 0x07, 0x08},
		TraceFlags: trace.FlagsSampled,
	})
	sampledCtx := trace.ContextWithSpanContext(t.Context(), sc)

	var dest metricdata.Aggregation
	collectPoint := func() metricdata.DataPoint[N] {
		t.Helper()
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		g, ok := dest.(metricdata.Gauge[N])
		require.True(t, ok)
		require.Len(t, g.DataPoints, 1)
		return g.DataPoints[0]
	}

	// Cycle 1 (buffer 0): sampled measurement produces an exemplar.
	bm(sampledCtx, 1)
	dp := collectPoint()
	assert.Equal(t, N(1), dp.Value)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, N(1), dp.Exemplars[0].Value)
	assert.False(t, dp.Exemplars[0].Time.Before(dp.StartTime))

	// Cycle 2 (buffer 1): sampled measurement produces an exemplar.
	bm(sampledCtx, 2)
	dp = collectPoint()
	assert.Equal(t, N(2), dp.Value)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, N(2), dp.Exemplars[0].Value)
	assert.False(t, dp.Exemplars[0].Time.Before(dp.StartTime))

	// Cycle 3 (buffer 0 reused): unsampled measurement must not leak cycle 1's exemplar.
	bm(t.Context(), 3)
	dp = collectPoint()
	assert.Equal(t, N(3), dp.Value)
	assert.Empty(t, dp.Exemplars)

	// Cycle 4 (buffer 1 reused): unsampled measurement must not leak cycle 2's exemplar.
	bm(t.Context(), 4)
	dp = collectPoint()
	assert.Equal(t, N(4), dp.Value)
	assert.Empty(t, dp.Exemplars)

	// Cycle 5 (buffer 0 reused): new sampled measurement produces a fresh exemplar.
	bm(sampledCtx, 5)
	dp = collectPoint()
	assert.Equal(t, N(5), dp.Value)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, N(5), dp.Exemplars[0].Value)
	assert.False(t, dp.Exemplars[0].Time.Before(dp.StartTime))
}

func TestBoundDeltaLastValueOfferPanicDoesNotHangCollect(t *testing.T) {
	collectWithTimeout := func(t *testing.T, out ComputeAggregation) metricdata.Gauge[int64] {
		t.Helper()
		done := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			done <- out(&dest)
		}()
		select {
		case n := <-done:
			require.Equal(t, 1, n)
			g, ok := dest.(metricdata.Gauge[int64])
			require.True(t, ok)
			require.Len(t, g.DataPoints, 1)
			return g
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation hung after panic in Offer")
			return metricdata.Gauge[int64]{}
		}
	}

	t.Run("BoundAndUnboundSubsequentCycles", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			setup func(agg BoundLastValue[int64]) func(ctx context.Context, v int64)
		}{
			{
				name: "Bound",
				setup: func(agg BoundLastValue[int64]) func(ctx context.Context, v int64) {
					return agg.Bind(alice)
				},
			},
			{
				name: "Unbound",
				setup: func(agg BoundLastValue[int64]) func(ctx context.Context, v int64) {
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
					Temporality: metricdata.DeltaTemporality,
					Filter:      attrFltr,
					ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
						return NewFilteredExemplarReservoir[int64](
							panicFilter,
							exemplar.NewFixedSizeReservoir(1),
						)
					},
				}.BoundLastValue()

				record := tc.setup(agg)
				assert.PanicsWithValue(t, "offer panic", func() {
					record(t.Context(), 5)
				})

				g := collectWithTimeout(t, agg.ComputeAggregation)
				assert.Equal(t, int64(5), g.DataPoints[0].Value)

				// Subsequent non-panicking cycle on the swapped buffer must also stay balanced.
				shouldPanic.Store(false)
				record(t.Context(), 7)
				g = collectWithTimeout(t, agg.ComputeAggregation)
				assert.Equal(t, int64(7), g.DataPoints[0].Value)
			})
		}
	})

	t.Run("MixedDropExemplarsBuffers", func(t *testing.T) {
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
		}.BoundLastValue()

		bm := agg.Bind(alice)
		// Cycle 1 uses buffer 0 (dropRes): does not panic.
		bm(t.Context(), 3)
		g := collectWithTimeout(t, agg.ComputeAggregation)
		assert.Equal(t, int64(3), g.DataPoints[0].Value)

		// Cycle 2 uses buffer 1 (panicking reservoir): must still release wait group via defer.
		assert.PanicsWithValue(t, "offer panic", func() {
			bm(t.Context(), 9)
		})
		g = collectWithTimeout(t, agg.ComputeAggregation)
		assert.Equal(t, int64(9), g.DataPoints[0].Value)
	})
}

func TestBoundLastValueReservoirPanicSafety(t *testing.T) {
	fltrCarol := attribute.NewSet(userCarol)
	collectWithTimeout := func(t *testing.T, out ComputeAggregation) metricdata.Gauge[int64] {
		t.Helper()
		done := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			done <- out(&dest)
		}()
		select {
		case <-done:
			g, ok := dest.(metricdata.Gauge[int64])
			require.True(t, ok)
			return g
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation hung after ReservoirFunc panic")
			return metricdata.Gauge[int64]{}
		}
	}

	t.Run("CumulativeDoesNotLeakCardinalitySlot", func(t *testing.T) {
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
		}.BoundLastValue()

		assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(alice) })
		assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(bob) })

		shouldPanic.Store(false)
		bmAlice := agg.Bind(alice)
		bmBob := agg.Bind(bob)
		bmAlice(t.Context(), 1)
		bmBob(t.Context(), 2)

		g := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, g.DataPoints, 2)
		attrs := []attribute.Set{g.DataPoints[0].Attributes, g.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrAlice, fltrBob}, attrs)
	})

	t.Run("DeltaColdBufferPanicIsAtomicAndPreservesLimit", func(t *testing.T) {
		var calls atomic.Int32
		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3, // 2 concrete + 1 overflow
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				if calls.Add(1) == 2 {
					panic("cold reservoir panic")
				}
				return &dropRes[int64]{}
			},
		}.BoundLastValue()

		assert.PanicsWithValue(t, "cold reservoir panic", func() { agg.Bind(alice) })

		bmBob := agg.Bind(bob)
		bmCarol := agg.Bind(carol)
		bmBob(t.Context(), 1)
		bmCarol(t.Context(), 2)

		g := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, g.DataPoints, 2)
		attrs := []attribute.Set{g.DataPoints[0].Attributes, g.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrBob, fltrCarol}, attrs)
	})
}

func TestBoundCumulativeLastValueDelayedFirstMeasurement(t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	for _, enabled := range []bool{false, true} {
		name := "PerSeriesStartTimeDisabled"
		if enabled {
			name = "PerSeriesStartTimeEnabled"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", strconv.FormatBool(enabled))
			c.Reset()

			agg := Builder[int64]{
				Temporality: metricdata.CumulativeTemporality,
				Filter:      attrFltr,
			}.BoundLastValue()

			// Binding must not record a start timestamp before the first measurement.
			boundAlice := agg.Bind(alice)

			var got metricdata.Aggregation
			require.Equal(t, 0, agg.ComputeAggregation(&got))
			require.Equal(t, 0, agg.ComputeAggregation(&got))

			// First measurement (explicit 0) after idle cycles must report with measurement timestamp.
			measurementTime := y2kPlus(c.ticks.Load())
			boundAlice(t.Context(), 0)

			require.Equal(t, 1, agg.ComputeAggregation(&got))
			g, ok := got.(metricdata.Gauge[int64])
			require.True(t, ok)
			require.Len(t, g.DataPoints, 1)

			expectedStartTime := y2kPlus(0)
			if enabled {
				expectedStartTime = measurementTime
			}
			assert.Equal(t, expectedStartTime, g.DataPoints[0].StartTime)
			assert.Equal(t, int64(0), g.DataPoints[0].Value)
		})
	}
}

func TestBoundCumulativeLastValueDeferSeriesStartedAfterCollect(t *testing.T) {
	t.Run("Int64", testBoundCumulativeLastValueDeferSeriesStartedAfterCollect[int64])
	t.Run("Float64", testBoundCumulativeLastValueDeferSeriesStartedAfterCollect[float64])
}

func testBoundCumulativeLastValueDeferSeriesStartedAfterCollect[N int64 | float64](t *testing.T) {
	t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")

	c := new(clock)
	origNow := now
	t.Cleanup(func() { now = origNow })

	var onCollectNow func()
	now = func() time.Time {
		ts := c.Now()
		if fn := onCollectNow; fn != nil {
			onCollectNow = nil
			fn()
		}
		return ts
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
	}.BoundLastValue()

	// Bind alice while idle (no start timestamp yet).
	boundAlice := agg.Bind(alice)

	// Simulate alice recording for the first time after collect captures t (tick 1)
	// but before collect visits the entry; alice gets StartTime at tick 2 (> tick 1).
	onCollectNow = func() {
		boundAlice(t.Context(), 42)
	}

	var got metricdata.Aggregation
	require.Equal(t, 0, agg.ComputeAggregation(&got))
	metricdatatest.AssertAggregationsEqual(t, metricdata.Gauge[N]{
		DataPoints: []metricdata.DataPoint[N]{},
	}, got)

	// The next collection (tick 3 >= tick 2) must emit alice with its original StartTime, value, and exemplar.
	require.Equal(t, 1, agg.ComputeAggregation(&got))
	g, ok := got.(metricdata.Gauge[N])
	require.True(t, ok)
	require.Len(t, g.DataPoints, 1)
	dp := g.DataPoints[0]
	assert.Equal(t, fltrAlice, dp.Attributes)
	assert.Equal(t, y2kPlus(2), dp.StartTime)
	assert.Equal(t, y2kPlus(3), dp.Time)
	assert.False(t, dp.StartTime.After(dp.Time))
	assert.Equal(t, N(42), dp.Value)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, N(42), dp.Exemplars[0].Value)
}

func TestBoundLastValueCollectOutputSizing(t *testing.T) {
	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		t.Run(temp.String()+"/Int64", func(t *testing.T) {
			testBoundLastValueCollectOutputSizing[int64](t, temp)
		})
		t.Run(temp.String()+"/Float64", func(t *testing.T) {
			testBoundLastValueCollectOutputSizing[float64](t, temp)
		})
	}
}

func testBoundLastValueCollectOutputSizing[N int64 | float64](
	t *testing.T,
	temp metricdata.Temporality,
) {
	const numIdle = 100

	agg := Builder[N]{
		Temporality: temp,
		ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[N] {
			return NewFilteredExemplarReservoir[N](
				exemplar.AlwaysOnFilter,
				exemplar.NewFixedSizeReservoir(1),
			)
		},
	}.BoundLastValue()

	handles := make([]BoundMeasure[N], numIdle)
	for i := range handles {
		handles[i] = agg.Bind(attribute.NewSet(attribute.Int("k", i)))
	}

	// Idle bindings with a fresh destination must not allocate output slice capacity.
	var fresh metricdata.Aggregation
	require.Equal(t, 0, agg.ComputeAggregation(&fresh))
	g, ok := fresh.(metricdata.Gauge[N])
	require.True(t, ok)
	assert.Empty(t, g.DataPoints)
	assert.Zero(t, cap(g.DataPoints))

	// Measuring a single handle grows output for measured entries, not all resident bindings.
	handles[0](t.Context(), 1)
	var singleDest metricdata.Aggregation
	require.Equal(t, 1, agg.ComputeAggregation(&singleDest))
	g, ok = singleDest.(metricdata.Gauge[N])
	require.True(t, ok)
	require.Len(t, g.DataPoints, 1)
	assert.Less(t, cap(g.DataPoints), numIdle)

	// Existing destination capacity (and exemplar slice capacity) is reused when available.
	prealloc := make([]metricdata.DataPoint[N], 1, 16)
	exBuf := make([]metricdata.Exemplar[N], 1, 4)
	prealloc[0].Exemplars = exBuf[:0]
	wantDataPtr := &prealloc[0]
	wantExPtr := &exBuf[0]

	reused := metricdata.Aggregation(metricdata.Gauge[N]{
		DataPoints: prealloc[:0],
	})
	handles[0](t.Context(), 2)
	require.Equal(t, 1, agg.ComputeAggregation(&reused))
	g, ok = reused.(metricdata.Gauge[N])
	require.True(t, ok)
	require.Len(t, g.DataPoints, 1)
	assert.Equal(t, 16, cap(g.DataPoints))
	assert.Same(t, wantDataPtr, &g.DataPoints[0])
	require.Len(t, g.DataPoints[0].Exemplars, 1)
	assert.Equal(t, 4, cap(g.DataPoints[0].Exemplars))
	assert.Same(t, wantExPtr, &g.DataPoints[0].Exemplars[0])
}

func TestBoundDeltaLastValueUnboundEntryReuseAndQuota(t *testing.T) {
	t.Run("Int64", testBoundDeltaLastValueUnboundEntryReuseAndQuota[int64])
	t.Run("Float64", testBoundDeltaLastValueUnboundEntryReuseAndQuota[float64])
}

func testBoundDeltaLastValueUnboundEntryReuseAndQuota[N int64 | float64](t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	var resCalls atomic.Int32
	lv := newBoundDeltaLastValue[N](3, func(attribute.Set) FilteredExemplarReservoir[N] {
		resCalls.Add(1)
		return &clockFilteredReservoir[N]{
			filter:    exemplar.TraceBasedFilter,
			reservoir: exemplar.NewFixedSizeReservoir(1),
		}
	})
	b := Builder[N]{
		Temporality:      metricdata.DeltaTemporality,
		Filter:           attrFltr,
		AggregationLimit: 3, // 2 concrete + 1 overflow
	}
	in := b.filter(lv.measure)
	bind := b.bind(lv.bind)
	out := lv.collect

	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x01, 0x02, 0x03, 0x04},
		SpanID:     trace.SpanID{0x05, 0x06, 0x07, 0x08},
		TraceFlags: trace.FlagsSampled,
	})
	sampledCtx := trace.ContextWithSpanContext(t.Context(), sc)

	boundAlice := bind(alice) // 2 reservoir calls (hot + cold)
	require.Equal(t, int32(2), resCalls.Load())

	var got metricdata.Aggregation
	// Cycles 1 and 2 populate bob in both hot/cold buffers (+2 reservoir calls = 4).
	boundAlice(t.Context(), 1)
	in(sampledCtx, 10, bob)
	require.Equal(t, 2, out(&got))

	boundAlice(t.Context(), 2)
	in(sampledCtx, 20, bob)
	require.Equal(t, 2, out(&got))
	require.Equal(t, int32(4), resCalls.Load())

	// Cycles 3 and 4 reuse bob's cached unbound entries across both buffers without recreating reservoirs,
	// and must not leak earlier exemplars on unsampled recordings.
	for _, wantBob := range []N{30, 40} {
		boundAlice(t.Context(), 3)
		in(t.Context(), wantBob, bob)
		require.Equal(t, 2, out(&got))
		g, ok := got.(metricdata.Gauge[N])
		require.True(t, ok)
		var foundBob bool
		for _, dp := range g.DataPoints {
			if dp.Attributes.Equals(&fltrBob) {
				foundBob = true
				assert.Equal(t, wantBob, dp.Value)
				assert.Empty(t, dp.Exemplars)
			}
		}
		assert.True(t, foundBob)
	}
	assert.Equal(t, int32(4), resCalls.Load(), "recurring unbound series must reuse entries and reservoirs")

	// Cycle 5 (buffer 0): bob is idle, so carol must get the 2nd concrete slot while bob overflows if recorded after.
	fltrCarol := attribute.NewSet(userCarol)
	in(t.Context(), 50, carol)
	in(t.Context(), 60, bob)
	require.Equal(t, 2, out(&got))
	g, ok := got.(metricdata.Gauge[N])
	require.True(t, ok)
	byAttr := make(map[attribute.Distinct]N, len(g.DataPoints))
	for _, dp := range g.DataPoints {
		byAttr[dp.Attributes.Equivalent()] = dp.Value
	}
	assert.Equal(t, N(50), byAttr[fltrCarol.Equivalent()])
	assert.Equal(t, N(60), byAttr[overflowSet.Equivalent()])

	// Two idle collections on each buffer evict unused unbound entries (bob and carol) from both maps.
	for range 4 {
		require.Equal(t, 0, out(&got))
	}
	for i := range lv.vals.hotColdValMap {
		_, bobLoaded := lv.vals.hotColdValMap[i].Load(fltrBob.Equivalent())
		_, carolLoaded := lv.vals.hotColdValMap[i].Load(fltrCarol.Equivalent())
		_, aliceLoaded := lv.vals.hotColdValMap[i].Load(fltrAlice.Equivalent())
		assert.False(t, bobLoaded, "idle unbound bob should be evicted from buffer %d", i)
		assert.False(t, carolLoaded, "idle unbound carol should be evicted from buffer %d", i)
		assert.True(t, aliceLoaded, "bound alice must remain resident in buffer %d", i)
	}
}

func TestBoundLastValueConcurrentSafe(t *testing.T) {
	t.Run("Int64/DeltaLastValue", testBoundLastValueConcurrentSafe[int64](metricdata.DeltaTemporality))
	t.Run("Float64/DeltaLastValue", testBoundLastValueConcurrentSafe[float64](metricdata.DeltaTemporality))
	t.Run("Int64/CumulativeLastValue", testBoundLastValueConcurrentSafe[int64](metricdata.CumulativeTemporality))
	t.Run("Int64/CumulativeLastValue/PerSeriesStartTimeEnabled", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
		testBoundLastValueConcurrentSafe[int64](metricdata.CumulativeTemporality)(t)
	})
	t.Run("Float64/CumulativeLastValue", testBoundLastValueConcurrentSafe[float64](metricdata.CumulativeTemporality))
	t.Run("Float64/CumulativeLastValue/PerSeriesStartTimeEnabled", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
		testBoundLastValueConcurrentSafe[float64](metricdata.CumulativeTemporality)(t)
	})
}

func testBoundLastValueConcurrentSafe[N int64 | float64](temp metricdata.Temporality) func(t *testing.T) {
	return func(t *testing.T) {
		agg := Builder[N]{
			Temporality:      temp,
			Filter:           attrFltr,
			AggregationLimit: 3,
		}.BoundLastValue()
		in, out, bind := agg.Measure, agg.ComputeAggregation, agg.Bind

		ctx := t.Context()
		var wg sync.WaitGroup

		attrs := make([]attribute.Set, concurrentNumGoroutines)
		for i := range attrs {
			attrs[i] = attribute.NewSet(attribute.String(keyUser, strconv.Itoa(i)), adminTrue)
		}

		vals := getConcurrentVals[N]()

		// Pre-bind 1 of 2 concrete slots before concurrent writes, bind 1 additional
		// handle mid-run, and leave remaining goroutines unbound so concrete and overflow
		// unbound caching, reactivation, promotion, and eviction all run concurrently under -race.
		prebound := make([]BoundMeasure[N], 1)
		prebound[0] = bind(attrs[0])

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
					if id == 1 && j == concurrentNumRecords/2 {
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

		got := new(metricdata.Aggregation)
		out(got)
		results = append(results, *got)

		validateGauge[N](t, results)
		for _, agg := range results {
			g, ok := agg.(metricdata.Gauge[N])
			require.True(t, ok)
			for _, dp := range g.DataPoints {
				assert.False(t, dp.StartTime.IsZero(), "collected data point must have non-zero StartTime")
				assert.False(t, dp.StartTime.After(dp.Time), "collected data point must not have StartTime after Time")
			}
		}
	}
}

func BenchmarkBoundLastValue(b *testing.B) {
	b.Run(
		"Int64/Cumulative",
		benchmarkBoundAggregate(func() (Measure[int64], ComputeAggregation, Binder[int64]) {
			lv := Builder[int64]{
				Temporality: metricdata.CumulativeTemporality,
			}.BoundLastValue()
			return lv.Measure, lv.ComputeAggregation, lv.Bind
		}),
	)
	b.Run(
		"Int64/Delta",
		benchmarkBoundAggregate(func() (Measure[int64], ComputeAggregation, Binder[int64]) {
			lv := Builder[int64]{
				Temporality: metricdata.DeltaTemporality,
			}.BoundLastValue()
			return lv.Measure, lv.ComputeAggregation, lv.Bind
		}),
	)
	b.Run(
		"Float64/Cumulative",
		benchmarkBoundAggregate(func() (Measure[float64], ComputeAggregation, Binder[float64]) {
			lv := Builder[float64]{
				Temporality: metricdata.CumulativeTemporality,
			}.BoundLastValue()
			return lv.Measure, lv.ComputeAggregation, lv.Bind
		}),
	)
	b.Run(
		"Float64/Delta",
		benchmarkBoundAggregate(func() (Measure[float64], ComputeAggregation, Binder[float64]) {
			lv := Builder[float64]{
				Temporality: metricdata.DeltaTemporality,
			}.BoundLastValue()
			return lv.Measure, lv.ComputeAggregation, lv.Bind
		}),
	)
}

func BenchmarkBoundLastValueMixedCycle(b *testing.B) {
	b.Run(
		"Int64/Delta",
		benchmarkBoundMixedCycle(func() (Measure[int64], ComputeAggregation, Binder[int64]) {
			lv := Builder[int64]{
				Temporality: metricdata.DeltaTemporality,
			}.BoundLastValue()
			return lv.Measure, lv.ComputeAggregation, lv.Bind
		}),
	)
	b.Run(
		"Float64/Delta",
		benchmarkBoundMixedCycle(func() (Measure[float64], ComputeAggregation, Binder[float64]) {
			lv := Builder[float64]{
				Temporality: metricdata.DeltaTemporality,
			}.BoundLastValue()
			return lv.Measure, lv.ComputeAggregation, lv.Bind
		}),
	)
}

func benchmarkBoundMixedCycle[N int64 | float64](
	factory func() (Measure[N], ComputeAggregation, Binder[N]),
) func(*testing.B) {
	return func(b *testing.B) {
		const (
			numBound   = 1
			numUnbound = 99
		)
		ctx := b.Context()
		boundAttr := attribute.NewSet(attribute.Int("value", 0))
		unboundAttrs := make([]attribute.Set, numUnbound)
		for i := range unboundAttrs {
			unboundAttrs[i] = attribute.NewSet(attribute.Int("value", i+numBound))
		}

		meas, comp, binder := factory()
		bm := binder(boundAttr)
		got := &bmarkRes

		// Warm up both hot/cold buffers so steady-state entry reuse is measured.
		for range 2 {
			bm(ctx, 1)
			for _, attr := range unboundAttrs {
				meas(ctx, 1, attr)
			}
			comp(got)
		}

		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			bm(ctx, 1)
			for _, attr := range unboundAttrs {
				meas(ctx, 1, attr)
			}
			comp(got)
		}
	}
}
