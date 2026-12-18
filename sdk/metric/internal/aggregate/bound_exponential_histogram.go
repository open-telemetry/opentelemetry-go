// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"math"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/internal/x"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

type expoHistogramConfig struct {
	maxSize  int
	maxScale int32
	noMinMax bool
	noSum    bool
}

func isInvalidExpoMeasurement[N int64 | float64](v N) bool {
	f := float64(v)
	return math.IsInf(f, 0) || math.IsNaN(f)
}

func initExpoHistogramDataPoint[N int64 | float64](
	dp *expoHistogramDataPoint[N],
	attrs attribute.Set,
	cfg expoHistogramConfig,
	newRes func(attribute.Set) FilteredExemplarReservoir[N],
) {
	if newRes != nil {
		r := newRes(attrs)
		dp.res = r
		_, isDrop := r.(*dropRes[N])
		dp.dropExemplars = r == nil || isDrop
	} else {
		dp.dropExemplars = true
	}
	dp.attrs = attrs
	dp.maxSize = cfg.maxSize
	dp.noMinMax = cfg.noMinMax
	dp.noSum = cfg.noSum
	dp.scale.Store(cfg.maxScale)
}

// BoundExponentialBucketHistogram contains the operations of a bound-aware
// exponential bucket histogram aggregation.
//
// Measurements recorded via Measure (unbound) and Bind (bound) for the same
// attribute set are aggregated into a single data point on collection and count
// as a single series toward the configured AggregationLimit when they resolve
// to the same series. A bound handle keeps the destination chosen at Bind
// (including overflow) across collections; in delta temporality, an unbound
// Measure for the same attributes may occupy a concrete slot freed by a
// previous collection while an existing overflow-bound handle continues
// recording to overflow.
type BoundExponentialBucketHistogram[N int64 | float64] struct {
	Measure            Measure[N]
	ComputeAggregation ComputeAggregation
	Bind               Binder[N]
}

type deltaExpoExemplarTask[N int64 | float64] struct {
	idx int
	res FilteredExemplarReservoir[N]
}

type boundDeltaExpoHistogram[N int64 | float64] struct {
	expoHistogramConfig

	collectMux    sync.Mutex
	exemplarTasks []deltaExpoExemplarTask[N]
	start         time.Time
	vals          boundHotColdMap[expoHistogramDataPoint[N]]
	newRes        func(attribute.Set) FilteredExemplarReservoir[N]
}

func newBoundDeltaExpoHistogram[N int64 | float64](
	cfg expoHistogramConfig,
	limit int,
	r func(attribute.Set) FilteredExemplarReservoir[N],
) *boundDeltaExpoHistogram[N] {
	e := &boundDeltaExpoHistogram[N]{
		expoHistogramConfig: cfg,
		start:               now(),
		newRes:              r,
	}
	e.vals.init(limit)
	return e
}

func (e *boundDeltaExpoHistogram[N]) initValue(dp *expoHistogramDataPoint[N], attr attribute.Set) {
	initExpoHistogramDataPoint(dp, attr, e.expoHistogramConfig, e.newRes)
}

func (e *boundDeltaExpoHistogram[N]) measure(
	ctx context.Context,
	value N,
	lazy lazyFilteredAttributes,
) {
	// Ignore NaN and infinity.
	if isInvalidExpoMeasurement(value) {
		return
	}

	hotIdx := e.vals.start()
	defer e.vals.done(hotIdx)

	ent := e.vals.hot(hotIdx).LoadOrStoreAttr(lazy, e.initValue)
	ent.val.record(value)
	if !ent.measured.Load() {
		ent.measured.Store(true)
	}
	if !ent.val.dropExemplars {
		ent.val.res.Offer(ctx, value, lazy)
	}
}

func (e *boundDeltaExpoHistogram[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	entries := e.vals.pin(lazy, e.initValue)
	if entries[0].val.dropExemplars && entries[1].val.dropExemplars &&
		e.maxSize > 2 && e.maxScale >= expoMinScale && e.maxScale <= expoMaxScale {
		return func(_ context.Context, val N) {
			if isInvalidExpoMeasurement(val) {
				return
			}
			hotIdx := e.vals.start()
			ent := entries[hotIdx]
			ent.val.record(val)
			if !ent.measured.Load() {
				ent.measured.Store(true)
			}
			// Direct done call: maxSize > 2, expoMinScale <= maxScale <= expoMaxScale,
			// and dropExemplars do not invoke external code or panic, avoiding
			// defer overhead on this hot path.
			e.vals.done(hotIdx)
		}
	}
	return func(ctx context.Context, val N) {
		if isInvalidExpoMeasurement(val) {
			return
		}
		hotIdx := e.vals.start()
		defer e.vals.done(hotIdx)
		ent := entries[hotIdx]
		ent.val.record(val)
		if !ent.measured.Load() {
			ent.measured.Store(true)
		}
		if !ent.val.dropExemplars {
			ent.val.res.Offer(ctx, val, lazy)
		}
	}
}

func (e *boundDeltaExpoHistogram[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	e.collectMux.Lock()
	defer e.collectMux.Unlock()

	// If *dest is not a metricdata.ExponentialHistogram, memory reuse is missed.
	// In that case, use the zero-value h and hope for better alignment next cycle.
	h, _ := (*dest).(metricdata.ExponentialHistogram[N])
	h.Temporality = metricdata.DeltaTemporality

	e.vals.pinMux.Lock()
	t := now()
	readIdx, startedCount := e.vals.startDrainLocked()
	e.vals.pinMux.Unlock()

	e.vals.waitCold(readIdx, startedCount)

	hDPts, i, prevStart := e.collectCold(readIdx, t, h.DataPoints)
	defer func() {
		clear(e.exemplarTasks)
		e.exemplarTasks = e.exemplarTasks[:0]
	}()
	for _, task := range e.exemplarTasks {
		collectExemplarsAfter[N](&hDPts[task.idx].Exemplars, prevStart, task.res.Collect)
	}

	h.DataPoints = hDPts[:i]
	*dest = h
	return i
}

func (e *boundDeltaExpoHistogram[N]) collectCold(
	readIdx coldIdx,
	t time.Time,
	existing []metricdata.ExponentialHistogramDataPoint[N],
) ([]metricdata.ExponentialHistogramDataPoint[N], int, time.Time) {
	e.vals.pinMux.Lock()
	defer e.vals.pinMux.Unlock()

	cold := &e.vals.hotColdValMap[readIdx]
	cold.lenMux.Lock()
	defer cold.lenMux.Unlock()

	n := cold.len
	hDPts := reset(existing, n, n)

	prevStart := e.start
	var i int
	cold.Range(func(key, value any) bool {
		ent := value.(*boundEntry[expoHistogramDataPoint[N]])
		if ent.measured.Load() {
			ent.val.uploadTo(&hDPts[i], prevStart, t)
			if !ent.val.dropExemplars {
				e.exemplarTasks = append(e.exemplarTasks, deltaExpoExemplarTask[N]{
					idx: i,
					res: ent.val.res,
				})
			} else {
				clear(hDPts[i].Exemplars)
				hDPts[i].Exemplars = hDPts[i].Exemplars[:0]
			}
			i++
			if ent.bound {
				ent.val.reset(t, e.maxScale)
				ent.measured.Store(false)
			}
		}
		if !ent.bound {
			cold.Delete(key)
			cold.len--
		}
		return true
	})
	e.vals.finishDrainLocked(cold)

	e.start = t
	return hDPts, i, prevStart
}

func newBoundCumulativeExpoHistogram[N int64 | float64](
	cfg expoHistogramConfig,
	limit int,
	r func(attribute.Set) FilteredExemplarReservoir[N],
) (fltrMeasure[N], func(*metricdata.Aggregation) int, fltrBind[N]) {
	// For maxSize <= 2, use boundLockedCumulativeExpoHistogram to avoid scale
	// underflow issues during merge while reserving
	// boundDoubleBufferedCumulativeExpoHistogram for high-performance concurrent
	// aggregation at larger max sizes.
	if cfg.maxSize <= 2 {
		h := &boundLockedCumulativeExpoHistogram[N]{
			expoHistogramConfig: cfg,
			newRes:              r,
			values: boundLimitedSyncMap[boundLockedCumulativeExpoPoint[N]]{
				limitedSyncMap: limitedSyncMap[*boundEntry[boundLockedCumulativeExpoPoint[N]]]{aggLimit: limit},
			},
			start: now(),
		}
		return h.measure, h.collect, h.bind
	}

	h := &boundDoubleBufferedCumulativeExpoHistogram[N]{
		expoHistogramConfig: cfg,
		newRes:              r,
		values: boundLimitedSyncMap[boundCumulativeExpoPoint[N]]{
			limitedSyncMap: limitedSyncMap[*boundEntry[boundCumulativeExpoPoint[N]]]{aggLimit: limit},
		},
		start: now(),
	}
	return h.measure, h.collect, h.bind
}

// boundCumulativeExpoPoint is the bound-aware double-buffered implementation of
// a single cumulative exponential histogram series.
type boundCumulativeExpoPoint[N int64 | float64] struct {
	wg         hotColdWaitGroup
	points     [2]expoHistogramDataPoint[N]
	cumulative expoHistogramDataPoint[N]
	maxScale   int32
	once       sync.Once
}

func markCumulativeExpoMeasured[N int64 | float64](ent *boundEntry[boundCumulativeExpoPoint[N]]) {
	ent.val.once.Do(func() {
		ent.val.cumulative.startTime = now()
		ent.measured.Store(true)
	})
}

func (cp *boundCumulativeExpoPoint[N]) collect(
	dp *metricdata.ExponentialHistogramDataPoint[N],
	t, startTime time.Time,
) {
	// swapHotAndWait ensures all active writes to coldIdx complete before merge
	// reads and mutates delta without needing delta.mu.
	coldIdx := cp.wg.swapHotAndWait()
	delta := &cp.points[coldIdx]

	cp.cumulative.merge(delta)
	delta.reset(t, cp.maxScale)

	cp.cumulative.uploadTo(dp, startTime, t)

	if !cp.cumulative.dropExemplars {
		collectExemplars(&dp.Exemplars, cp.cumulative.res.Collect)
	} else {
		clear(dp.Exemplars)
		dp.Exemplars = dp.Exemplars[:0]
	}
}

type boundDoubleBufferedCumulativeExpoHistogram[N int64 | float64] struct {
	expoHistogramConfig

	newRes func(attribute.Set) FilteredExemplarReservoir[N]
	values boundLimitedSyncMap[boundCumulativeExpoPoint[N]]
	start  time.Time
}

func (e *boundDoubleBufferedCumulativeExpoHistogram[N]) initValue(
	cp *boundCumulativeExpoPoint[N],
	attr attribute.Set,
) {
	// Initialize cumulative first so a panicking ReservoirFunc leaves no partial
	// state behind before boundLimitedSyncMap publishes the entry.
	initExpoHistogramDataPoint(&cp.cumulative, attr, e.expoHistogramConfig, e.newRes)
	initExpoHistogramDataPoint(&cp.points[0], attr, e.expoHistogramConfig, nil)
	initExpoHistogramDataPoint(&cp.points[1], attr, e.expoHistogramConfig, nil)
	cp.maxScale = e.maxScale
}

func recordBoundCumulativeExpoPoint[N int64 | float64](
	ctx context.Context,
	ent *boundEntry[boundCumulativeExpoPoint[N]],
	val N,
	lazy lazyFilteredAttributes,
) {
	hotIdx := ent.val.wg.start()
	defer ent.val.wg.done(hotIdx)
	ent.val.points[hotIdx].record(val)
	if !ent.measured.Load() {
		markCumulativeExpoMeasured(ent)
	}
	if !ent.val.cumulative.dropExemplars {
		ent.val.cumulative.res.Offer(ctx, val, lazy)
	}
}

func (e *boundDoubleBufferedCumulativeExpoHistogram[N]) measure(
	ctx context.Context,
	value N,
	lazy lazyFilteredAttributes,
) {
	// Ignore NaN and infinity.
	if isInvalidExpoMeasurement(value) {
		return
	}

	ent := e.values.LoadOrStoreAttr(lazy, e.initValue)
	recordBoundCumulativeExpoPoint(ctx, ent, value, lazy)
}

func (e *boundDoubleBufferedCumulativeExpoHistogram[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	ent := e.values.pin(lazy, e.initValue)
	if ent.val.cumulative.dropExemplars && e.maxScale >= expoMinScale && e.maxScale <= expoMaxScale {
		return func(_ context.Context, val N) {
			if isInvalidExpoMeasurement(val) {
				return
			}
			hotIdx := ent.val.wg.start()
			ent.val.points[hotIdx].record(val)
			if !ent.measured.Load() {
				markCumulativeExpoMeasured(ent)
			}
			// Direct done call: maxSize > 2, expoMinScale <= maxScale <= expoMaxScale,
			// and dropExemplars do not invoke external code or panic, avoiding
			// defer overhead on this hot path.
			ent.val.wg.done(hotIdx)
		}
	}
	return func(ctx context.Context, val N) {
		if isInvalidExpoMeasurement(val) {
			return
		}
		recordBoundCumulativeExpoPoint(ctx, ent, val, lazy)
	}
}

func (e *boundDoubleBufferedCumulativeExpoHistogram[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	t := now()

	// If *dest is not a metricdata.ExponentialHistogram, memory reuse is missed.
	// In that case, use the zero-value h and hope for better alignment next cycle.
	h, _ := (*dest).(metricdata.ExponentialHistogram[N])
	h.Temporality = metricdata.CumulativeTemporality

	n := e.values.Len()
	hDPts := reset(h.DataPoints, n, n)

	perSeriesStartTimeEnabled := x.PerSeriesStartTimestamps.Enabled()

	var i int
	e.values.Range(func(_, value any) bool {
		ent := value.(*boundEntry[boundCumulativeExpoPoint[N]])
		if !ent.measured.Load() {
			return true
		}

		startTime := e.start
		if perSeriesStartTimeEnabled {
			startTime = ent.val.cumulative.startTime
			if !startTime.Before(t) {
				// Defer series whose first measurement occurred at or after t
				// so cumulative points never emit StartTime >= Time.
				return true
			}
		}

		if i >= len(hDPts) {
			hDPts = append(hDPts, metricdata.ExponentialHistogramDataPoint[N]{})
		}
		dp := &hDPts[i]

		ent.val.collect(dp, t, startTime)
		i++
		return true
	})

	h.DataPoints = hDPts[:i]
	*dest = h
	return i
}

type boundLockedCumulativeExpoPoint[N int64 | float64] struct {
	expoHistogramDataPoint[N]
	once sync.Once
}

func markLockedCumulativeExpoMeasured[N int64 | float64](ent *boundEntry[boundLockedCumulativeExpoPoint[N]]) {
	ent.val.once.Do(func() {
		ent.val.startTime = now()
		ent.measured.Store(true)
	})
}

// boundLockedCumulativeExpoHistogram summarizes measurements as a cumulative
// exponential histogram using a locked data point per series. This is used when
// maxSize <= 2 to avoid scale underflow issues during merge.
type boundLockedCumulativeExpoHistogram[N int64 | float64] struct {
	expoHistogramConfig

	newRes func(attribute.Set) FilteredExemplarReservoir[N]
	values boundLimitedSyncMap[boundLockedCumulativeExpoPoint[N]]
	start  time.Time
}

func (e *boundLockedCumulativeExpoHistogram[N]) initValue(
	p *boundLockedCumulativeExpoPoint[N],
	attr attribute.Set,
) {
	initExpoHistogramDataPoint(&p.expoHistogramDataPoint, attr, e.expoHistogramConfig, e.newRes)
}

func (e *boundLockedCumulativeExpoHistogram[N]) measure(
	ctx context.Context,
	value N,
	lazy lazyFilteredAttributes,
) {
	// Ignore NaN and infinity.
	if isInvalidExpoMeasurement(value) {
		return
	}

	ent := e.values.LoadOrStoreAttr(lazy, e.initValue)
	ent.val.record(value)
	if !ent.measured.Load() {
		markLockedCumulativeExpoMeasured(ent)
	}
	if !ent.val.dropExemplars {
		ent.val.res.Offer(ctx, value, lazy)
	}
}

func (e *boundLockedCumulativeExpoHistogram[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	ent := e.values.pin(lazy, e.initValue)
	if ent.val.dropExemplars {
		return func(_ context.Context, val N) {
			if isInvalidExpoMeasurement(val) {
				return
			}
			ent.val.record(val)
			if !ent.measured.Load() {
				markLockedCumulativeExpoMeasured(ent)
			}
		}
	}
	return func(ctx context.Context, val N) {
		if isInvalidExpoMeasurement(val) {
			return
		}
		ent.val.record(val)
		if !ent.measured.Load() {
			markLockedCumulativeExpoMeasured(ent)
		}
		ent.val.res.Offer(ctx, val, lazy)
	}
}

func (e *boundLockedCumulativeExpoHistogram[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	t := now()

	// If *dest is not a metricdata.ExponentialHistogram, memory reuse is missed.
	// In that case, use the zero-value h and hope for better alignment next cycle.
	h, _ := (*dest).(metricdata.ExponentialHistogram[N])
	h.Temporality = metricdata.CumulativeTemporality

	n := e.values.Len()
	hDPts := reset(h.DataPoints, n, n)

	perSeriesStartTimeEnabled := x.PerSeriesStartTimestamps.Enabled()

	var i int
	e.values.Range(func(_, value any) bool {
		ent := value.(*boundEntry[boundLockedCumulativeExpoPoint[N]])
		if !ent.measured.Load() {
			return true
		}

		startTime := e.start
		if perSeriesStartTimeEnabled {
			startTime = ent.val.startTime
			if !startTime.Before(t) {
				// Defer series whose first measurement occurred at or after t
				// so cumulative points never emit StartTime >= Time.
				return true
			}
		}

		if i >= len(hDPts) {
			hDPts = append(hDPts, metricdata.ExponentialHistogramDataPoint[N]{})
		}
		dp := &hDPts[i]

		ent.val.uploadTo(dp, startTime, t)

		if !ent.val.dropExemplars {
			collectExemplars(&dp.Exemplars, ent.val.res.Collect)
		} else {
			clear(dp.Exemplars)
			dp.Exemplars = dp.Exemplars[:0]
		}

		i++
		return true
	})

	h.DataPoints = hDPts[:i]
	*dest = h
	return i
}

// BoundExponentialBucketHistogram returns an exponential bucket histogram
// aggregation with bound-instrument support.
func (b Builder[N]) BoundExponentialBucketHistogram(
	maxSize, maxScale int32,
	noMinMax, noSum bool,
) BoundExponentialBucketHistogram[N] {
	cfg := expoHistogramConfig{
		maxSize:  int(maxSize),
		maxScale: maxScale,
		noMinMax: noMinMax,
		noSum:    noSum,
	}
	switch b.Temporality {
	case metricdata.DeltaTemporality:
		h := newBoundDeltaExpoHistogram[N](cfg, b.AggregationLimit, b.resFunc())
		return BoundExponentialBucketHistogram[N]{
			Measure:            b.filter(h.measure),
			ComputeAggregation: h.collect,
			Bind:               b.bind(h.bind),
		}
	default:
		measure, collect, bind := newBoundCumulativeExpoHistogram[N](
			cfg,
			b.AggregationLimit,
			b.resFunc(),
		)
		return BoundExponentialBucketHistogram[N]{
			Measure:            b.filter(measure),
			ComputeAggregation: collect,
			Bind:               b.bind(bind),
		}
	}
}
