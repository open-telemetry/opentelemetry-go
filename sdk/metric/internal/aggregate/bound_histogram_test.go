// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"math"
	"runtime"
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

func TestBoundHistogramEntryDeltaSmallerThanCumulative(t *testing.T) {
	assertSmaller := func(t *testing.T, deltaSize, cumSize, deltaValSize uintptr) {
		t.Helper()
		assert.Less(t, deltaSize, cumSize)
		assert.Less(t, deltaSize-deltaValSize, unsafe.Sizeof(sync.Once{}))
	}

	t.Run("Int64", func(t *testing.T) {
		var d boundEntry[histogramPoint[int64]]
		var c boundEntry[boundCumulativeHistogramPoint[int64]]
		assertSmaller(t, unsafe.Sizeof(d), unsafe.Sizeof(c), unsafe.Sizeof(d.val))
	})
	t.Run("Float64", func(t *testing.T) {
		var d boundEntry[histogramPoint[float64]]
		var c boundEntry[boundCumulativeHistogramPoint[float64]]
		assertSmaller(t, unsafe.Sizeof(d), unsafe.Sizeof(c), unsafe.Sizeof(d.val))
	})
}

type boundHistMode struct {
	name     string
	noMinMax bool
	noSum    bool
}

func TestBoundExplicitBucketHistogram(t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	modes := []boundHistMode{
		{name: "MinMax/Sum", noMinMax: false, noSum: false},
		{name: "MinMax/NoSum", noMinMax: false, noSum: true},
		{name: "NoMinMax/Sum", noMinMax: true, noSum: false},
		{name: "NoMinMax/NoSum", noMinMax: true, noSum: true},
	}

	for _, m := range modes {
		t.Run("Int64/Delta/"+m.name, func(t *testing.T) {
			c.Reset()
			testBoundDeltaHist[int64](m)(t)
		})
		t.Run("Float64/Delta/"+m.name, func(t *testing.T) {
			c.Reset()
			testBoundDeltaHist[float64](m)(t)
		})
		for _, perSeries := range []bool{false, true} {
			suffix := ""
			if perSeries {
				suffix = "/PerSeriesStartTimeEnabled"
			}
			t.Run("Int64/Cumulative/"+m.name+suffix, func(t *testing.T) {
				t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", strconv.FormatBool(perSeries))
				assert.Equal(t, perSeries, x.PerSeriesStartTimestamps.Enabled())
				c.Reset()
				testBoundCumulativeHist[int64](m)(t)
			})
			t.Run("Float64/Cumulative/"+m.name+suffix, func(t *testing.T) {
				t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", strconv.FormatBool(perSeries))
				assert.Equal(t, perSeries, x.PerSeriesStartTimestamps.Enabled())
				c.Reset()
				testBoundCumulativeHist[float64](m)(t)
			})
		}
	}
}

func makeBoundHistPoint[N int64 | float64](
	a attribute.Set,
	bucketCounts []uint64,
	minVal, maxVal, sumVal N,
	m boundHistMode,
	start, ts time.Time,
) metricdata.HistogramDataPoint[N] {
	var count uint64
	for _, c := range bucketCounts {
		count += c
	}
	dp := metricdata.HistogramDataPoint[N]{
		Attributes:   a,
		StartTime:    start,
		Time:         ts,
		Count:        count,
		Bounds:       bounds,
		BucketCounts: bucketCounts,
	}
	if !m.noSum {
		dp.Sum = sumVal
	}
	if !m.noMinMax {
		dp.Min = metricdata.NewExtrema(minVal)
		dp.Max = metricdata.NewExtrema(maxVal)
	}
	return dp
}

func testBoundDeltaHist[N int64 | float64](m boundHistMode) func(t *testing.T) {
	return func(t *testing.T) {
		ctx := t.Context()
		agg := Builder[N]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3,
		}.BoundExplicitBucketHistogram(bounds, m.noMinMax, m.noSum)
		in, out, bind := agg.Measure, agg.ComputeAggregation, agg.Bind

		boundAlice := bind(alice)
		boundBob := bind(bob)

		got := new(metricdata.Aggregation)

		// Step 0: Idle bound handles before any measurements do not report.
		assert.Equal(t, 0, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.DeltaTemporality,
			DataPoints:  []metricdata.HistogramDataPoint[N]{},
		}, *got)

		// Step 1: Bound measurements + mixed unbound measurement on alice across buckets.
		// bounds = {1, 5} -> buckets: (-inf, 1], (1, 5], (5, +inf)
		boundAlice(ctx, 2)
		boundBob(ctx, 10)
		in(ctx, 6, alice)
		boundAlice(ctx, 1)
		boundBob(ctx, 10)

		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.DeltaTemporality,
			DataPoints: []metricdata.HistogramDataPoint[N]{
				makeBoundHistPoint[N](fltrAlice, []uint64{1, 1, 1}, 1, 6, 9, m, y2kPlus(1), y2kPlus(2)),
				makeBoundHistPoint[N](fltrBob, []uint64{0, 0, 2}, 10, 10, 20, m, y2kPlus(1), y2kPlus(2)),
			},
		}, *got)

		// Step 2: Explicit zero measurement reports and min/max/counts reset from Step 1.
		boundAlice(ctx, 0)
		boundBob(ctx, 3)

		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.DeltaTemporality,
			DataPoints: []metricdata.HistogramDataPoint[N]{
				makeBoundHistPoint[N](fltrAlice, []uint64{1, 0, 0}, 0, 0, 0, m, y2kPlus(2), y2kPlus(3)),
				makeBoundHistPoint[N](fltrBob, []uint64{0, 1, 0}, 3, 3, 3, m, y2kPlus(2), y2kPlus(3)),
			},
		}, *got)

		// Step 3: Idle cycle resets and reports 0 data points.
		assert.Equal(t, 0, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.DeltaTemporality,
			DataPoints:  []metricdata.HistogramDataPoint[N]{},
		}, *got)

		// Step 4: Cardinality limit enforcement across bound and unbound measurements.
		// alice and bob already hold the 2 concrete slots; carol (bound) and dave (unbound) overflow.
		boundCarol := bind(carol)
		boundAlice(ctx, 1)
		boundBob(ctx, 2)
		boundCarol(ctx, 1)
		in(ctx, 10, dave)

		assert.Equal(t, 3, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.DeltaTemporality,
			DataPoints: []metricdata.HistogramDataPoint[N]{
				makeBoundHistPoint[N](fltrAlice, []uint64{1, 0, 0}, 1, 1, 1, m, y2kPlus(4), y2kPlus(5)),
				makeBoundHistPoint[N](fltrBob, []uint64{0, 1, 0}, 2, 2, 2, m, y2kPlus(4), y2kPlus(5)),
				makeBoundHistPoint[N](overflowSet, []uint64{1, 0, 1}, 1, 10, 11, m, y2kPlus(4), y2kPlus(5)),
			},
		}, *got)
	}
}

func testBoundCumulativeHist[N int64 | float64](m boundHistMode) func(t *testing.T) {
	return func(t *testing.T) {
		ctx := t.Context()
		agg := Builder[N]{
			Temporality:      metricdata.CumulativeTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3,
		}.BoundExplicitBucketHistogram(bounds, m.noMinMax, m.noSum)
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
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.CumulativeTemporality,
			DataPoints:  []metricdata.HistogramDataPoint[N]{},
		}, *got)

		// Step 1: Bound + unbound measurements accumulate into the same series.
		boundAlice(ctx, 2)
		boundBob(ctx, 10)
		in(ctx, 6, alice)
		boundBob(ctx, 10)

		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.CumulativeTemporality,
			DataPoints: []metricdata.HistogramDataPoint[N]{
				makeBoundHistPoint[N](fltrAlice, []uint64{0, 1, 1}, 2, 6, 8, m, aliceStartTime, y2kPlus(4)),
				makeBoundHistPoint[N](fltrBob, []uint64{0, 0, 2}, 10, 10, 20, m, bobStartTime, y2kPlus(4)),
			},
		}, *got)

		// Step 2: Subsequent measurements accumulate and monotonically widen min/max.
		boundAlice(ctx, 1)
		boundBob(ctx, 3)

		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.CumulativeTemporality,
			DataPoints: []metricdata.HistogramDataPoint[N]{
				makeBoundHistPoint[N](fltrAlice, []uint64{1, 1, 1}, 1, 6, 9, m, aliceStartTime, y2kPlus(5)),
				makeBoundHistPoint[N](fltrBob, []uint64{0, 1, 2}, 3, 10, 23, m, bobStartTime, y2kPlus(5)),
			},
		}, *got)

		// Step 3: Idle cumulative cycle still reports accumulated data points.
		assert.Equal(t, 2, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.CumulativeTemporality,
			DataPoints: []metricdata.HistogramDataPoint[N]{
				makeBoundHistPoint[N](fltrAlice, []uint64{1, 1, 1}, 1, 6, 9, m, aliceStartTime, y2kPlus(6)),
				makeBoundHistPoint[N](fltrBob, []uint64{0, 1, 2}, 3, 10, 23, m, bobStartTime, y2kPlus(6)),
			},
		}, *got)

		// Step 4: Exceed cardinality limit via bound + unbound measurements.
		boundCarol := bind(carol)
		boundCarol(ctx, 1)
		in(ctx, 10, dave)

		assert.Equal(t, 3, out(got))
		metricdatatest.AssertAggregationsEqual(t, metricdata.Histogram[N]{
			Temporality: metricdata.CumulativeTemporality,
			DataPoints: []metricdata.HistogramDataPoint[N]{
				makeBoundHistPoint[N](fltrAlice, []uint64{1, 1, 1}, 1, 6, 9, m, aliceStartTime, y2kPlus(8)),
				makeBoundHistPoint[N](fltrBob, []uint64{0, 1, 2}, 3, 10, 23, m, bobStartTime, y2kPlus(8)),
				makeBoundHistPoint[N](overflowSet, []uint64{1, 0, 1}, 1, 10, 11, m, overflowStartTime, y2kPlus(8)),
			},
		}, *got)
	}
}

func TestBoundExplicitBucketHistogramDefaultTemporality(t *testing.T) {
	agg := Builder[int64]{}.BoundExplicitBucketHistogram(bounds, false, false)
	bm := agg.Bind(alice)
	bm(t.Context(), 3)

	var dest metricdata.Aggregation
	require.Equal(t, 1, agg.ComputeAggregation(&dest))
	h, ok := dest.(metricdata.Histogram[int64])
	require.True(t, ok)
	assert.Equal(t, metricdata.CumulativeTemporality, h.Temporality)
}

func TestBoundExplicitBucketHistogramUnboundToBoundPromotion(t *testing.T) {
	fltrCarol := attribute.NewSet(userCarol)

	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		t.Run(temp.String(), func(t *testing.T) {
			ctx := t.Context()
			agg := Builder[int64]{
				Temporality:      temp,
				Filter:           attrFltr,
				AggregationLimit: 3, // 2 concrete + 1 overflow
			}.BoundExplicitBucketHistogram(bounds, false, false)

			// Record unbound alice and bob first, then promote alice to bound.
			agg.Measure(ctx, 2, alice)
			agg.Measure(ctx, 4, bob)
			bmAlice := agg.Bind(alice)
			bmAlice(ctx, 10)

			var dest metricdata.Aggregation
			require.Equal(t, 2, agg.ComputeAggregation(&dest))
			h := dest.(metricdata.Histogram[int64])
			require.Len(t, h.DataPoints, 2)

			byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
			for _, dp := range h.DataPoints {
				byAttr[dp.Attributes] = dp
			}
			aliceDP := byAttr[fltrAlice]
			assert.Equal(t, uint64(2), aliceDP.Count)
			assert.Equal(t, int64(12), aliceDP.Sum)
			assert.Equal(t, []uint64{0, 1, 1}, aliceDP.BucketCounts)
			minV, ok := aliceDP.Min.Value()
			require.True(t, ok)
			assert.Equal(t, int64(2), minV)
			maxV, ok := aliceDP.Max.Value()
			require.True(t, ok)
			assert.Equal(t, int64(10), maxV)

			if temp == metricdata.DeltaTemporality {
				// Next cycle: unbound bob was evicted so carol takes the 2nd concrete slot,
				// while promoted alice stays pinned (idle -> not emitted, still holds slot 1).
				agg.Measure(ctx, 1, carol)
				agg.Measure(ctx, 1, dave) // overflows because alice (pinned) + carol fill both concrete slots
				require.Equal(t, 2, agg.ComputeAggregation(&dest))
				h = dest.(metricdata.Histogram[int64])
				attrs := []attribute.Set{h.DataPoints[0].Attributes, h.DataPoints[1].Attributes}
				assert.ElementsMatch(t, []attribute.Set{fltrCarol, overflowSet}, attrs)
			}
		})
	}
}

func TestBoundExplicitBucketHistogramBoundsImmutabilityAndEdgeCases(t *testing.T) {
	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		t.Run(temp.String()+"/SortedAndImmutable", func(t *testing.T) {
			inBounds := []float64{5, 1, 10}
			origInBounds := []float64{5, 1, 10}
			wantBounds := []float64{1, 5, 10}

			agg := Builder[int64]{
				Temporality: temp,
			}.BoundExplicitBucketHistogram(inBounds, false, false)

			// Caller slice must not be mutated in place.
			assert.Equal(t, origInBounds, inBounds)

			// Mutating caller slice must not affect internal boundaries.
			inBounds[0] = 999
			bm := agg.Bind(alice)
			bm(t.Context(), 5)

			var dest metricdata.Aggregation
			require.Equal(t, 1, agg.ComputeAggregation(&dest))
			h := dest.(metricdata.Histogram[int64])
			require.Len(t, h.DataPoints, 1)
			assert.Equal(t, wantBounds, h.DataPoints[0].Bounds)
			assert.Equal(t, []uint64{0, 1, 0, 0}, h.DataPoints[0].BucketCounts)

			// Mutating returned Bounds and BucketCounts must not affect internal state.
			h.DataPoints[0].Bounds[0] = -100
			h.DataPoints[0].BucketCounts[0] = 777

			bm(t.Context(), 1)
			var dest2 metricdata.Aggregation
			require.Equal(t, 1, agg.ComputeAggregation(&dest2))
			h2 := dest2.(metricdata.Histogram[int64])
			require.Len(t, h2.DataPoints, 1)
			assert.Equal(t, wantBounds, h2.DataPoints[0].Bounds)
			if temp == metricdata.DeltaTemporality {
				assert.Equal(t, []uint64{1, 0, 0, 0}, h2.DataPoints[0].BucketCounts)
			} else {
				assert.Equal(t, []uint64{1, 1, 0, 0}, h2.DataPoints[0].BucketCounts)
			}
		})

		for _, tc := range []struct {
			name   string
			bounds []float64
		}{
			{name: "NilBounds", bounds: nil},
			{name: "EmptyBounds", bounds: []float64{}},
		} {
			t.Run(temp.String()+"/"+tc.name, func(t *testing.T) {
				agg := Builder[float64]{
					Temporality: temp,
				}.BoundExplicitBucketHistogram(tc.bounds, false, false)
				bm := agg.Bind(alice)
				bm(t.Context(), -5.5)
				bm(t.Context(), 0)
				bm(t.Context(), 42.5)

				var dest metricdata.Aggregation
				require.Equal(t, 1, agg.ComputeAggregation(&dest))
				h := dest.(metricdata.Histogram[float64])
				require.Len(t, h.DataPoints, 1)
				assert.Equal(t, tc.bounds, h.DataPoints[0].Bounds)
				assert.Equal(t, uint64(3), h.DataPoints[0].Count)
				assert.Equal(t, []uint64{3}, h.DataPoints[0].BucketCounts)
				assert.InDelta(t, 37.0, h.DataPoints[0].Sum, 1e-9)
			})
		}
	}
}

func TestBoundExplicitBucketHistogramSpecialValuesParity(t *testing.T) {
	assertHistPointParity := func(
		t *testing.T,
		want, got metricdata.HistogramDataPoint[float64],
	) {
		t.Helper()
		assert.Equal(t, want.Attributes, got.Attributes)
		assert.Equal(t, want.Count, got.Count)
		assert.Equal(t, want.Bounds, got.Bounds)
		assert.Equal(t, want.BucketCounts, got.BucketCounts)
		if math.IsNaN(want.Sum) {
			assert.True(t, math.IsNaN(got.Sum), "expected NaN Sum, got %v", got.Sum)
		} else {
			assert.Equal(t, want.Sum, got.Sum)
		}
		wantMin, wantMinOK := want.Min.Value()
		gotMin, gotMinOK := got.Min.Value()
		assert.Equal(t, wantMinOK, gotMinOK)
		if wantMinOK {
			if math.IsNaN(wantMin) {
				assert.True(t, math.IsNaN(gotMin), "expected NaN Min, got %v", gotMin)
			} else {
				assert.Equal(t, wantMin, gotMin)
			}
		}
		wantMax, wantMaxOK := want.Max.Value()
		gotMax, gotMaxOK := got.Max.Value()
		assert.Equal(t, wantMaxOK, gotMaxOK)
		if wantMaxOK {
			if math.IsNaN(wantMax) {
				assert.True(t, math.IsNaN(gotMax), "expected NaN Max, got %v", gotMax)
			} else {
				assert.Equal(t, wantMax, gotMax)
			}
		}
	}

	sequences := []struct {
		name string
		vals []float64
	}{
		{name: "NegativeAndZero", vals: []float64{-10.5, 0.0, 1.0, 5.0, 5.5}},
		{name: "NaNFirst", vals: []float64{math.NaN(), 2.0}},
		{name: "NaNAfterFinite", vals: []float64{2.0, math.NaN(), 4.0}},
		{name: "Infinities", vals: []float64{math.Inf(-1), 3.0, math.Inf(1)}},
	}

	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		for _, seq := range sequences {
			t.Run(temp.String()+"/"+seq.name, func(t *testing.T) {
				ctx := t.Context()
				b := Builder[float64]{Temporality: temp}
				refIn, refOut := b.ExplicitBucketHistogram(bounds, false, false)
				boundAgg := b.BoundExplicitBucketHistogram(bounds, false, false)
				bm := boundAgg.Bind(alice)

				for _, v := range seq.vals {
					refIn(ctx, v, alice)
					bm(ctx, v)
				}

				var wantAgg, gotAgg metricdata.Aggregation
				require.Equal(t, 1, refOut(&wantAgg))
				require.Equal(t, 1, boundAgg.ComputeAggregation(&gotAgg))
				wantDP := wantAgg.(metricdata.Histogram[float64]).DataPoints[0]
				gotDP := gotAgg.(metricdata.Histogram[float64]).DataPoints[0]
				assertHistPointParity(t, wantDP, gotDP)
			})
		}
	}
}

func TestBoundExplicitBucketHistogramDatapointReuseNoStaleValues(t *testing.T) {
	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		t.Run(temp.String(), func(t *testing.T) {
			ctx := t.Context()
			// 1. Collect with sum, min/max, and exemplars enabled.
			agg1 := Builder[int64]{
				Temporality: temp,
				ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
					return NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					)
				},
			}.BoundExplicitBucketHistogram([]float64{1, 5}, false, false)
			bm1 := agg1.Bind(alice)
			bm1(ctx, 5)

			dest := new(metricdata.Aggregation)
			require.Equal(t, 1, agg1.ComputeAggregation(dest))
			h := (*dest).(metricdata.Histogram[int64])
			require.Len(t, h.DataPoints, 1)
			require.Equal(t, int64(5), h.DataPoints[0].Sum)
			_, defined := h.DataPoints[0].Min.Value()
			require.True(t, defined)
			require.Len(t, h.DataPoints[0].Exemplars, 1)

			// 2. Reuse dest for a histogram with noMinMax=true, noSum=true, different
			// bounds, and DropReservoir. No stale values may leak.
			agg2 := Builder[int64]{
				Temporality: temp,
			}.BoundExplicitBucketHistogram([]float64{10}, true, true)
			bm2 := agg2.Bind(bob)
			bm2(ctx, 7)

			require.Equal(t, 1, agg2.ComputeAggregation(dest))
			h = (*dest).(metricdata.Histogram[int64])
			require.Len(t, h.DataPoints, 1)
			assert.Equal(t, bob, h.DataPoints[0].Attributes)
			assert.Equal(t, []float64{10}, h.DataPoints[0].Bounds)
			assert.Equal(t, []uint64{1, 0}, h.DataPoints[0].BucketCounts)
			assert.Equal(t, int64(0), h.DataPoints[0].Sum, "stale Sum leaked")
			_, defined = h.DataPoints[0].Min.Value()
			assert.False(t, defined, "stale Min leaked")
			_, defined = h.DataPoints[0].Max.Value()
			assert.False(t, defined, "stale Max leaked")
			assert.Empty(t, h.DataPoints[0].Exemplars, "stale Exemplars leaked")
		})
	}
}

func TestBoundExplicitBucketHistogramExemplarDroppedAttributes(t *testing.T) {
	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		t.Run(temp.String(), func(t *testing.T) {
			agg := Builder[int64]{
				Temporality: temp,
				Filter:      attrFltr,
				ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
					return NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewHistogramReservoir(bounds),
					)
				},
			}.BoundExplicitBucketHistogram(bounds, false, false)

			// alice has userAlice (kept) and adminTrue (dropped by attrFltr).
			bm := agg.Bind(alice)
			bm(t.Context(), 3)
			// Also test unbound measure with exemplars on bob.
			agg.Measure(t.Context(), 10, bob)

			var dest metricdata.Aggregation
			require.Equal(t, 2, agg.ComputeAggregation(&dest))
			h, ok := dest.(metricdata.Histogram[int64])
			require.True(t, ok)
			require.Len(t, h.DataPoints, 2)

			byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
			for _, dp := range h.DataPoints {
				byAttr[dp.Attributes] = dp
			}
			aliceDP := byAttr[fltrAlice]
			assert.Equal(t, int64(3), aliceDP.Sum)
			require.Len(t, aliceDP.Exemplars, 1)
			assert.Equal(t, int64(3), aliceDP.Exemplars[0].Value)
			assert.Equal(t, []attribute.KeyValue{adminTrue}, aliceDP.Exemplars[0].FilteredAttributes)

			bobDP := byAttr[fltrBob]
			assert.Equal(t, int64(10), bobDP.Sum)
			require.Len(t, bobDP.Exemplars, 1)
			assert.Equal(t, int64(10), bobDP.Exemplars[0].Value)
			assert.Equal(t, []attribute.KeyValue{adminFalse}, bobDP.Exemplars[0].FilteredAttributes)
		})
	}
}

func TestBoundDeltaHistogramStaleExemplarsFiltered(t *testing.T) {
	c := new(clock)
	t.Cleanup(c.Register())

	t.Run("Int64", func(t *testing.T) {
		c.Reset()
		testBoundDeltaHistogramStaleExemplarsFiltered[int64](t)
	})
	t.Run("Float64", func(t *testing.T) {
		c.Reset()
		testBoundDeltaHistogramStaleExemplarsFiltered[float64](t)
	})
}

func testBoundDeltaHistogramStaleExemplarsFiltered[N int64 | float64](t *testing.T) {
	agg := Builder[N]{
		Temporality: metricdata.DeltaTemporality,
		Filter:      attrFltr,
		ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[N] {
			return &clockFilteredReservoir[N]{
				filter:    exemplar.TraceBasedFilter,
				reservoir: exemplar.NewFixedSizeReservoir(1),
			}
		},
	}.BoundExplicitBucketHistogram(bounds, false, false)

	bm := agg.Bind(alice)
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x01, 0x02, 0x03, 0x04},
		SpanID:     trace.SpanID{0x05, 0x06, 0x07, 0x08},
		TraceFlags: trace.FlagsSampled,
	})
	sampledCtx := trace.ContextWithSpanContext(t.Context(), sc)

	collectPoint := func() metricdata.HistogramDataPoint[N] {
		t.Helper()
		var dest metricdata.Aggregation
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		h, ok := dest.(metricdata.Histogram[N])
		require.True(t, ok)
		require.Len(t, h.DataPoints, 1)
		return h.DataPoints[0]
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

func TestBoundHistogramOfferPanicDoesNotHangCollect(t *testing.T) {
	collectWithTimeout := func(t *testing.T, out ComputeAggregation) metricdata.Histogram[int64] {
		t.Helper()
		done := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			done <- out(&dest)
		}()
		select {
		case n := <-done:
			require.Equal(t, 1, n)
			h, ok := dest.(metricdata.Histogram[int64])
			require.True(t, ok)
			require.Len(t, h.DataPoints, 1)
			return h
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation hung after panic in Offer")
			return metricdata.Histogram[int64]{}
		}
	}

	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		t.Run(temp.String()+"/BoundAndUnboundSubsequentCycles", func(t *testing.T) {
			for _, tc := range []struct {
				name  string
				setup func(agg BoundExplicitBucketHistogram[int64]) func(ctx context.Context, v int64)
			}{
				{
					name: "Bound",
					setup: func(agg BoundExplicitBucketHistogram[int64]) func(ctx context.Context, v int64) {
						return agg.Bind(alice)
					},
				},
				{
					name: "Unbound",
					setup: func(agg BoundExplicitBucketHistogram[int64]) func(ctx context.Context, v int64) {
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
						Temporality: temp,
						Filter:      attrFltr,
						ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
							return NewFilteredExemplarReservoir[int64](
								panicFilter,
								exemplar.NewFixedSizeReservoir(1),
							)
						},
					}.BoundExplicitBucketHistogram(bounds, false, false)

					record := tc.setup(agg)
					assert.PanicsWithValue(t, "offer panic", func() {
						record(t.Context(), 5)
					})

					h := collectWithTimeout(t, agg.ComputeAggregation)
					assert.Equal(t, int64(5), h.DataPoints[0].Sum)
					assert.Equal(t, uint64(1), h.DataPoints[0].Count)

					// Subsequent non-panicking cycle on the swapped buffer must stay balanced.
					shouldPanic.Store(false)
					record(t.Context(), 7)
					h = collectWithTimeout(t, agg.ComputeAggregation)
					if temp == metricdata.DeltaTemporality {
						assert.Equal(t, int64(7), h.DataPoints[0].Sum)
						assert.Equal(t, uint64(1), h.DataPoints[0].Count)
					} else {
						assert.Equal(t, int64(12), h.DataPoints[0].Sum)
						assert.Equal(t, uint64(2), h.DataPoints[0].Count)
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
		}.BoundExplicitBucketHistogram(bounds, false, false)

		bm := agg.Bind(alice)
		// Cycle 1 uses buffer 0 (dropRes): does not panic.
		bm(t.Context(), 3)
		h := collectWithTimeout(t, agg.ComputeAggregation)
		assert.Equal(t, int64(3), h.DataPoints[0].Sum)

		// Cycle 2 uses buffer 1 (panicking reservoir): must still release wait group via defer.
		assert.PanicsWithValue(t, "offer panic", func() {
			bm(t.Context(), 9)
		})
		h = collectWithTimeout(t, agg.ComputeAggregation)
		assert.Equal(t, int64(9), h.DataPoints[0].Sum)
	})
}

func TestBoundHistogramReservoirPanicSafety(t *testing.T) {
	fltrCarol := attribute.NewSet(userCarol)
	collectWithTimeout := func(t *testing.T, out ComputeAggregation) metricdata.Histogram[int64] {
		t.Helper()
		done := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			done <- out(&dest)
		}()
		select {
		case <-done:
			h, ok := dest.(metricdata.Histogram[int64])
			require.True(t, ok)
			return h
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation hung after ReservoirFunc panic")
			return metricdata.Histogram[int64]{}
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
		}.BoundExplicitBucketHistogram(bounds, false, false)

		assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(alice) })
		assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(bob) })

		shouldPanic.Store(false)
		bmAlice := agg.Bind(alice)
		bmBob := agg.Bind(bob)
		bmAlice(t.Context(), 1)
		bmBob(t.Context(), 2)

		h := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, h.DataPoints, 2)
		attrs := []attribute.Set{h.DataPoints[0].Attributes, h.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrAlice, fltrBob}, attrs)
	})

	t.Run("DeltaHotBufferPanicReleasesLockAndSlot", func(t *testing.T) {
		var shouldPanic atomic.Bool
		shouldPanic.Store(true)
		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3, // 2 concrete + 1 overflow
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				if shouldPanic.Load() {
					panic("reservoir panic")
				}
				return &dropRes[int64]{}
			},
		}.BoundExplicitBucketHistogram(bounds, false, false)

		assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(alice) })

		assert.Empty(t, collectWithTimeout(t, agg.ComputeAggregation).DataPoints)
		assert.Empty(t, collectWithTimeout(t, agg.ComputeAggregation).DataPoints)

		shouldPanic.Store(false)
		bmAlice := agg.Bind(alice)
		bmBob := agg.Bind(bob)
		bmAlice(t.Context(), 1)
		bmBob(t.Context(), 2)

		h := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, h.DataPoints, 2)
		attrs := []attribute.Set{h.DataPoints[0].Attributes, h.DataPoints[1].Attributes}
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
		}.BoundExplicitBucketHistogram(bounds, false, false)

		assert.PanicsWithValue(t, "cold reservoir panic", func() { agg.Bind(alice) })

		// Swap hot to buf[1] (the buffer where initValue panicked).
		assert.Empty(t, collectWithTimeout(t, agg.ComputeAggregation).DataPoints)

		bmBob := agg.Bind(bob)
		bmCarol := agg.Bind(carol)
		bmBob(t.Context(), 1)
		bmCarol(t.Context(), 2)
		h := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, h.DataPoints, 2)
		attrs := []attribute.Set{h.DataPoints[0].Attributes, h.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrBob, fltrCarol}, attrs)

		// Now hot is back on buf[0]. Recording alice (unbound), bob, carol, and dave
		// must emit at most AggregationLimit (3) points: bob, carol, and overflow.
		agg.Measure(t.Context(), 10, alice)
		bmBob(t.Context(), 1)
		bmCarol(t.Context(), 2)
		agg.Measure(t.Context(), 20, dave)

		h = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, h.DataPoints, 3)
		attrs = []attribute.Set{
			h.DataPoints[0].Attributes,
			h.DataPoints[1].Attributes,
			h.DataPoints[2].Attributes,
		}
		assert.ElementsMatch(t, []attribute.Set{fltrBob, fltrCarol, overflowSet}, attrs)
	})

	t.Run("DeltaUnboundPromotionColdPanicDoesNotPinHot", func(t *testing.T) {
		var shouldPanic atomic.Bool
		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3, // 2 concrete + 1 overflow
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				if shouldPanic.Load() {
					panic("reservoir panic")
				}
				return &dropRes[int64]{}
			},
		}.BoundExplicitBucketHistogram(bounds, false, false)

		agg.Measure(t.Context(), 5, alice)

		shouldPanic.Store(true)
		assert.PanicsWithValue(t, "reservoir panic", func() { agg.Bind(alice) })

		h := collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, h.DataPoints, 1)
		assert.Equal(t, fltrAlice, h.DataPoints[0].Attributes)
		assert.Equal(t, int64(5), h.DataPoints[0].Sum)

		assert.Empty(t, collectWithTimeout(t, agg.ComputeAggregation).DataPoints)
		shouldPanic.Store(false)
		bmBob := agg.Bind(bob)
		bmCarol := agg.Bind(carol)
		bmBob(t.Context(), 1)
		bmCarol(t.Context(), 2)

		h = collectWithTimeout(t, agg.ComputeAggregation)
		require.Len(t, h.DataPoints, 2)
		attrs := []attribute.Set{h.DataPoints[0].Attributes, h.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrBob, fltrCarol}, attrs)
	})
}

func TestBoundCumulativeHistogramDelayedFirstMeasurement(t *testing.T) {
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
			}.BoundExplicitBucketHistogram(bounds, false, false)

			// Step 0: Bind handles while clock is at tick 0 (agg.start is tick 0).
			// Binding must not record a start timestamp before the first measurement.
			boundAlice := agg.Bind(alice)
			boundBob := agg.Bind(bob)

			// Step 1: Multiple collection cycles while both handles are idle.
			var got metricdata.Aggregation
			require.Equal(t, 0, agg.ComputeAggregation(&got))
			require.Equal(t, 0, agg.ComputeAggregation(&got))

			// Step 2: Measure only alice while bob remains idle (0 < i < s.values.Len()),
			// exercising hDPts[:i] trimming and verifying idle bob is not emitted.
			aliceMeasurementTime := y2kPlus(c.ticks.Load())
			boundAlice(t.Context(), 42)

			require.Equal(t, 1, agg.ComputeAggregation(&got))
			h, ok := got.(metricdata.Histogram[int64])
			require.True(t, ok)
			require.Len(t, h.DataPoints, 1)

			expectedAliceStart := y2kPlus(0)
			if enabled {
				expectedAliceStart = aliceMeasurementTime
			}
			assert.Equal(t, fltrAlice, h.DataPoints[0].Attributes)
			assert.Equal(t, expectedAliceStart, h.DataPoints[0].StartTime)
			assert.Equal(t, int64(42), h.DataPoints[0].Sum)
			assert.Equal(t, uint64(1), h.DataPoints[0].Count)

			// Step 3: Now measure bob on a later cycle and verify both series emit
			// with their distinct first-measurement start timestamps.
			bobMeasurementTime := y2kPlus(c.ticks.Load())
			boundBob(t.Context(), 7)

			require.Equal(t, 2, agg.ComputeAggregation(&got))
			h, ok = got.(metricdata.Histogram[int64])
			require.True(t, ok)
			require.Len(t, h.DataPoints, 2)

			expectedBobStart := y2kPlus(0)
			if enabled {
				expectedBobStart = bobMeasurementTime
				assert.NotEqual(t, expectedAliceStart, expectedBobStart)
			}
			byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
			for _, dp := range h.DataPoints {
				byAttr[dp.Attributes] = dp
			}
			assert.Equal(t, expectedAliceStart, byAttr[fltrAlice].StartTime)
			assert.Equal(t, int64(42), byAttr[fltrAlice].Sum)
			assert.Equal(t, expectedBobStart, byAttr[fltrBob].StartTime)
			assert.Equal(t, int64(7), byAttr[fltrBob].Sum)
			assert.Equal(t, uint64(1), byAttr[fltrBob].Count)
		})
	}
}

func TestBoundCumulativeHistogramConcurrentGrow(t *testing.T) {
	t.Run("DeterministicGrow", func(t *testing.T) {
		// Verify collect() grows an already-allocated DataPoints slice on demand
		// and emits all measured entries in Range() without relying on s.values.Len().
		h := newBoundCumulativeHistogram[int64](bounds, false, false, 0, dropExemplars[int64])
		h.measure(t.Context(), 2, newLazyFilteredAttributes(alice, nil))

		// Prime dest with 1 collected point (cap(DataPoints) == 1) before inserting
		// an extra measured entry without incrementing s.values.Len().
		var dest metricdata.Aggregation
		require.Equal(t, 1, h.collect(&dest))
		require.Equal(t, 1, cap(dest.(metricdata.Histogram[int64]).DataPoints))

		extra := &boundEntry[boundCumulativeHistogramPoint[int64]]{}
		h.initValue(&extra.val, bob)
		h.recordCounters(&extra.val.hotColdPoint[0], 2, 10)
		markCumulativeHistogramMeasured(extra)
		h.values.Store(bob.Equivalent(), extra)
		require.Equal(t, 1, h.values.Len())

		require.Equal(t, 2, h.collect(&dest))
		hist, ok := dest.(metricdata.Histogram[int64])
		require.True(t, ok)
		require.Len(t, hist.DataPoints, 2)

		byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(hist.DataPoints))
		for _, dp := range hist.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		aliceDP := byAttr[alice]
		assert.Equal(t, uint64(1), aliceDP.Count)
		assert.Equal(t, int64(2), aliceDP.Sum)
		assert.Equal(t, []uint64{0, 1, 0}, aliceDP.BucketCounts)
		minV, ok := aliceDP.Min.Value()
		require.True(t, ok)
		assert.Equal(t, int64(2), minV)
		maxV, ok := aliceDP.Max.Value()
		require.True(t, ok)
		assert.Equal(t, int64(2), maxV)

		bobDP := byAttr[bob]
		assert.Equal(t, uint64(1), bobDP.Count)
		assert.Equal(t, int64(10), bobDP.Sum)
		assert.Equal(t, []uint64{0, 0, 1}, bobDP.BucketCounts)
		minV, ok = bobDP.Min.Value()
		require.True(t, ok)
		assert.Equal(t, int64(10), minV)
		maxV, ok = bobDP.Max.Value()
		require.True(t, ok)
		assert.Equal(t, int64(10), maxV)
	})

	t.Run("ConcurrentWriters", func(t *testing.T) {
		ctx := t.Context()
		agg := Builder[int64]{
			Temporality: metricdata.CumulativeTemporality,
		}.BoundExplicitBucketHistogram(bounds, false, false)

		const numWriters = 4
		const seriesPerWriter = 50
		start := make(chan struct{})
		var writersDone atomic.Bool
		var wg sync.WaitGroup
		for w := range numWriters {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				<-start
				base := worker * seriesPerWriter
				for i := range seriesPerWriter {
					attr := attribute.NewSet(attribute.Int("k", base+i))
					agg.Measure(ctx, int64(i%10), attr)
				}
			}(w)
		}

		go func() {
			wg.Wait()
			writersDone.Store(true)
		}()

		close(start)
		var dest metricdata.Aggregation
		for !writersDone.Load() {
			agg.ComputeAggregation(&dest)
		}

		n := agg.ComputeAggregation(&dest)
		assert.Equal(t, numWriters*seriesPerWriter, n)
	})
}

func TestBoundExplicitBucketHistogramConcurrentSafe(t *testing.T) {
	t.Run("Int64/Delta", testBoundHistConcurrentSafe[int64](metricdata.DeltaTemporality))
	t.Run("Float64/Delta", testBoundHistConcurrentSafe[float64](metricdata.DeltaTemporality))
	t.Run("Int64/Cumulative", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
		testBoundHistConcurrentSafe[int64](metricdata.CumulativeTemporality)(t)
	})
	t.Run("Float64/Cumulative", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
		testBoundHistConcurrentSafe[float64](metricdata.CumulativeTemporality)(t)
	})
}

func testBoundHistConcurrentSafe[N int64 | float64](temp metricdata.Temporality) func(t *testing.T) {
	return func(t *testing.T) {
		agg := Builder[N]{
			Temporality:      temp,
			Filter:           attrFltr,
			AggregationLimit: 3,
		}.BoundExplicitBucketHistogram([]float64{0, 2, 4}, false, false)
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

		got := new(metricdata.Aggregation)
		out(got)
		results = append(results, *got)

		validateHistogram[N](t, results)
		for _, res := range results {
			h, ok := res.(metricdata.Histogram[N])
			require.True(t, ok)
			for _, dp := range h.DataPoints {
				assert.False(
					t,
					dp.StartTime.After(dp.Time),
					"StartTime %v must not be after Time %v",
					dp.StartTime,
					dp.Time,
				)
			}
		}
	}
}

func TestBoundCumulativeHistogramDefersStartTimeAfterCollect(t *testing.T) {
	t.Run("Int64", testBoundCumulativeHistogramDefersStartTimeAfterCollect[int64])
	t.Run("Float64", testBoundCumulativeHistogramDefersStartTimeAfterCollect[float64])
}

func testBoundCumulativeHistogramDefersStartTimeAfterCollect[N int64 | float64](t *testing.T) {
	t.Setenv("OTEL_GO_X_PER_SERIES_START_TIMESTAMPS", "true")
	require.True(t, x.PerSeriesStartTimestamps.Enabled())

	origNow := now
	t.Cleanup(func() { now = origNow })

	var ticks atomic.Int64
	var triggerOnce sync.Once
	var triggerRecord func()

	now = func() time.Time {
		tick := ticks.Add(1) - 1
		ts := y2kPlus(tick)
		// Tick 0: aggregator construction; Tick 1: first ComputeAggregation samples t.
		// Synchronously record on the idle bound handle right after t is sampled
		// (so its first-measurement startTime is tick 2 > t) before Range visits it.
		if tick == 1 && triggerRecord != nil {
			triggerOnce.Do(triggerRecord)
		}
		return ts
	}

	agg := Builder[N]{
		Temporality: metricdata.CumulativeTemporality,
		Filter:      attrFltr,
	}.BoundExplicitBucketHistogram([]float64{0, 10}, false, false)

	boundAlice := agg.Bind(alice)
	triggerRecord = func() {
		boundAlice(t.Context(), 5)
	}

	// First collection samples t = y2kPlus(1); boundAlice starts at y2kPlus(2) > t
	// and must be deferred rather than exported with StartTime > Time.
	var got metricdata.Aggregation
	require.Equal(t, 0, agg.ComputeAggregation(&got))
	h, ok := got.(metricdata.Histogram[N])
	require.True(t, ok)
	assert.Empty(t, h.DataPoints)

	// Next collection samples t = y2kPlus(3) >= y2kPlus(2) and exports the deferred point.
	require.Equal(t, 1, agg.ComputeAggregation(&got))
	h, ok = got.(metricdata.Histogram[N])
	require.True(t, ok)
	require.Len(t, h.DataPoints, 1)
	assert.Equal(t, fltrAlice, h.DataPoints[0].Attributes)
	assert.Equal(t, y2kPlus(2), h.DataPoints[0].StartTime)
	assert.Equal(t, y2kPlus(3), h.DataPoints[0].Time)
	assert.Equal(t, uint64(1), h.DataPoints[0].Count)
	assert.Equal(t, N(5), h.DataPoints[0].Sum)
}

func TestBoundDeltaHistogramCutoffWithOverlappingBind(t *testing.T) {
	t.Run("Int64", testBoundDeltaHistogramCutoffWithOverlappingBind[int64])
	t.Run("Float64", testBoundDeltaHistogramCutoffWithOverlappingBind[float64])
}

func testBoundDeltaHistogramCutoffWithOverlappingBind[N int64 | float64](t *testing.T) {
	origNow := now
	t.Cleanup(func() { now = origNow })

	var ticks atomic.Int64
	now = func() time.Time {
		return y2kPlus(ticks.Add(1) - 1)
	}

	var blockBind atomic.Bool
	bindInFactory := make(chan struct{})
	releaseBind := make(chan struct{})
	var bindEnteredOnce sync.Once

	dh := newBoundDeltaHistogram[N](bounds, false, false, 0, func(attribute.Set) FilteredExemplarReservoir[N] {
		if blockBind.Load() {
			bindEnteredOnce.Do(func() {
				close(bindInFactory)
				<-releaseBind
			})
		}
		return &clockFilteredReservoir[N]{
			filter:    exemplar.AlwaysOnFilter,
			reservoir: exemplar.NewFixedSizeReservoir(1),
		}
	})
	b := Builder[N]{Filter: attrFltr}
	bind := b.bind(dh.bind)

	// Tick 0 was consumed during construction; bind alice before blocking Bind(bob).
	bmAlice := bind(alice)

	// Block Bind(bob) inside its ReservoirFunc (holding pinMux) while a
	// concurrent collection overlaps it. Collection waits for pinMux before
	// sampling t and swapping buffers, so a measurement recorded on alice while
	// Bind(bob) holds pinMux lands in the current cycle with Exemplar.Time <= Time.
	blockBind.Store(true)
	bindDone := make(chan struct{})
	go func() {
		defer close(bindDone)
		_ = bind(bob)
	}()
	<-bindInFactory

	collectStarted := make(chan struct{})
	collectDone := make(chan struct{})
	var dest metricdata.Aggregation
	var collected int
	go func() {
		defer close(collectDone)
		close(collectStarted)
		collected = dh.collect(&dest)
	}()
	<-collectStarted

	// Give collect a brief window to reach pinMux.Lock() while Bind(bob) still
	// holds pinMux, then record on alice into buffer 0. If collect sampled now()
	// before pinMux.Lock(), alice's exemplar (tick 2) would exceed dp.Time (tick 1).
	time.Sleep(10 * time.Millisecond)
	bmAlice(t.Context(), 7)
	close(releaseBind)

	select {
	case <-bindDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Bind(bob) timed out")
	}
	select {
	case <-collectDone:
	case <-time.After(5 * time.Second):
		t.Fatal("ComputeAggregation timed out")
	}

	require.Equal(t, 1, collected)
	h, ok := dest.(metricdata.Histogram[N])
	require.True(t, ok)
	require.Len(t, h.DataPoints, 1)

	dp := h.DataPoints[0]
	assert.Equal(t, fltrAlice, dp.Attributes)
	assert.Equal(t, uint64(1), dp.Count)
	assert.Equal(t, N(7), dp.Sum)
	require.Len(t, dp.Exemplars, 1)
	assert.Equal(t, y2kPlus(0), dp.StartTime)
	assert.Equal(t, y2kPlus(1), dp.Exemplars[0].Time)
	assert.Equal(t, y2kPlus(2), dp.Time)
	assert.False(t, dp.Exemplars[0].Time.Before(dp.StartTime))
	assert.False(t, dp.Exemplars[0].Time.After(dp.Time))
}

type hookReservoir[N int64 | float64] struct {
	base      FilteredExemplarReservoir[N]
	onOffer   func()
	onCollect func()
}

func (r *hookReservoir[N]) Offer(ctx context.Context, val N, lazy lazyFilteredAttributes) {
	if r.onOffer != nil {
		r.onOffer()
	}
	r.base.Offer(ctx, val, lazy)
}

func (r *hookReservoir[N]) Collect(dest *[]exemplar.Exemplar) {
	if r.onCollect != nil {
		r.onCollect()
	}
	r.base.Collect(dest)
}

func TestBoundDeltaHistogramOfferCallbackCallsBindDuringCollect(t *testing.T) {
	fltrCarol := attribute.NewSet(userCarol)

	t.Run("BoundOfferCallsBindDuringSwapWait", func(t *testing.T) {
		ctx := t.Context()
		offerEntered := make(chan struct{})
		releaseOffer := make(chan struct{})
		var offerTriggered atomic.Bool
		var bind Builder[int64]
		var bindFn Binder[int64]

		dh := newBoundDeltaHistogram[int64](
			bounds,
			false,
			false,
			0,
			func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &hookReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onOffer: func() {
						if offerTriggered.CompareAndSwap(false, true) {
							close(offerEntered)
							<-releaseOffer
							_ = bindFn(alice)
							bmCarol := bindFn(carol)
							bmCarol(ctx, 11)
						}
					},
				}
			},
		)
		bind = Builder[int64]{Filter: attrFltr}
		bindFn = bind.bind(dh.bind)

		bmAlice := bindFn(alice)

		recordDone := make(chan struct{})
		go func() {
			defer close(recordDone)
			bmAlice(ctx, 2)
		}()
		<-offerEntered

		collectDone := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			collectDone <- dh.collect(&dest)
		}()

		// Wait deterministically until collect has flipped hot to 1 and entered the drain wait.
		deadline := time.Now().Add(5 * time.Second)
		for dh.vals.startedCountAndHotIdx.Load()>>63 == 0 {
			if time.Now().After(deadline) {
				close(releaseOffer)
				t.Fatal("timed out waiting for collect to flip hot buffer and enter drain wait")
			}
			runtime.Gosched()
		}
		close(releaseOffer)

		select {
		case <-recordDone:
		case <-time.After(5 * time.Second):
			t.Fatal("BoundMeasure deadlocked calling Bind from Offer during collect")
		}
		select {
		case n := <-collectDone:
			require.Equal(t, 1, n)
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation deadlocked waiting on Offer that called Bind")
		}

		h := dest.(metricdata.Histogram[int64])
		require.Len(t, h.DataPoints, 1)
		assert.Equal(t, fltrAlice, h.DataPoints[0].Attributes)
		assert.Equal(t, int64(2), h.DataPoints[0].Sum)
		require.Len(t, h.DataPoints[0].Exemplars, 1)

		// Carol bound and recorded from inside Offer must appear on the next cycle.
		require.Equal(t, 1, dh.collect(&dest))
		h = dest.(metricdata.Histogram[int64])
		require.Len(t, h.DataPoints, 1)
		assert.Equal(t, fltrCarol, h.DataPoints[0].Attributes)
		assert.Equal(t, int64(11), h.DataPoints[0].Sum)
	})

	t.Run("UnboundOfferCallsBindSameSeriesDuringSwapWaitPreservesDataAndLimit", func(t *testing.T) {
		ctx := t.Context()
		offerEntered := make(chan struct{})
		releaseOffer := make(chan struct{})
		var offerTriggered atomic.Bool
		var bindFn Binder[int64]
		var bmBob BoundMeasure[int64]

		dh := newBoundDeltaHistogram[int64](
			bounds,
			false,
			false,
			3,
			func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &hookReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onOffer: func() {
						if offerTriggered.CompareAndSwap(false, true) {
							close(offerEntered)
							<-releaseOffer
							bmBob = bindFn(bob)
							bmBob(ctx, 9)
						}
					},
				}
			},
		)
		b := Builder[int64]{Filter: attrFltr}
		measureFn := b.filter(dh.measure)
		bindFn = b.bind(dh.bind)

		recordDone := make(chan struct{})
		go func() {
			defer close(recordDone)
			measureFn(ctx, 5, bob)
		}()
		<-offerEntered

		collectDone := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			collectDone <- dh.collect(&dest)
		}()

		deadline := time.Now().Add(5 * time.Second)
		for dh.vals.startedCountAndHotIdx.Load()>>63 == 0 {
			if time.Now().After(deadline) {
				close(releaseOffer)
				t.Fatal("timed out waiting for collect to flip hot buffer and enter drain wait")
			}
			runtime.Gosched()
		}
		close(releaseOffer)

		select {
		case <-recordDone:
		case <-time.After(5 * time.Second):
			t.Fatal("Measure deadlocked calling Bind from Offer during collect")
		}
		select {
		case n := <-collectDone:
			require.Equal(t, 1, n)
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation deadlocked waiting on Measure Offer that called Bind")
		}

		// Cycle 1 must preserve bob's unbound measurement (5) when Bind(bob) promotes
		// bob's active cold entry in-place rather than overwriting it.
		h := dest.(metricdata.Histogram[int64])
		require.Len(t, h.DataPoints, 1)
		assert.Equal(t, fltrBob, h.DataPoints[0].Attributes)
		assert.Equal(t, int64(5), h.DataPoints[0].Sum)
		require.Len(t, h.DataPoints[0].Exemplars, 1)

		// Cycle 2 emits the recording (9) made on bmBob into the new hot buffer.
		require.Equal(t, 1, dh.collect(&dest))
		h = dest.(metricdata.Histogram[int64])
		require.Len(t, h.DataPoints, 1)
		assert.Equal(t, fltrBob, h.DataPoints[0].Attributes)
		assert.Equal(t, int64(9), h.DataPoints[0].Sum)

		// Cycle 3 (back on buf0) verifies promoted bob still holds 1 concrete slot
		// and AggregationLimit (3) is enforced.
		bmBob(ctx, 1)
		measureFn(ctx, 2, alice)
		measureFn(ctx, 3, carol)
		measureFn(ctx, 4, dave)
		require.Equal(t, 3, dh.collect(&dest))
		h = dest.(metricdata.Histogram[int64])
		byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
		for _, dp := range h.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		assert.Equal(t, int64(1), byAttr[fltrBob].Sum)
		assert.Equal(t, int64(2), byAttr[fltrAlice].Sum)
		assert.Equal(t, int64(7), byAttr[overflowSet].Sum)
	})

	t.Run("BindDuringDrainDoesNotExceedAggregationLimit", func(t *testing.T) {
		ctx := t.Context()
		offerEntered := make(chan struct{})
		releaseOffer := make(chan struct{})
		var offerTriggered atomic.Bool

		dh := newBoundDeltaHistogram[int64](
			bounds,
			false,
			false,
			2, // 1 concrete + 1 overflow
			func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &hookReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onOffer: func() {
						if offerTriggered.CompareAndSwap(false, true) {
							close(offerEntered)
							<-releaseOffer
						}
					},
				}
			},
		)
		b := Builder[int64]{Filter: attrFltr}
		measureFn := b.filter(dh.measure)
		bindFn := b.bind(dh.bind)

		// G1 stores concrete alice in buf[0] and pauses in Offer holding start(0).
		g1Done := make(chan struct{})
		go func() {
			defer close(g1Done)
			measureFn(ctx, 1, alice)
		}()
		<-offerEntered

		// G2 overflows buf[0] into overflowSet (buf[0] is now at limit: alice + overflow).
		measureFn(ctx, 2, bob)

		// G3 acquires start(0) on buf[0] BEFORE swapHotForCollect, paused before LoadOrStoreAttr(carol).
		g3HotIdx := dh.vals.start()

		// G4 starts collect: marks buf[0] draining, flips hot 0 -> 1, waits for G1 & G3.
		collectDone := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			collectDone <- dh.collect(&dest)
		}()

		deadline := time.Now().Add(5 * time.Second)
		for dh.vals.startedCountAndHotIdx.Load()>>63 == 0 {
			if time.Now().After(deadline) {
				close(releaseOffer)
				dh.vals.done(g3HotIdx)
				t.Fatal("timed out waiting for collect to flip hot buffer")
			}
			runtime.Gosched()
		}

		// G5 binds carol while buf[0] is draining: buf[1] is empty so carol gets a
		// concrete slot in buf[1] and a pending-bound entry in draining buf[0].
		bmCarol := bindFn(carol)

		// G3 resumes on draining buf[0]: must NOT match pending-bound carol and
		// bypass AggregationLimit (2); carol must route to overflowSet.
		eCarolDrain := dh.vals.hot(g3HotIdx).LoadOrStoreAttr(
			newLazyFilteredAttributes(carol, attrFltr),
			dh.initValue,
		)
		dh.recordCounters(&eCarolDrain.val.histogramPointCounters, 1, 5)
		eCarolDrain.measured.Store(true)
		dh.vals.done(g3HotIdx)
		close(releaseOffer)

		<-g1Done
		select {
		case n := <-collectDone:
			require.Equal(t, 2, n, "draining cycle must not exceed AggregationLimit")
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation timed out")
		}

		h := dest.(metricdata.Histogram[int64])
		require.Len(t, h.DataPoints, 2)
		byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
		for _, dp := range h.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		assert.Equal(t, int64(1), byAttr[fltrAlice].Sum)
		assert.Equal(t, int64(7), byAttr[overflowSet].Sum)

		// Cycle 2 (buf[1]): bmCarol holds the 1 concrete slot; unbound dave overflows.
		bmCarol(ctx, 10)
		measureFn(ctx, 20, dave)
		require.Equal(t, 2, dh.collect(&dest))
		h = dest.(metricdata.Histogram[int64])
		byAttr = make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
		for _, dp := range h.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		assert.Equal(t, int64(10), byAttr[fltrCarol].Sum)
		assert.Equal(t, int64(20), byAttr[overflowSet].Sum)

		// Cycle 3 (back on buf[0]): pending-bound carol was activated by snapshotCold,
		// so bmCarol holds the 1 concrete slot and unbound dave overflows.
		bmCarol(ctx, 30)
		measureFn(ctx, 40, dave)
		require.Equal(t, 2, dh.collect(&dest))
		h = dest.(metricdata.Histogram[int64])
		byAttr = make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
		for _, dp := range h.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		assert.Equal(t, int64(30), byAttr[fltrCarol].Sum)
		assert.Equal(t, int64(40), byAttr[overflowSet].Sum)
	})

	t.Run("HotReservoirPanicDuringSwapWaitDoesNotPromoteCold", func(t *testing.T) {
		ctx := t.Context()
		offerEntered := make(chan struct{})
		releaseOffer := make(chan struct{})
		var offerTriggered atomic.Bool
		var panicHotBind atomic.Bool
		var bindFn Binder[int64]

		dh := newBoundDeltaHistogram[int64](
			bounds,
			false,
			false,
			3, // 2 concrete + 1 overflow
			func(attribute.Set) FilteredExemplarReservoir[int64] {
				if panicHotBind.Load() {
					panic("hot bind reservoir panic")
				}
				return &hookReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onOffer: func() {
						if offerTriggered.CompareAndSwap(false, true) {
							close(offerEntered)
							<-releaseOffer
							panicHotBind.Store(true)
							assert.PanicsWithValue(t, "hot bind reservoir panic", func() {
								_ = bindFn(bob)
							})
							panicHotBind.Store(false)
						}
					},
				}
			},
		)
		b := Builder[int64]{Filter: attrFltr}
		measureFn := b.filter(dh.measure)
		bindFn = b.bind(dh.bind)

		recordDone := make(chan struct{})
		go func() {
			defer close(recordDone)
			measureFn(ctx, 5, bob)
		}()
		<-offerEntered

		collectDone := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			collectDone <- dh.collect(&dest)
		}()

		deadline := time.Now().Add(5 * time.Second)
		for dh.vals.startedCountAndHotIdx.Load()>>63 == 0 {
			if time.Now().After(deadline) {
				close(releaseOffer)
				t.Fatal("timed out waiting for collect to flip hot buffer")
			}
			runtime.Gosched()
		}
		close(releaseOffer)

		<-recordDone
		require.Equal(t, 1, <-collectDone)
		h := dest.(metricdata.Histogram[int64])
		require.Len(t, h.DataPoints, 1)
		assert.Equal(t, fltrBob, h.DataPoints[0].Attributes)
		assert.Equal(t, int64(5), h.DataPoints[0].Sum)

		// Swap back to buf[0]: bob must NOT have been promoted on the panicked Bind,
		// so both concrete slots remain free for alice and carol.
		require.Equal(t, 0, dh.collect(&dest))
		bmAlice := bindFn(alice)
		bmCarol := bindFn(carol)
		bmAlice(ctx, 1)
		bmCarol(ctx, 2)
		require.Equal(t, 2, dh.collect(&dest))
		h = dest.(metricdata.Histogram[int64])
		attrs := []attribute.Set{h.DataPoints[0].Attributes, h.DataPoints[1].Attributes}
		assert.ElementsMatch(t, []attribute.Set{fltrAlice, fltrCarol}, attrs)
	})
}

func TestBoundDeltaHistogramBindBlockedBeforeBufferLocks(t *testing.T) {
	ctx := t.Context()
	fltrCarol := attribute.NewSet(userCarol)
	fltrDave := attribute.NewSet(userDave)
	userEve := attribute.String(keyUser, "Eve")
	eve := attribute.NewSet(userEve, adminFalse)

	measureInFactory := make(chan struct{})
	releaseMeasure := make(chan struct{})
	var blockDave atomic.Bool
	blockDave.Store(true)
	var measureEnteredOnce sync.Once

	dh := newBoundDeltaHistogram[int64](
		bounds,
		false,
		false,
		3, // 2 concrete + 1 overflow
		func(attr attribute.Set) FilteredExemplarReservoir[int64] {
			if blockDave.Load() && attr == fltrDave {
				measureEnteredOnce.Do(func() {
					close(measureInFactory)
					<-releaseMeasure
				})
			}
			return &dropRes[int64]{}
		},
	)
	b := Builder[int64]{Filter: attrFltr}
	measureFn := b.filter(dh.measure)
	bindFn := b.bind(dh.bind)

	// G1 holds buf[0].lenMux inside dave's ReservoirFunc (leaving 1 of 2
	// concrete slots free in buf[0]).
	g1Done := make(chan struct{})
	go func() {
		defer close(g1Done)
		measureFn(ctx, 1, dave)
	}()
	<-measureInFactory

	// G2 starts Bind(carol): acquires pinMux, selects hot index 0, and blocks
	// on buf[0].lenMux before acquiring the buffer locks.
	var bmCarol BoundMeasure[int64]
	g2Done := make(chan struct{})
	go func() {
		defer close(g2Done)
		bmCarol = bindFn(carol)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for dh.vals.startedCountAndHotIdx.Load()&((1<<63)-1) < 2 {
		if time.Now().After(deadline) {
			close(releaseMeasure)
			t.Fatal("timed out waiting for Bind(carol) to select hot index 0")
		}
		runtime.Gosched()
	}

	// G3 starts collection; it must coordinate with pinMux before flipping
	// the hot index so G2 cannot resume after a flip and pin concrete carol
	// into a full buf[1].
	collectStarted := make(chan struct{})
	collectDone := make(chan int, 1)
	var dest metricdata.Aggregation
	go func() {
		close(collectStarted)
		collectDone <- dh.collect(&dest)
	}()
	<-collectStarted

	// Brief window: if collect flipped without pinMux, hot index would flip
	// to 1 immediately and allow unbound recordings to fill buf[1] before G2
	// acquires buf[0].lenMux and buf[1].lenMux.
	flippedEarly := false
	checkEnd := time.Now().Add(10 * time.Millisecond)
	for time.Now().Before(checkEnd) {
		if dh.vals.startedCountAndHotIdx.Load()>>63 == 1 {
			flippedEarly = true
			break
		}
		runtime.Gosched()
	}
	if flippedEarly {
		// Fill buf[1] with 2 concrete series + overflow to expose limit violation.
		measureFn(ctx, 2, alice)
		measureFn(ctx, 3, bob)
		measureFn(ctx, 4, eve)
	}

	blockDave.Store(false)
	close(releaseMeasure)

	select {
	case <-g1Done:
	case <-time.After(5 * time.Second):
		t.Fatal("Measure(dave) timed out")
	}
	select {
	case <-g2Done:
	case <-time.After(5 * time.Second):
		t.Fatal("Bind(carol) timed out")
	}
	select {
	case n := <-collectDone:
		require.Equal(t, 1, n)
	case <-time.After(5 * time.Second):
		t.Fatal("ComputeAggregation timed out")
	}

	assert.False(t, flippedEarly, "collect must not flip hot buffer while Bind holds pinMux")

	// Cycle 2 (buf[1] hot): carol holds 1 concrete slot; alice takes slot 2;
	// bob and eve must overflow so at most AggregationLimit (3) points emit.
	if !flippedEarly {
		measureFn(ctx, 2, alice)
		measureFn(ctx, 3, bob)
		measureFn(ctx, 4, eve)
	}
	bmCarol(ctx, 10)

	require.Equal(t, 3, dh.collect(&dest))
	h := dest.(metricdata.Histogram[int64])
	require.Len(t, h.DataPoints, 3)
	byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
	for _, dp := range h.DataPoints {
		byAttr[dp.Attributes] = dp
	}
	assert.Equal(t, int64(10), byAttr[fltrCarol].Sum)
	assert.Equal(t, int64(2), byAttr[fltrAlice].Sum)
	assert.Equal(t, int64(7), byAttr[overflowSet].Sum)
}

func TestBoundHistogramReservoirFuncBindsExistingSeries(t *testing.T) {
	temporalities := []struct {
		name string
		temp metricdata.Temporality
	}{
		{name: "Delta", temp: metricdata.DeltaTemporality},
		{name: "Cumulative", temp: metricdata.CumulativeTemporality},
	}

	for _, tc := range temporalities {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			var agg BoundExplicitBucketHistogram[int64]
			var bobFactoryCalls atomic.Int32
			var nestedFromBind BoundMeasure[int64]
			var nestedFromMeasure BoundMeasure[int64]
			var bindOnce sync.Once
			var measureOnce sync.Once

			agg = Builder[int64]{
				Temporality:      tc.temp,
				Filter:           attrFltr,
				AggregationLimit: 4, // 3 concrete + 1 overflow
				ReservoirFunc: func(attr attribute.Set) FilteredExemplarReservoir[int64] {
					switch attr {
					case fltrBob:
						bobFactoryCalls.Add(1)
					case fltrAlice:
						bindOnce.Do(func() {
							nestedFromBind = agg.Bind(bob)
						})
					case attribute.NewSet(userCarol):
						measureOnce.Do(func() {
							nestedFromMeasure = agg.Bind(bob)
						})
					}
					return NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					)
				},
			}.BoundExplicitBucketHistogram(bounds, false, false)

			// Pre-bind bob so it is fully bound before alice/carol invoke ReservoirFunc.
			bmBob := agg.Bind(bob)
			initialBobCalls := bobFactoryCalls.Load()

			bindDone := make(chan BoundMeasure[int64], 1)
			go func() {
				bindDone <- agg.Bind(alice)
			}()

			var bmAlice BoundMeasure[int64]
			select {
			case bmAlice = <-bindDone:
			case <-time.After(5 * time.Second):
				t.Fatal("Bind(alice) deadlocked when ReservoirFunc bound existing series bob")
			}

			measureDone := make(chan struct{})
			go func() {
				defer close(measureDone)
				agg.Measure(ctx, 11, carol)
			}()
			select {
			case <-measureDone:
			case <-time.After(5 * time.Second):
				t.Fatal("Measure(carol) deadlocked when ReservoirFunc bound existing series bob")
			}

			require.NotNil(t, nestedFromBind)
			require.NotNil(t, nestedFromMeasure)
			assert.Equal(t, initialBobCalls, bobFactoryCalls.Load(),
				"re-binding already-bound concrete series must not invoke ReservoirFunc")

			bmBob(ctx, 2)
			nestedFromBind(ctx, 3)
			nestedFromMeasure(ctx, 4)
			bmAlice(ctx, 7)

			var dest metricdata.Aggregation
			require.Equal(t, 3, agg.ComputeAggregation(&dest))
			h, ok := dest.(metricdata.Histogram[int64])
			require.True(t, ok)
			byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
			for _, dp := range h.DataPoints {
				byAttr[dp.Attributes] = dp
			}
			assert.Equal(t, uint64(3), byAttr[fltrBob].Count)
			assert.Equal(t, int64(9), byAttr[fltrBob].Sum)
			assert.Equal(t, uint64(1), byAttr[fltrAlice].Count)
			assert.Equal(t, int64(7), byAttr[fltrAlice].Sum)
			assert.Equal(t, uint64(1), byAttr[attribute.NewSet(userCarol)].Count)
			assert.Equal(t, int64(11), byAttr[attribute.NewSet(userCarol)].Sum)

			if tc.temp == metricdata.DeltaTemporality {
				// Cycle 2 verifies the fast-path closures also share buffer 1 after swap.
				bmBob(ctx, 5)
				nestedFromBind(ctx, 6)
				nestedFromMeasure(ctx, 7)

				require.Equal(t, 1, agg.ComputeAggregation(&dest))
				h = dest.(metricdata.Histogram[int64])
				require.Len(t, h.DataPoints, 1)
				assert.Equal(t, fltrBob, h.DataPoints[0].Attributes)
				assert.Equal(t, uint64(3), h.DataPoints[0].Count)
				assert.Equal(t, int64(18), h.DataPoints[0].Sum)
			}
		})
	}

	t.Run("PendingAndOverflowStayOnLockedPath", func(t *testing.T) {
		lazyAlice := newLazyFilteredAttributes(alice, attrFltr)
		lazyBob := newLazyFilteredAttributes(bob, attrFltr)
		lazyOverflow := newLazyFilteredAttributes(overflowSet, nil)
		noopInit := func(*histogramPoint[int64], attribute.Set) {}

		// Cumulative: unbound and overflowSet stay on locked path.
		var m boundLimitedSyncMap[histogramPoint[int64]]
		m.aggLimit = 2

		unbound := &boundEntry[histogramPoint[int64]]{}
		unbound.setCycle(0)
		m.Store(fltrAlice.Equivalent(), unbound)
		m.len = 1

		overflow := &boundEntry[histogramPoint[int64]]{}
		overflow.setBound()
		m.Store(overflowSet.Equivalent(), overflow)
		m.len++
		m.boundOverflow = true
		m.hasOverflowEntry = true

		m.lenMux.Lock()
		unboundDone := make(chan *boundEntry[histogramPoint[int64]], 1)
		go func() { unboundDone <- m.pin(lazyAlice, noopInit) }()
		overflowDone := make(chan *boundEntry[histogramPoint[int64]], 1)
		go func() { overflowDone <- m.pin(lazyOverflow, noopInit) }()

		select {
		case <-unboundDone:
			m.lenMux.Unlock()
			t.Fatal("unbound entry must not bypass lenMux")
		case <-overflowDone:
			m.lenMux.Unlock()
			t.Fatal("overflowSet entry must not bypass lenMux")
		case <-time.After(10 * time.Millisecond):
		}
		m.lenMux.Unlock()

		assert.Same(t, unbound, <-unboundDone)
		assert.Same(t, overflow, <-overflowDone)

		// Now alice is fully bound; pin(alice) completes without lenMux.
		m.lenMux.Lock()
		cumFastDone := make(chan *boundEntry[histogramPoint[int64]], 1)
		go func() { cumFastDone <- m.pin(lazyAlice, noopInit) }()
		var got *boundEntry[histogramPoint[int64]]
		select {
		case got = <-cumFastDone:
			m.lenMux.Unlock()
		case <-time.After(5 * time.Second):
			m.lenMux.Unlock()
			t.Fatal("fully bound cumulative entry deadlocked on lenMux")
		}
		assert.Same(t, unbound, got)

		// Delta: requires both buffers to hold a fully bound concrete entry.
		var hc boundHotColdMap[histogramPoint[int64]]
		hc.init(3)
		e0 := &boundEntry[histogramPoint[int64]]{}
		e0.setBound()
		e1 := &boundEntry[histogramPoint[int64]]{}
		e1.setPendingBound()
		hc.hotColdValMap[0].Store(fltrBob.Equivalent(), e0)
		hc.hotColdValMap[0].len = 1
		hc.hotColdValMap[1].Store(fltrBob.Equivalent(), e1)

		ov0 := &boundEntry[histogramPoint[int64]]{}
		ov0.setBound()
		ov1 := &boundEntry[histogramPoint[int64]]{}
		ov1.setBound()
		hc.hotColdValMap[0].Store(overflowSet.Equivalent(), ov0)
		hc.hotColdValMap[0].len++
		hc.hotColdValMap[0].boundOverflow = true
		hc.hotColdValMap[0].hasOverflowEntry = true
		hc.hotColdValMap[1].Store(overflowSet.Equivalent(), ov1)
		hc.hotColdValMap[1].len++
		hc.hotColdValMap[1].boundOverflow = true
		hc.hotColdValMap[1].hasOverflowEntry = true

		hc.pinMux.Lock()
		pendingDone := make(chan [2]*boundEntry[histogramPoint[int64]], 1)
		go func() { pendingDone <- hc.pin(lazyBob, noopInit) }()
		deltaOvDone := make(chan [2]*boundEntry[histogramPoint[int64]], 1)
		go func() { deltaOvDone <- hc.pin(lazyOverflow, noopInit) }()

		select {
		case <-pendingDone:
			hc.pinMux.Unlock()
			t.Fatal("delta pending-bound entry must not bypass pinMux")
		case <-deltaOvDone:
			hc.pinMux.Unlock()
			t.Fatal("delta overflowSet entry must not bypass pinMux")
		case <-time.After(10 * time.Millisecond):
		}
		hc.pinMux.Unlock()

		gotPending := <-pendingDone
		assert.Same(t, e0, gotPending[0])
		assert.Same(t, e1, gotPending[1])
		gotOv := <-deltaOvDone
		assert.Same(t, ov0, gotOv[0])
		assert.Same(t, ov1, gotOv[1])

		// Once buffer 1 is activated (fully bound), pin(bob) completes without pinMux.
		e1.setBound()
		hc.pinMux.Lock()
		deltaFastDone := make(chan [2]*boundEntry[histogramPoint[int64]], 1)
		go func() { deltaFastDone <- hc.pin(lazyBob, noopInit) }()
		var gotFast [2]*boundEntry[histogramPoint[int64]]
		select {
		case gotFast = <-deltaFastDone:
			hc.pinMux.Unlock()
		case <-time.After(5 * time.Second):
			hc.pinMux.Unlock()
			t.Fatal("fully bound delta entry deadlocked on pinMux")
		}
		assert.Same(t, e0, gotFast[0])
		assert.Same(t, e1, gotFast[1])
	})
}

func TestBoundDeltaHistogramReservoirCollectCallsBind(t *testing.T) {
	fltrCarol := attribute.NewSet(userCarol)

	t.Run("BindNewAndSameSeriesDuringCollect", func(t *testing.T) {
		ctx := t.Context()
		var agg BoundExplicitBucketHistogram[int64]
		var once sync.Once
		agg = Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &hookReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onCollect: func() {
						once.Do(func() {
							// Re-enter Bind on an already-bound series, a just-collected
							// unbound series, and a brand-new series, then record on the
							// newly bound handle (must write to the new hot buffer).
							_ = agg.Bind(alice)
							_ = agg.Bind(bob)
							bmCarol := agg.Bind(carol)
							bmCarol(ctx, 11)
						})
					},
				}
			},
		}.BoundExplicitBucketHistogram(bounds, false, false)

		bmAlice := agg.Bind(alice)
		bmAlice(ctx, 2)
		agg.Measure(ctx, 6, bob)

		done := make(chan int, 1)
		var dest metricdata.Aggregation
		go func() {
			done <- agg.ComputeAggregation(&dest)
		}()

		select {
		case n := <-done:
			require.Equal(t, 2, n)
		case <-time.After(5 * time.Second):
			t.Fatal("ComputeAggregation deadlocked when reservoir Collect called Bind")
		}

		h, ok := dest.(metricdata.Histogram[int64])
		require.True(t, ok)
		byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
		for _, dp := range h.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		assert.Equal(t, int64(2), byAttr[fltrAlice].Sum)
		require.Len(t, byAttr[fltrAlice].Exemplars, 1)
		assert.Equal(t, int64(6), byAttr[fltrBob].Sum)
		require.Len(t, byAttr[fltrBob].Exemplars, 1)

		// Next cycle must emit carol recorded inside Collect, without losing it.
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		h = dest.(metricdata.Histogram[int64])
		require.Len(t, h.DataPoints, 1)
		assert.Equal(t, fltrCarol, h.DataPoints[0].Attributes)
		assert.Equal(t, int64(11), h.DataPoints[0].Sum)
	})

	t.Run("ConcurrentCollectSerialized", func(t *testing.T) {
		ctx := t.Context()
		var inCollect atomic.Bool
		var overlap atomic.Bool
		entered := make(chan struct{})
		release := make(chan struct{})
		var enteredOnce sync.Once

		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &hookReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onCollect: func() {
						if !inCollect.CompareAndSwap(false, true) {
							overlap.Store(true)
						}
						defer inCollect.Store(false)
						enteredOnce.Do(func() {
							close(entered)
							<-release
						})
					},
				}
			},
		}.BoundExplicitBucketHistogram(bounds, false, false)

		bm := agg.Bind(alice)
		bm(ctx, 3)

		var dest1, dest2 metricdata.Aggregation
		done1 := make(chan int, 1)
		done2 := make(chan int, 1)
		go func() {
			done1 <- agg.ComputeAggregation(&dest1)
		}()
		<-entered

		// Record into the now-hot buffer and start a second concurrent collect;
		// collectMux must serialize it until the first reservoir Collect finishes.
		bm(ctx, 5)
		go func() {
			done2 <- agg.ComputeAggregation(&dest2)
		}()

		select {
		case <-done2:
			t.Fatal("second ComputeAggregation completed while first reservoir Collect was still running")
		case <-time.After(10 * time.Millisecond):
		}

		close(release)
		require.Equal(t, 1, <-done1)
		require.Equal(t, 1, <-done2)
		assert.False(t, overlap.Load(), "reservoir Collect overlapped across concurrent collections")
		assert.Equal(t, int64(3), dest1.(metricdata.Histogram[int64]).DataPoints[0].Sum)
		assert.Equal(t, int64(5), dest2.(metricdata.Histogram[int64]).DataPoints[0].Sum)
	})

	t.Run("CollectPanicReleasesCollectMux", func(t *testing.T) {
		ctx := t.Context()
		var shouldPanic atomic.Bool
		shouldPanic.Store(true)

		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &hookReservoir[int64]{
					base: NewFilteredExemplarReservoir[int64](
						exemplar.AlwaysOnFilter,
						exemplar.NewFixedSizeReservoir(1),
					),
					onCollect: func() {
						if shouldPanic.Load() {
							panic("collect panic")
						}
					},
				}
			},
		}.BoundExplicitBucketHistogram(bounds, false, false)

		bm := agg.Bind(alice)
		bm(ctx, 4)
		var dest metricdata.Aggregation
		assert.PanicsWithValue(t, "collect panic", func() {
			agg.ComputeAggregation(&dest)
		})

		shouldPanic.Store(false)
		bm(ctx, 9)
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		h := dest.(metricdata.Histogram[int64])
		require.Len(t, h.DataPoints, 1)
		assert.Equal(t, int64(9), h.DataPoints[0].Sum)
	})
}

func TestBoundExplicitBucketHistogramIdleHandlesDoNotAllocateSlots(t *testing.T) {
	for _, temp := range []metricdata.Temporality{
		metricdata.DeltaTemporality,
		metricdata.CumulativeTemporality,
	} {
		t.Run(temp.String(), func(t *testing.T) {
			ctx := t.Context()
			agg := Builder[int64]{
				Temporality: temp,
			}.BoundExplicitBucketHistogram(bounds, false, false)

			const numHandles = 2000
			handles := make([]BoundMeasure[int64], numHandles)
			for i := range handles {
				handles[i] = agg.Bind(attribute.NewSet(attribute.Int("k", i)))
			}

			// All handles idle: collecting into a fresh destination must not
			// allocate DataPoints capacity for the unmeasured bound handles.
			var dest metricdata.Aggregation
			require.Equal(t, 0, agg.ComputeAggregation(&dest))
			h, ok := dest.(metricdata.Histogram[int64])
			require.True(t, ok)
			assert.Empty(t, h.DataPoints)
			assert.Equal(t, 0, cap(h.DataPoints))

			// Measure only 2 of the 2,000 handles: DataPoints capacity grows
			// only for measured points, not for all pinned handles.
			handles[0](ctx, 2)
			handles[1](ctx, 10)
			var dest2 metricdata.Aggregation
			require.Equal(t, 2, agg.ComputeAggregation(&dest2))
			h, ok = dest2.(metricdata.Histogram[int64])
			require.True(t, ok)
			require.Len(t, h.DataPoints, 2)
			assert.Less(t, cap(h.DataPoints), 16)

			// Subsequent collection reusing dest2 keeps existing BucketCounts
			// backing slices and emits updated measurements without growing.
			prevCap := cap(h.DataPoints)
			prevBuckets0 := &h.DataPoints[0].BucketCounts[0]
			prevBuckets1 := &h.DataPoints[1].BucketCounts[0]
			handles[0](ctx, 1)
			handles[1](ctx, 3)
			require.Equal(t, 2, agg.ComputeAggregation(&dest2))
			h = dest2.(metricdata.Histogram[int64])
			require.Len(t, h.DataPoints, 2)
			assert.Equal(t, prevCap, cap(h.DataPoints))
			assert.Same(t, prevBuckets0, &h.DataPoints[0].BucketCounts[0])
			assert.Same(t, prevBuckets1, &h.DataPoints[1].BucketCounts[0])
		})
	}
}

func BenchmarkBoundExplicitBucketHistogramIdleCollect(b *testing.B) {
	for _, temp := range []metricdata.Temporality{
		metricdata.CumulativeTemporality,
		metricdata.DeltaTemporality,
	} {
		b.Run("Int64/"+temp.String(), func(b *testing.B) {
			agg := Builder[int64]{
				Temporality: temp,
			}.BoundExplicitBucketHistogram(bounds, noMinMax, false)
			for i := range 2000 {
				agg.Bind(attribute.NewSet(attribute.Int("k", i)))
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				// Simulate SDK pipeline discarding empty results each cycle.
				var dest metricdata.Aggregation
				agg.ComputeAggregation(&dest)
			}
		})
	}
}

func TestBoundDeltaHistogramUnboundReuseAndBoundedEviction(t *testing.T) {
	fltrCarol := attribute.NewSet(userCarol)
	fltrDave := attribute.NewSet(userDave)
	userEve := attribute.String(keyUser, "Eve")
	eve := attribute.NewSet(userEve, adminFalse)
	fltrEve := attribute.NewSet(userEve)

	t.Run("ReusesRecurringUnboundEntries", func(t *testing.T) {
		ctx := t.Context()
		var created atomic.Int32
		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				created.Add(1)
				return &dropRes[int64]{}
			},
		}.BoundExplicitBucketHistogram(bounds, false, false)

		bmAlice := agg.Bind(alice)
		require.Equal(t, int32(2), created.Load(), "Bind initializes both hot and cold buffers")

		var dest metricdata.Aggregation
		for cycle := int64(1); cycle <= 6; cycle++ {
			bmAlice(ctx, cycle)
			agg.Measure(ctx, cycle*2, bob)
			agg.Measure(ctx, cycle*3, carol)

			require.Equal(t, 3, agg.ComputeAggregation(&dest))
			h := dest.(metricdata.Histogram[int64])
			byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
			for _, dp := range h.DataPoints {
				byAttr[dp.Attributes] = dp
			}
			assert.Equal(t, cycle, byAttr[fltrAlice].Sum)
			assert.Equal(t, cycle*2, byAttr[fltrBob].Sum)
			assert.Equal(t, cycle*3, byAttr[fltrCarol].Sum)
		}

		// After warm-up across both buffers (2 cycles), recurring unbound entries
		// must be reused with zero additional entry/reservoir creations.
		assert.Equal(t, int32(6), created.Load())
	})

	t.Run("EvictsIdleUnboundEntriesAfterOneIdleCycle", func(t *testing.T) {
		ctx := t.Context()
		var created atomic.Int32
		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				created.Add(1)
				return &dropRes[int64]{}
			},
		}.BoundExplicitBucketHistogram(bounds, false, false)

		var dest metricdata.Aggregation
		// Populate bob in both buffer 0 and buffer 1.
		agg.Measure(ctx, 1, bob)
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		agg.Measure(ctx, 2, bob)
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		require.Equal(t, int32(2), created.Load())

		// Two idle collections (one per buffer) must evict stale unbound bob entries.
		require.Equal(t, 0, agg.ComputeAggregation(&dest))
		require.Equal(t, 0, agg.ComputeAggregation(&dest))

		// Recording bob again after eviction must recreate its entries in both buffers.
		agg.Measure(ctx, 3, bob)
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		agg.Measure(ctx, 4, bob)
		require.Equal(t, 1, agg.ComputeAggregation(&dest))
		assert.Equal(t, int32(4), created.Load())
	})

	t.Run("CardinalityTurnoverWithStaleUnboundEntries", func(t *testing.T) {
		ctx := t.Context()
		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3, // 2 concrete + 1 overflow
		}.BoundExplicitBucketHistogram(bounds, false, false)

		var dest metricdata.Aggregation
		// Cycle 1 (buf0): fill concrete slots with alice, bob and overflow carol.
		agg.Measure(ctx, 1, alice)
		agg.Measure(ctx, 2, bob)
		agg.Measure(ctx, 3, carol)
		require.Equal(t, 3, agg.ComputeAggregation(&dest))

		// Cycle 2 (buf1): empty collect swaps hot back to buf0 (which holds stale
		// alice, bob, and overflowSet entries).
		require.Equal(t, 0, agg.ComputeAggregation(&dest))

		// Cycle 3 (buf0): dave and eve claim the 2 concrete slots; stale alice
		// must overflow rather than bypassing the cardinality limit.
		agg.Measure(ctx, 4, dave)
		agg.Measure(ctx, 5, eve)
		agg.Measure(ctx, 6, alice)
		require.Equal(t, 3, agg.ComputeAggregation(&dest))
		h := dest.(metricdata.Histogram[int64])
		byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
		for _, dp := range h.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		assert.Equal(t, int64(4), byAttr[fltrDave].Sum)
		assert.Equal(t, int64(5), byAttr[fltrEve].Sum)
		assert.Equal(t, int64(6), byAttr[overflowSet].Sum)
	})

	t.Run("BindAccountingWithStaleUnboundEntries", func(t *testing.T) {
		ctx := t.Context()
		agg := Builder[int64]{
			Temporality:      metricdata.DeltaTemporality,
			Filter:           attrFltr,
			AggregationLimit: 3, // 2 concrete + 1 overflow
		}.BoundExplicitBucketHistogram(bounds, false, false)

		var dest metricdata.Aggregation
		// Cycle 1 (buf0): populate stale alice, bob, and overflowSet in buf0.
		agg.Measure(ctx, 1, alice)
		agg.Measure(ctx, 2, bob)
		agg.Measure(ctx, 3, carol)
		require.Equal(t, 3, agg.ComputeAggregation(&dest))

		// Cycle 2 (buf1): swap hot back to buf0.
		require.Equal(t, 0, agg.ComputeAggregation(&dest))

		// Bind dave (concrete 1) and promote stale alice (concrete 2).
		bmDave := agg.Bind(dave)
		bmAlice := agg.Bind(alice)
		// Bind bob at limit: must route to overflow (not promote stale concrete bob).
		bmBob := agg.Bind(bob)

		bmDave(ctx, 10)
		bmAlice(ctx, 20)
		bmBob(ctx, 30)
		agg.Measure(ctx, 40, eve) // also overflows

		require.Equal(t, 3, agg.ComputeAggregation(&dest))
		h := dest.(metricdata.Histogram[int64])
		byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
		for _, dp := range h.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		assert.Equal(t, int64(10), byAttr[fltrDave].Sum)
		assert.Equal(t, int64(20), byAttr[fltrAlice].Sum)
		assert.Equal(t, int64(70), byAttr[overflowSet].Sum)

		// Verify cold buffer (buf1, now hot) has the exact same bound concrete slots
		// and cardinality limit enforcement on the following cycle.
		bmDave(ctx, 1)
		bmAlice(ctx, 2)
		bmBob(ctx, 3)
		agg.Measure(ctx, 4, eve)
		require.Equal(t, 3, agg.ComputeAggregation(&dest))
		h = dest.(metricdata.Histogram[int64])
		byAttr = make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
		for _, dp := range h.DataPoints {
			byAttr[dp.Attributes] = dp
		}
		assert.Equal(t, int64(1), byAttr[fltrDave].Sum)
		assert.Equal(t, int64(2), byAttr[fltrAlice].Sum)
		assert.Equal(t, int64(7), byAttr[overflowSet].Sum)
	})

	t.Run("BindReplacesStaleColdEntryPreservesLimit", func(t *testing.T) {
		t.Run("StaleConcreteColdEntries", func(t *testing.T) {
			ctx := t.Context()
			agg := Builder[int64]{
				Temporality:      metricdata.DeltaTemporality,
				Filter:           attrFltr,
				AggregationLimit: 3, // 2 concrete + 1 overflow
			}.BoundExplicitBucketHistogram(bounds, false, false)

			var dest metricdata.Aggregation
			// Cycle 1 (buf0 hot): record unbound alice and bob so Collect 1 leaves
			// both as stale unbound entries in buf0 (now cold, buf0.len == 0).
			agg.Measure(ctx, 1, alice)
			agg.Measure(ctx, 2, bob)
			require.Equal(t, 2, agg.ComputeAggregation(&dest))

			// Cycle 2 (buf1 hot, buf0 cold): Bind alice and bob, replacing the stale
			// unbound entries in cold buf0. Each replacement must increment buf0.len.
			bmAlice := agg.Bind(alice)
			bmBob := agg.Bind(bob)
			// Collect 2 swaps buf0 back to hot.
			require.Equal(t, 0, agg.ComputeAggregation(&dest))

			// Cycle 3 (buf0 hot): alice and bob hold both concrete slots in buf0, so
			// unbound carol and dave must both route to overflowSet (max 3 points).
			bmAlice(ctx, 10)
			bmBob(ctx, 20)
			agg.Measure(ctx, 30, carol)
			agg.Measure(ctx, 40, dave)

			require.Equal(t, 3, agg.ComputeAggregation(&dest))
			h := dest.(metricdata.Histogram[int64])
			byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
			for _, dp := range h.DataPoints {
				byAttr[dp.Attributes] = dp
			}
			assert.Equal(t, int64(10), byAttr[fltrAlice].Sum)
			assert.Equal(t, int64(20), byAttr[fltrBob].Sum)
			assert.Equal(t, int64(70), byAttr[overflowSet].Sum)
		})

		t.Run("StaleOverflowColdEntry", func(t *testing.T) {
			ctx := t.Context()
			agg := Builder[int64]{
				Temporality:      metricdata.DeltaTemporality,
				Filter:           attrFltr,
				AggregationLimit: 3, // 2 concrete + 1 overflow
			}.BoundExplicitBucketHistogram(bounds, false, false)

			var dest metricdata.Aggregation
			// Cycle 1 (buf0 hot): overflow carol so Collect 1 leaves a stale unbound
			// overflowSet entry in buf0 (now cold, buf0.len == 0).
			agg.Measure(ctx, 1, alice)
			agg.Measure(ctx, 2, bob)
			agg.Measure(ctx, 3, carol)
			require.Equal(t, 3, agg.ComputeAggregation(&dest))

			// Cycle 2 (buf1 hot, buf0 cold): fill buf1's 2 concrete slots with unbound
			// dave and eve, then Bind carol at limit so it replaces the stale
			// overflowSet entry in cold buf0 (must increment buf0.len to 1 alongside
			// hasOverflowEntry=true so concrete == 0, not -1).
			agg.Measure(ctx, 4, dave)
			agg.Measure(ctx, 5, eve)
			bmCarol := agg.Bind(carol)
			// Collect 2 emits dave, eve and swaps buf0 back to hot.
			require.Equal(t, 2, agg.ComputeAggregation(&dest))

			// Cycle 3 (buf0 hot): buf0 has bound overflowSet (0 concrete bound), so
			// dave and eve take the 2 concrete slots and alice must overflow with bmCarol.
			agg.Measure(ctx, 10, dave)
			agg.Measure(ctx, 20, eve)
			agg.Measure(ctx, 30, alice)
			bmCarol(ctx, 40)

			require.Equal(t, 3, agg.ComputeAggregation(&dest))
			h := dest.(metricdata.Histogram[int64])
			byAttr := make(map[attribute.Set]metricdata.HistogramDataPoint[int64], len(h.DataPoints))
			for _, dp := range h.DataPoints {
				byAttr[dp.Attributes] = dp
			}
			assert.Equal(t, int64(10), byAttr[fltrDave].Sum)
			assert.Equal(t, int64(20), byAttr[fltrEve].Sum)
			assert.Equal(t, int64(70), byAttr[overflowSet].Sum)
		})
	})

	t.Run("StaleUnboundExemplarsFilteredOnReuse", func(t *testing.T) {
		c := new(clock)
		t.Cleanup(c.Register())

		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
			Filter:      attrFltr,
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				return &clockFilteredReservoir[int64]{
					filter:    exemplar.TraceBasedFilter,
					reservoir: exemplar.NewFixedSizeReservoir(1),
				}
			},
		}.BoundExplicitBucketHistogram(bounds, false, false)

		sc := trace.NewSpanContext(trace.SpanContextConfig{
			TraceID:    trace.TraceID{0x01, 0x02, 0x03, 0x04},
			SpanID:     trace.SpanID{0x05, 0x06, 0x07, 0x08},
			TraceFlags: trace.FlagsSampled,
		})
		sampledCtx := trace.ContextWithSpanContext(t.Context(), sc)

		collectOne := func() metricdata.HistogramDataPoint[int64] {
			t.Helper()
			var dest metricdata.Aggregation
			require.Equal(t, 1, agg.ComputeAggregation(&dest))
			h := dest.(metricdata.Histogram[int64])
			require.Len(t, h.DataPoints, 1)
			return h.DataPoints[0]
		}

		// Cycles 1 & 2 (buf0 & buf1): sampled unbound measurements emit exemplars.
		agg.Measure(sampledCtx, 1, bob)
		dp := collectOne()
		require.Len(t, dp.Exemplars, 1)
		assert.Equal(t, int64(1), dp.Exemplars[0].Value)

		agg.Measure(sampledCtx, 2, bob)
		dp = collectOne()
		require.Len(t, dp.Exemplars, 1)
		assert.Equal(t, int64(2), dp.Exemplars[0].Value)

		// Cycles 3 & 4 (reused buf0 & buf1): unsampled measurements must not leak
		// prior-cycle exemplars.
		agg.Measure(t.Context(), 3, bob)
		dp = collectOne()
		assert.Equal(t, int64(3), dp.Sum)
		assert.Empty(t, dp.Exemplars)

		agg.Measure(t.Context(), 4, bob)
		dp = collectOne()
		assert.Equal(t, int64(4), dp.Sum)
		assert.Empty(t, dp.Exemplars)

		// Cycle 5 (reused buf0): fresh sampled measurement emits a new exemplar.
		agg.Measure(sampledCtx, 5, bob)
		dp = collectOne()
		assert.Equal(t, int64(5), dp.Sum)
		require.Len(t, dp.Exemplars, 1)
		assert.Equal(t, int64(5), dp.Exemplars[0].Value)
	})
}

func BenchmarkBoundExplicitBucketHistogramCollectCycle(b *testing.B) {
	ctx := b.Context()
	const seriesCount = 100
	attrs := make([]attribute.Set, seriesCount)
	for i := range attrs {
		attrs[i] = attribute.NewSet(attribute.Int("value", i))
	}

	b.Run("Delta/100Unbound", func(b *testing.B) {
		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
		}.BoundExplicitBucketHistogram(bounds, noMinMax, false)
		got := &bmarkRes
		for range 2 {
			for _, attr := range attrs {
				agg.Measure(ctx, 1, attr)
			}
			agg.ComputeAggregation(got)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for _, attr := range attrs {
				agg.Measure(ctx, 1, attr)
			}
			agg.ComputeAggregation(got)
		}
	})

	b.Run("Delta/1Bound99Unbound", func(b *testing.B) {
		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
		}.BoundExplicitBucketHistogram(bounds, noMinMax, false)
		bm0 := agg.Bind(attrs[0])
		unbound := attrs[1:]
		got := &bmarkRes
		for range 2 {
			bm0(ctx, 1)
			for _, attr := range unbound {
				agg.Measure(ctx, 1, attr)
			}
			agg.ComputeAggregation(got)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			bm0(ctx, 1)
			for _, attr := range unbound {
				agg.Measure(ctx, 1, attr)
			}
			agg.ComputeAggregation(got)
		}
	})

	b.Run("Delta/100Bound", func(b *testing.B) {
		agg := Builder[int64]{
			Temporality: metricdata.DeltaTemporality,
		}.BoundExplicitBucketHistogram(bounds, noMinMax, false)
		handles := make([]BoundMeasure[int64], len(attrs))
		for i, attr := range attrs {
			handles[i] = agg.Bind(attr)
		}
		got := &bmarkRes
		for range 2 {
			for _, bm := range handles {
				bm(ctx, 1)
			}
			agg.ComputeAggregation(got)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for _, bm := range handles {
				bm(ctx, 1)
			}
			agg.ComputeAggregation(got)
		}
	})
}

func BenchmarkBoundExplicitBucketHistogram(b *testing.B) {
	b.Run(
		"Int64/Cumulative",
		benchmarkBoundAggregate(func() (Measure[int64], ComputeAggregation, Binder[int64]) {
			h := Builder[int64]{
				Temporality: metricdata.CumulativeTemporality,
			}.BoundExplicitBucketHistogram(bounds, noMinMax, false)
			return h.Measure, h.ComputeAggregation, h.Bind
		}),
	)
	b.Run(
		"Int64/Delta",
		benchmarkBoundAggregate(func() (Measure[int64], ComputeAggregation, Binder[int64]) {
			h := Builder[int64]{
				Temporality: metricdata.DeltaTemporality,
			}.BoundExplicitBucketHistogram(bounds, noMinMax, false)
			return h.Measure, h.ComputeAggregation, h.Bind
		}),
	)
	b.Run(
		"Float64/Cumulative",
		benchmarkBoundAggregate(func() (Measure[float64], ComputeAggregation, Binder[float64]) {
			h := Builder[float64]{
				Temporality: metricdata.CumulativeTemporality,
			}.BoundExplicitBucketHistogram(bounds, noMinMax, false)
			return h.Measure, h.ComputeAggregation, h.Bind
		}),
	)
	b.Run(
		"Float64/Delta",
		benchmarkBoundAggregate(func() (Measure[float64], ComputeAggregation, Binder[float64]) {
			h := Builder[float64]{
				Temporality: metricdata.DeltaTemporality,
			}.BoundExplicitBucketHistogram(bounds, noMinMax, false)
			return h.Measure, h.ComputeAggregation, h.Bind
		}),
	)
}
