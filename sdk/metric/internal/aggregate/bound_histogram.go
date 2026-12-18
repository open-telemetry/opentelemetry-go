// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"runtime"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/internal/x"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// BoundExplicitBucketHistogram contains the operations of a bound-aware
// explicit bucket Histogram aggregation.
//
// Measurements recorded via Measure (unbound) and Bind (bound) for the same
// attribute set share a data point and cardinality slot when they resolve to
// the same series. A bound handle retains the series routing chosen at Bind:
// a delta handle bound while concrete slots are full stays routed to the
// overflow series even if a later collection frees a concrete slot for
// subsequent unbound Measure calls with the same attributes.
type BoundExplicitBucketHistogram[N int64 | float64] struct {
	Measure            Measure[N]
	ComputeAggregation ComputeAggregation
	Bind               Binder[N]
}

type pendingHistogramReservoir[N int64 | float64] struct {
	dpIdx int
	res   FilteredExemplarReservoir[N]
}

type boundDeltaHistogram[N int64 | float64] struct {
	vals boundHotColdMap[histogramPoint[N]]

	collectMux sync.Mutex
	collectRes []pendingHistogramReservoir[N]

	start    time.Time
	noMinMax bool
	noSum    bool
	bounds   []float64
	newRes   func(attribute.Set) FilteredExemplarReservoir[N]
}

func newBoundDeltaHistogram[N int64 | float64](
	boundaries []float64,
	noMinMax, noSum bool,
	limit int,
	r func(attribute.Set) FilteredExemplarReservoir[N],
) *boundDeltaHistogram[N] {
	// Keep our own sorted copy of boundaries so caller mutations cannot
	// desynchronize bucket counts from bounds.
	b := slices.Clone(boundaries)
	slices.Sort(b)

	h := &boundDeltaHistogram[N]{
		start:    now(),
		noMinMax: noMinMax,
		noSum:    noSum,
		bounds:   b,
		newRes:   r,
	}
	h.vals.init(limit)
	h.vals.promoteActiveCold = true
	return h
}

func (s *boundDeltaHistogram[N]) initValue(v *histogramPoint[N], attr attribute.Set) {
	r := s.newRes(attr)
	_, isDrop := r.(*dropRes[N])
	v.res = r
	v.attrs = attr
	v.dropExemplars = isDrop
	// N+1 buckets: (-inf, b[0]], (b[0], b[1]], ..., (b[N-1], +inf).
	v.counts = make([]atomic.Uint64, len(s.bounds)+1)
}

func (s *boundDeltaHistogram[N]) recordCounters(c *histogramPointCounters[N], idx int, value N) {
	c.counts[idx].Add(1)
	if !s.noMinMax {
		c.minMax.Update(value)
	}
	if !s.noSum {
		c.total.add(value)
	}
}

func (s *boundDeltaHistogram[N]) measure(ctx context.Context, value N, lazy lazyFilteredAttributes) {
	idx := sort.SearchFloat64s(s.bounds, float64(value))

	hotIdx := s.vals.start()
	defer s.vals.done(hotIdx)

	e := s.vals.hot(hotIdx).LoadOrStoreAttr(lazy, s.initValue)
	s.recordCounters(&e.val.histogramPointCounters, idx, value)
	if !e.measured.Load() {
		e.measured.Store(true)
	}
	if !e.val.dropExemplars {
		e.val.res.Offer(ctx, value, lazy)
	}
}

func (s *boundDeltaHistogram[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	entries := s.vals.pin(lazy, s.initValue)
	if entries[0].val.dropExemplars && entries[1].val.dropExemplars {
		return func(_ context.Context, val N) {
			idx := sort.SearchFloat64s(s.bounds, float64(val))
			hotIdx := s.vals.start()
			e := entries[hotIdx]
			s.recordCounters(&e.val.histogramPointCounters, idx, val)
			if !e.measured.Load() {
				e.measured.Store(true)
			}
			// Direct done call: nothing above invokes external code or can panic,
			// avoiding deferwrap overhead on this hot path.
			s.vals.done(hotIdx)
		}
	}
	return func(ctx context.Context, val N) {
		idx := sort.SearchFloat64s(s.bounds, float64(val))
		hotIdx := s.vals.start()
		defer s.vals.done(hotIdx)
		e := entries[hotIdx]
		s.recordCounters(&e.val.histogramPointCounters, idx, val)
		if !e.measured.Load() {
			e.measured.Store(true)
		}
		if !e.val.dropExemplars {
			e.val.res.Offer(ctx, val, lazy)
		}
	}
}

func (s *boundDeltaHistogram[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	s.collectMux.Lock()
	defer s.collectMux.Unlock()

	// If *dest is not a metricdata.Histogram, memory reuse is missed. In that
	// case, use the zero-value h and hope for better alignment next cycle.
	h, _ := (*dest).(metricdata.Histogram[N])
	h.Temporality = metricdata.DeltaTemporality

	hDPts, start, n := s.snapshotCold(h.DataPoints)

	// Invoke reservoir callbacks after cold.lenMux is released so a custom
	// reservoir's Collect can call Bind without deadlocking. collectMux keeps
	// collection serialized so the cold buffer cannot swap back to hot
	// (preventing concurrent Offer calls on the snapshotted reservoirs) until
	// all reservoir callbacks finish.
	pending := s.collectRes
	defer func() {
		clear(pending)
		s.collectRes = pending[:0]
	}()
	for _, p := range pending {
		collectExemplarsAfter[N](&hDPts[p.dpIdx].Exemplars, start, p.res.Collect)
	}

	h.DataPoints = hDPts[:n]
	*dest = h

	return n
}

func (s *boundDeltaHistogram[N]) swapHotForCollect() (coldIdx, uint64, time.Time) {
	s.vals.pinMux.Lock()
	defer s.vals.pinMux.Unlock()

	// Sample t and mark the outgoing hot buffer draining under pinMux right
	// before flipping so a concurrent pin() cannot select the old hot index
	// across the flip and reserve slots against the wrong buffer. Releasing
	// pinMux before waiting for in-flight measurements prevents deadlock when
	// an exemplar filter/Offer callback calls Bind during the drain wait.
	t := now()
	n := s.vals.startedCountAndHotIdx.Load()
	curHot := n >> 63
	s.vals.hotColdValMap[curHot].draining.Store(true)

	coldIdxVal := (^n) >> 63
	n = s.vals.startedCountAndHotIdx.Swap(coldIdxVal << 63)
	hotIdxVal := n >> 63
	startedCount := n & ((1 << 63) - 1)
	return coldIdx(hotIdxVal), startedCount, t
}

func (s *boundDeltaHistogram[N]) snapshotCold(
	in []metricdata.HistogramDataPoint[N],
) (hDPts []metricdata.HistogramDataPoint[N], start time.Time, n int) {
	readIdx, startedCount, t := s.swapHotForCollect()
	// Wait for all measurements to the previously-hot buffer to finish without
	// holding pinMux so in-flight exemplar filter/Offer callbacks can call Bind.
	for startedCount != s.vals.endedCounts[readIdx].Load() {
		runtime.Gosched()
	}
	s.vals.endedCounts[readIdx].Store(0)

	cold := &s.vals.hotColdValMap[readIdx]
	cold.lenMux.Lock()
	defer cold.lenMux.Unlock()
	defer cold.draining.Store(false)

	start = s.start
	// Do not allow modification of our copy of bounds.
	var bounds []float64
	// Reuse existing destination slots up to cap without pre-allocating for
	// idle pinned handles; grow on demand only when emitting measured points.
	hDPts = in[:cap(in)]
	pending := s.collectRes[:0]

	prevCycle := cold.advanceCycle()

	var i int
	cold.Range(func(key, value any) bool {
		e := value.(*boundEntry[histogramPoint[N]])
		state := e.state.Load()
		if state&boundEntryPendingMask != 0 {
			// Activate entries pinned while this buffer was draining so they
			// count toward cold.len for the next cycle; they could not have
			// received measurements without first being activated in LoadOrStoreAttr.
			e.setBound()
			cold.len++
			return true
		}
		bound := state&boundEntryBoundMask != 0
		if e.measured.Load() {
			if bounds == nil {
				bounds = slices.Clone(s.bounds)
			}
			if i >= len(hDPts) {
				hDPts = append(hDPts, metricdata.HistogramDataPoint[N]{})
			}
			dp := &hDPts[i]
			count := e.val.loadCountsInto(&dp.BucketCounts)
			dp.Attributes = e.val.attrs
			dp.StartTime = start
			dp.Time = t
			dp.Count = count
			dp.Bounds = bounds

			if !s.noSum {
				dp.Sum = e.val.total.load()
			} else {
				dp.Sum = 0
			}

			if !s.noMinMax && e.val.minMax.set.Load() {
				dp.Min = metricdata.NewExtrema(e.val.minMax.minimum.Load())
				dp.Max = metricdata.NewExtrema(e.val.minMax.maximum.Load())
			} else {
				dp.Min = metricdata.Extrema[N]{}
				dp.Max = metricdata.Extrema[N]{}
			}

			if e.val.dropExemplars {
				clear(dp.Exemplars)
				dp.Exemplars = dp.Exemplars[:0]
			} else {
				pending = append(pending, pendingHistogramReservoir[N]{dpIdx: i, res: e.val.res})
			}

			i++
			e.val.reset()
			e.measured.Store(false)
		}
		if !bound {
			if state == prevCycle {
				// Keep recently active unbound entries resident for one idle
				// cycle so recurring unbound series reuse their map slot,
				// counters, and reservoir without reallocating, while freeing
				// their active cardinality slot in cold.len.
				cold.len--
			} else {
				cold.Delete(key)
			}
		}
		return true
	})
	cold.hasOverflowEntry = cold.boundOverflow
	cold.overflow.Store(cold.boundOverflow && cold.atLimitLocked())

	// The delta collection cycle resets.
	s.start = t
	s.collectRes = pending

	return hDPts, start, i
}

type boundCumulativeHistogramPoint[N int64 | float64] struct {
	hotColdHistogramPoint[N]
	once sync.Once
}

type boundCumulativeHistogram[N int64 | float64] struct {
	values boundLimitedSyncMap[boundCumulativeHistogramPoint[N]]

	start    time.Time
	noMinMax bool
	noSum    bool
	bounds   []float64
	newRes   func(attribute.Set) FilteredExemplarReservoir[N]
}

func newBoundCumulativeHistogram[N int64 | float64](
	boundaries []float64,
	noMinMax, noSum bool,
	limit int,
	r func(attribute.Set) FilteredExemplarReservoir[N],
) *boundCumulativeHistogram[N] {
	// Keep our own sorted copy of boundaries so caller mutations cannot
	// desynchronize bucket counts from bounds.
	b := slices.Clone(boundaries)
	slices.Sort(b)
	return &boundCumulativeHistogram[N]{
		start:    now(),
		noMinMax: noMinMax,
		noSum:    noSum,
		bounds:   b,
		newRes:   r,
		values: boundLimitedSyncMap[boundCumulativeHistogramPoint[N]]{
			limitedSyncMap: limitedSyncMap[*boundEntry[boundCumulativeHistogramPoint[N]]]{aggLimit: limit},
		},
	}
}

func (s *boundCumulativeHistogram[N]) initValue(v *boundCumulativeHistogramPoint[N], attr attribute.Set) {
	r := s.newRes(attr)
	_, isDrop := r.(*dropRes[N])
	v.res = r
	v.attrs = attr
	v.dropExemplars = isDrop
	// N+1 buckets for both hot and cold counter sets.
	v.hotColdPoint[0].counts = make([]atomic.Uint64, len(s.bounds)+1)
	v.hotColdPoint[1].counts = make([]atomic.Uint64, len(s.bounds)+1)
}

func (s *boundCumulativeHistogram[N]) recordCounters(c *histogramPointCounters[N], idx int, value N) {
	c.counts[idx].Add(1)
	if !s.noMinMax {
		c.minMax.Update(value)
	}
	if !s.noSum {
		c.total.add(value)
	}
}

func markCumulativeHistogramMeasured[N int64 | float64](e *boundEntry[boundCumulativeHistogramPoint[N]]) {
	e.val.once.Do(func() {
		e.val.startTime = now()
		e.measured.Store(true)
	})
}

func (s *boundCumulativeHistogram[N]) measure(ctx context.Context, value N, lazy lazyFilteredAttributes) {
	e := s.values.LoadOrStoreAttr(lazy, s.initValue)
	idx := sort.SearchFloat64s(s.bounds, float64(value))

	hotIdx := e.val.hcwg.start()
	defer e.val.hcwg.done(hotIdx)

	s.recordCounters(&e.val.hotColdPoint[hotIdx], idx, value)
	if !e.measured.Load() {
		markCumulativeHistogramMeasured(e)
	}
	if !e.val.dropExemplars {
		e.val.res.Offer(ctx, value, lazy)
	}
}

func (s *boundCumulativeHistogram[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	e := s.values.pin(lazy, s.initValue)
	if e.val.dropExemplars {
		return func(_ context.Context, val N) {
			idx := sort.SearchFloat64s(s.bounds, float64(val))
			hotIdx := e.val.hcwg.start()
			s.recordCounters(&e.val.hotColdPoint[hotIdx], idx, val)
			if !e.measured.Load() {
				markCumulativeHistogramMeasured(e)
			}
			// Direct done call: nothing above invokes external code or can panic,
			// avoiding deferwrap overhead on this hot path.
			e.val.hcwg.done(hotIdx)
		}
	}
	return func(ctx context.Context, val N) {
		idx := sort.SearchFloat64s(s.bounds, float64(val))
		hotIdx := e.val.hcwg.start()
		defer e.val.hcwg.done(hotIdx)
		s.recordCounters(&e.val.hotColdPoint[hotIdx], idx, val)
		if !e.measured.Load() {
			markCumulativeHistogramMeasured(e)
		}
		e.val.res.Offer(ctx, val, lazy)
	}
}

func (s *boundCumulativeHistogram[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	t := now()

	// If *dest is not a metricdata.Histogram, memory reuse is missed. In that
	// case, use the zero-value h and hope for better alignment next cycle.
	h, _ := (*dest).(metricdata.Histogram[N])
	h.Temporality = metricdata.CumulativeTemporality

	// Do not allow modification of our copy of bounds.
	var bounds []float64

	// Reuse existing destination slots up to cap so loadCountsInto and
	// collectExemplars can reuse BucketCounts/Exemplars slices from the
	// previous cycle without pre-allocating slots for idle bound handles.
	// Extra slots are appended on demand only when emitting measured points.
	hDPts := h.DataPoints[:cap(h.DataPoints)]

	perSeriesStartTimeEnabled := x.PerSeriesStartTimestamps.Enabled()

	var i int
	s.values.Range(func(_, value any) bool {
		e := value.(*boundEntry[boundCumulativeHistogramPoint[N]])
		if !e.measured.Load() {
			return true
		}

		val := &e.val.hotColdHistogramPoint
		startTime := s.start
		if perSeriesStartTimeEnabled {
			startTime = val.startTime
			if startTime.After(t) {
				// Defer series whose first measurement occurred after this
				// collection sampled t so StartTime never exceeds Time.
				return true
			}
		}

		if bounds == nil {
			bounds = slices.Clone(s.bounds)
		}

		// Swap, observe, and clear the point.
		readIdx := val.hcwg.swapHotAndWait()

		// Grow on demand when emitting more measured points than existing capacity.
		if i >= len(hDPts) {
			hDPts = append(hDPts, metricdata.HistogramDataPoint[N]{})
		}
		dp := &hDPts[i]

		count := val.hotColdPoint[readIdx].loadCountsInto(&dp.BucketCounts)
		dp.Attributes = val.attrs
		dp.StartTime = startTime
		dp.Time = t
		dp.Count = count
		dp.Bounds = bounds
		if !s.noSum {
			dp.Sum = val.hotColdPoint[readIdx].total.load()
		} else {
			// Slot may be reused; clear stale Sum from previous series.
			dp.Sum = 0
		}
		if !s.noMinMax && val.hotColdPoint[readIdx].minMax.set.Load() {
			dp.Min = metricdata.NewExtrema(val.hotColdPoint[readIdx].minMax.minimum.Load())
			dp.Max = metricdata.NewExtrema(val.hotColdPoint[readIdx].minMax.maximum.Load())
		} else {
			// Slot may be reused; clear stale Min/Max from previous series.
			dp.Min = metricdata.Extrema[N]{}
			dp.Max = metricdata.Extrema[N]{}
		}
		// Once we've read the point, merge it back into the hot histogram
		// point since it is cumulative.
		hotIdx := hotIdx((readIdx + 1) % 2)
		val.hotColdPoint[readIdx].mergeIntoAndReset(&val.hotColdPoint[hotIdx], s.noMinMax, s.noSum)

		collectExemplars(&dp.Exemplars, val.res.Collect)

		i++
		return true
	})

	h.DataPoints = hDPts[:i]
	*dest = h

	return i
}

// BoundExplicitBucketHistogram returns an explicit bucket Histogram
// aggregation with bound-instrument support.
func (b Builder[N]) BoundExplicitBucketHistogram(
	boundaries []float64,
	noMinMax, noSum bool,
) BoundExplicitBucketHistogram[N] {
	switch b.Temporality {
	case metricdata.DeltaTemporality:
		h := newBoundDeltaHistogram[N](boundaries, noMinMax, noSum, b.AggregationLimit, b.resFunc())
		return BoundExplicitBucketHistogram[N]{
			Measure:            b.filter(h.measure),
			ComputeAggregation: h.collect,
			Bind:               b.bind(h.bind),
		}
	default:
		h := newBoundCumulativeHistogram[N](boundaries, noMinMax, noSum, b.AggregationLimit, b.resFunc())
		return BoundExplicitBucketHistogram[N]{
			Measure:            b.filter(h.measure),
			ComputeAggregation: h.collect,
			Bind:               b.bind(h.bind),
		}
	}
}
