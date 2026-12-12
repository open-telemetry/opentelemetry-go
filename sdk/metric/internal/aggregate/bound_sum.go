// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/internal/x"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

const (
	boundEntryMeasured uint32 = 1 << iota
	boundEntryActive
)

// boundEntry holds a series value stored in [boundLimitedSyncMap] and tracks
// whether it is bound (survives Clear), whether it is currently active in the
// cardinality budget (always true for bound entries; false for cached inactive
// unbound entries kept for one cycle of reuse), and whether it has recorded at
// least one measurement in the current collection cycle.
type boundEntry[V any] struct {
	val   V
	state atomic.Uint32
	bound bool
}

func (e *boundEntry[V]) isMeasured() bool {
	return e.state.Load()&boundEntryMeasured != 0
}

func (e *boundEntry[V]) markMeasured() {
	e.state.Or(boundEntryMeasured)
}

func (e *boundEntry[V]) clearMeasured() {
	e.state.And(^boundEntryMeasured)
}

func (e *boundEntry[V]) isActive() bool {
	return e.state.Load()&boundEntryActive != 0
}

func (e *boundEntry[V]) setActive() {
	e.state.Or(boundEntryActive)
}

func (e *boundEntry[V]) deactivate() {
	e.state.And(^boundEntryActive)
}

// boundLimitedSyncMap extends [limitedSyncMap] so bound series remain resident
// in the underlying [sync.Map] across [boundLimitedSyncMap.Clear] while unbound
// series are kept inactive for one cycle of reuse before eviction.
type boundLimitedSyncMap[V any] struct {
	limitedSyncMap[*boundEntry[V]]
	boundOverflow    bool
	hasOverflowEntry bool
}

func (m *boundLimitedSyncMap[V]) atLimitLocked() bool {
	if m.aggLimit <= 0 {
		return false
	}
	concrete := m.len
	if m.hasOverflowEntry {
		concrete--
	}
	return concrete >= m.aggLimit-1
}

func (m *boundLimitedSyncMap[V]) LoadOrStoreAttr(
	lazy lazyFilteredAttributes,
	initValue func(*V, attribute.Set),
) *boundEntry[V] {
	distinct := lazy.Distinct()
	if actual, loaded := m.Load(distinct); loaded {
		e := actual.(*boundEntry[V])
		if e.isActive() {
			return e
		}
	}
	if m.aggLimit > 0 && m.overflow.Load() {
		if actual, loaded := m.Load(overflowSet.Equivalent()); loaded {
			e := actual.(*boundEntry[V])
			if e.isActive() {
				return e
			}
		}
	}

	m.lenMux.Lock()
	defer m.lenMux.Unlock()

	var stale *boundEntry[V]
	if actual, loaded := m.Load(distinct); loaded {
		e := actual.(*boundEntry[V])
		if e.isActive() {
			return e
		}
		stale = e
	}

	overflow := m.atLimitLocked()
	if !overflow && stale != nil {
		stale.setActive()
		m.len++
		return stale
	}

	var fltrAttr attribute.Set
	if overflow {
		fltrAttr = overflowSet
		distinct = overflowSet.Equivalent()
		if actual, loaded := m.Load(distinct); loaded {
			e := actual.(*boundEntry[V])
			if !e.isActive() {
				e.setActive()
				m.len++
				m.hasOverflowEntry = true
			}
			m.overflow.Store(true)
			return e
		}
	} else {
		fltrAttr = lazy.Set()
	}

	e := &boundEntry[V]{}
	e.setActive()
	initValue(&e.val, fltrAttr)
	m.Store(distinct, e)
	m.len++
	if overflow {
		m.hasOverflowEntry = true
		m.overflow.Store(true)
	}
	return e
}

type pinPlan[V any] struct {
	existing        *boundEntry[V]
	wasActive       bool
	d               attribute.Distinct
	attrs           attribute.Set
	overflow        bool
	setOverflowFlag bool
}

func (m *boundLimitedSyncMap[V]) preparePinLocked(lazy lazyFilteredAttributes) pinPlan[V] {
	d := lazy.Distinct()
	if actual, loaded := m.Load(d); loaded {
		e := actual.(*boundEntry[V])
		active := e.isActive()
		if active || !m.atLimitLocked() {
			overflow := active && m.hasOverflowEntry && d == overflowSet.Equivalent()
			attrs := overflowSet
			if !overflow {
				attrs = lazy.Set()
			}
			return pinPlan[V]{
				existing:  e,
				wasActive: active,
				d:         d,
				attrs:     attrs,
				overflow:  overflow,
			}
		}
	}
	if m.atLimitLocked() {
		d = overflowSet.Equivalent()
		if actual, loaded := m.Load(d); loaded {
			e := actual.(*boundEntry[V])
			return pinPlan[V]{
				existing:        e,
				wasActive:       e.isActive(),
				d:               d,
				attrs:           overflowSet,
				overflow:        m.boundOverflow || !e.bound,
				setOverflowFlag: true,
			}
		}
		return pinPlan[V]{
			d:        d,
			attrs:    overflowSet,
			overflow: true,
		}
	}
	return pinPlan[V]{
		d:     d,
		attrs: lazy.Set(),
	}
}

func (m *boundLimitedSyncMap[V]) commitPinLocked(plan pinPlan[V], e *boundEntry[V]) {
	if plan.existing != nil {
		if !plan.wasActive {
			e.setActive()
			m.len++
			if plan.overflow {
				m.hasOverflowEntry = true
			}
		}
		if !e.bound {
			e.bound = true
			if plan.overflow {
				m.boundOverflow = true
			}
		}
		if plan.setOverflowFlag {
			m.overflow.Store(true)
		}
		return
	}
	m.Store(plan.d, e)
	m.len++
	if plan.overflow {
		m.boundOverflow = true
		m.hasOverflowEntry = true
		m.overflow.Store(m.atLimitLocked())
	}
}

func (m *boundLimitedSyncMap[V]) pin(
	lazy lazyFilteredAttributes,
	initValue func(*V, attribute.Set),
) *boundEntry[V] {
	m.lenMux.Lock()
	defer m.lenMux.Unlock()
	plan := m.preparePinLocked(lazy)
	e := plan.existing
	if e == nil {
		e = &boundEntry[V]{bound: true}
		e.setActive()
		initValue(&e.val, plan.attrs)
	}
	m.commitPinLocked(plan, e)
	return e
}

// deactivateOrDeleteUnboundLocked transitions an unbound entry during cold
// buffer collection: active entries become inactive for one cycle of reuse
// without counting toward the cardinality limit, while entries already inactive
// for a full cycle are evicted.
func (m *boundLimitedSyncMap[V]) deactivateOrDeleteUnboundLocked(key any, e *boundEntry[V]) {
	if e.isActive() {
		e.deactivate()
		m.len--
		return
	}
	m.Delete(key)
}

func (m *boundLimitedSyncMap[V]) Clear() {
	m.lenMux.Lock()
	defer m.lenMux.Unlock()
	m.Range(func(key, value any) bool {
		e := value.(*boundEntry[V])
		if e.isMeasured() {
			e.clearMeasured()
		}
		if !e.bound {
			m.deactivateOrDeleteUnboundLocked(key, e)
		}
		return true
	})
	m.hasOverflowEntry = m.boundOverflow
	m.overflow.Store(m.boundOverflow && m.atLimitLocked())
}

// boundHotColdMap manages two [boundLimitedSyncMap] instances for delta
// aggregations with bound instrument handles.
type boundHotColdMap[V any] struct {
	hotColdWaitGroup
	pinMux        sync.Mutex
	hotColdValMap [2]boundLimitedSyncMap[V]
}

func (m *boundHotColdMap[V]) init(limit int) {
	m.hotColdValMap[0].aggLimit = limit
	m.hotColdValMap[1].aggLimit = limit
}

func (m *boundHotColdMap[V]) hot(i hotIdx) *boundLimitedSyncMap[V] {
	return &m.hotColdValMap[i]
}

func (m *boundHotColdMap[V]) Clear(readIdx coldIdx) {
	m.hotColdValMap[readIdx].Clear()
}

func (m *boundHotColdMap[V]) pin(
	lazy lazyFilteredAttributes,
	initValue func(*V, attribute.Set),
) [2]*boundEntry[V] {
	m.pinMux.Lock()
	defer m.pinMux.Unlock()

	h := m.start()
	defer m.done(h)

	// Lock both buffers in canonical index order (0 then 1) so no partial
	// state is published if initValue (ReservoirFunc) panics on either buffer.
	// Deadlock-free because pinMux serializes pin(), and all other callers
	// hold at most one buffer's lenMux.
	m.hotColdValMap[0].lenMux.Lock()
	defer m.hotColdValMap[0].lenMux.Unlock()
	m.hotColdValMap[1].lenMux.Lock()
	defer m.hotColdValMap[1].lenMux.Unlock()

	hot := &m.hotColdValMap[h]
	cold := &m.hotColdValMap[1-h]

	planHot := hot.preparePinLocked(lazy)
	var eColdExisting *boundEntry[V]
	var coldWasActive bool
	coldActual, coldLoaded := cold.Load(planHot.d)
	if coldLoaded {
		e := coldActual.(*boundEntry[V])
		coldWasActive = e.isActive()
		if e.bound {
			eColdExisting = e
		}
	}

	// Phase 1: run initValue (external ReservoirFunc) before mutating either
	// buffer, preserving hot-then-cold call order. If either call panics,
	// both maps remain untouched.
	eHot := planHot.existing
	if eHot == nil {
		eHot = &boundEntry[V]{bound: true}
		eHot.setActive()
		initValue(&eHot.val, planHot.attrs)
	}
	eCold := eColdExisting
	if eCold == nil {
		eCold = &boundEntry[V]{bound: true}
		eCold.setActive()
		initValue(&eCold.val, planHot.attrs)
	}

	// Phase 2: commit both buffers atomically (no panicking operations).
	hot.commitPinLocked(planHot, eHot)
	if eColdExisting == nil {
		cold.Store(planHot.d, eCold)
		if !coldWasActive {
			cold.len++
		}
	}
	if planHot.overflow {
		cold.boundOverflow = true
		cold.hasOverflowEntry = true
		cold.overflow.Store(cold.atLimitLocked())
	}

	var entries [2]*boundEntry[V]
	entries[h] = eHot
	entries[1-h] = eCold
	return entries
}

func initBoundSumValue[N int64 | float64](
	v *sumValue[N],
	attr attribute.Set,
	newRes func(attribute.Set) FilteredExemplarReservoir[N],
) {
	r := newRes(attr)
	_, isDrop := r.(*dropRes[N])
	v.res = r
	v.attrs = attr
	v.dropExemplars = isDrop
}

// BoundSum contains the operations of a bound-aware Sum aggregation.
//
// A bound handle's destination series (concrete or overflow) is fixed at Bind
// time and does not change across collection cycles. Measurements recorded via
// Measure (unbound) and Bind (bound) that resolve to the same series are
// aggregated into a single data point on collection and count as a single
// series toward the configured AggregationLimit.
type BoundSum[N int64 | float64] struct {
	Measure            Measure[N]
	ComputeAggregation ComputeAggregation
	Bind               Binder[N]
}

type boundDeltaSum[N int64 | float64] struct {
	monotonic bool
	start     time.Time

	vals   boundHotColdMap[sumValue[N]]
	newRes func(attribute.Set) FilteredExemplarReservoir[N]
}

func newBoundDeltaSum[N int64 | float64](
	monotonic bool,
	limit int,
	r func(attribute.Set) FilteredExemplarReservoir[N],
) *boundDeltaSum[N] {
	s := &boundDeltaSum[N]{
		monotonic: monotonic,
		start:     now(),
		newRes:    r,
	}
	s.vals.init(limit)
	return s
}

func (s *boundDeltaSum[N]) initValue(v *sumValue[N], attr attribute.Set) {
	initBoundSumValue(v, attr, s.newRes)
}

func (s *boundDeltaSum[N]) measure(ctx context.Context, value N, lazy lazyFilteredAttributes) {
	hotIdx := s.vals.start()
	defer s.vals.done(hotIdx)

	e := s.vals.hot(hotIdx).LoadOrStoreAttr(lazy, s.initValue)
	e.val.n.add(value)
	if !e.isMeasured() {
		e.markMeasured()
	}
	if !e.val.dropExemplars {
		e.val.res.Offer(ctx, value, lazy)
	}
}

func (s *boundDeltaSum[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	entries := s.vals.pin(lazy, s.initValue)
	if entries[0].val.dropExemplars && entries[1].val.dropExemplars {
		return func(_ context.Context, val N) {
			hotIdx := s.vals.start()
			e := entries[hotIdx]
			e.val.n.add(val)
			if !e.isMeasured() {
				e.markMeasured()
			}
			// Direct done call: nothing above invokes external code or can panic,
			// avoiding deferwrap overhead on this hot path.
			s.vals.done(hotIdx)
		}
	}
	return func(ctx context.Context, val N) {
		hotIdx := s.vals.start()
		defer s.vals.done(hotIdx)
		e := entries[hotIdx]
		e.val.n.add(val)
		if !e.isMeasured() {
			e.markMeasured()
		}
		if !e.val.dropExemplars {
			e.val.res.Offer(ctx, val, lazy)
		}
	}
}

func growDataPoints[N int64 | float64](
	dPts []metricdata.DataPoint[N],
) ([]metricdata.DataPoint[N], *metricdata.DataPoint[N]) {
	if len(dPts) < cap(dPts) {
		dPts = dPts[:len(dPts)+1]
	} else {
		dPts = append(dPts, metricdata.DataPoint[N]{})
	}
	return dPts, &dPts[len(dPts)-1]
}

func (s *boundDeltaSum[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	t := now()

	sData, _ := (*dest).(metricdata.Sum[N])
	sData.Temporality = metricdata.DeltaTemporality
	sData.IsMonotonic = s.monotonic

	s.vals.pinMux.Lock()
	defer s.vals.pinMux.Unlock()

	readIdx := s.vals.swapHotAndWait()
	cold := &s.vals.hotColdValMap[readIdx]
	cold.lenMux.Lock()
	defer cold.lenMux.Unlock()

	dPts := sData.DataPoints[:0]

	cold.Range(func(key, value any) bool {
		e := value.(*boundEntry[sumValue[N]])
		if e.isMeasured() {
			var pt *metricdata.DataPoint[N]
			dPts, pt = growDataPoints(dPts)
			collectExemplarsAfter[N](&pt.Exemplars, s.start, e.val.res.Collect)
			pt.Attributes = e.val.attrs
			pt.StartTime = s.start
			pt.Time = t
			pt.Value = e.val.n.load()
			e.val.n.reset()
			e.clearMeasured()
		}
		if !e.bound {
			cold.deactivateOrDeleteUnboundLocked(key, e)
		}
		return true
	})
	cold.hasOverflowEntry = cold.boundOverflow
	cold.overflow.Store(cold.boundOverflow && cold.atLimitLocked())

	s.start = t

	sData.DataPoints = dPts
	*dest = sData

	return len(dPts)
}

type boundCumulativeSumValue[N int64 | float64] struct {
	sumValue[N]
	once sync.Once
}

type boundCumulativeSum[N int64 | float64] struct {
	monotonic bool
	start     time.Time

	values boundLimitedSyncMap[boundCumulativeSumValue[N]]
	newRes func(attribute.Set) FilteredExemplarReservoir[N]
}

func newBoundCumulativeSum[N int64 | float64](
	monotonic bool,
	limit int,
	r func(attribute.Set) FilteredExemplarReservoir[N],
) *boundCumulativeSum[N] {
	return &boundCumulativeSum[N]{
		monotonic: monotonic,
		start:     now(),
		values: boundLimitedSyncMap[boundCumulativeSumValue[N]]{
			limitedSyncMap: limitedSyncMap[*boundEntry[boundCumulativeSumValue[N]]]{aggLimit: limit},
		},
		newRes: r,
	}
}

func (s *boundCumulativeSum[N]) initValue(v *boundCumulativeSumValue[N], attr attribute.Set) {
	initBoundSumValue(&v.sumValue, attr, s.newRes)
}

func markCumulativeMeasured[N int64 | float64](e *boundEntry[boundCumulativeSumValue[N]]) {
	e.val.once.Do(func() {
		e.val.startTime = now()
		e.markMeasured()
	})
}

func (s *boundCumulativeSum[N]) measure(ctx context.Context, value N, lazy lazyFilteredAttributes) {
	e := s.values.LoadOrStoreAttr(lazy, s.initValue)
	e.val.n.add(value)
	if !e.isMeasured() {
		markCumulativeMeasured(e)
	}
	if !e.val.dropExemplars {
		e.val.res.Offer(ctx, value, lazy)
	}
}

func (s *boundCumulativeSum[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	e := s.values.pin(lazy, s.initValue)
	if e.val.dropExemplars {
		return func(_ context.Context, val N) {
			e.val.n.add(val)
			if !e.isMeasured() {
				markCumulativeMeasured(e)
			}
		}
	}
	return func(ctx context.Context, val N) {
		e.val.n.add(val)
		if !e.isMeasured() {
			markCumulativeMeasured(e)
		}
		e.val.res.Offer(ctx, val, lazy)
	}
}

func (s *boundCumulativeSum[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	t := now()

	sData, _ := (*dest).(metricdata.Sum[N])
	sData.Temporality = metricdata.CumulativeTemporality
	sData.IsMonotonic = s.monotonic

	dPts := sData.DataPoints[:0]

	perSeriesStartTimeEnabled := x.PerSeriesStartTimestamps.Enabled()

	s.values.Range(func(_, value any) bool {
		e := value.(*boundEntry[boundCumulativeSumValue[N]])
		if !e.isMeasured() {
			return true
		}

		startTime := s.start
		if perSeriesStartTimeEnabled {
			startTime = e.val.startTime
			if startTime.After(t) {
				return true
			}
		}
		var pt *metricdata.DataPoint[N]
		dPts, pt = growDataPoints(dPts)
		pt.Attributes = e.val.attrs
		pt.StartTime = startTime
		pt.Time = t
		pt.Value = e.val.n.load()
		collectExemplars(&pt.Exemplars, e.val.res.Collect)
		return true
	})

	sData.DataPoints = dPts
	*dest = sData

	return len(dPts)
}

// BoundSum returns a Sum aggregation with bound-instrument support.
func (b Builder[N]) BoundSum(monotonic bool) BoundSum[N] {
	switch b.Temporality {
	case metricdata.DeltaTemporality:
		s := newBoundDeltaSum[N](monotonic, b.AggregationLimit, b.resFunc())
		return BoundSum[N]{
			Measure:            b.filter(s.measure),
			ComputeAggregation: s.collect,
			Bind:               b.bind(s.bind),
		}
	default:
		s := newBoundCumulativeSum[N](monotonic, b.AggregationLimit, b.resFunc())
		return BoundSum[N]{
			Measure:            b.filter(s.measure),
			ComputeAggregation: s.collect,
			Bind:               b.bind(s.bind),
		}
	}
}
