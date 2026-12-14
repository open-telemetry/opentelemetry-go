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
	boundEntryBoundMask   uint32 = 1 << 31
	boundEntryPendingMask uint32 = 1 << 30
	boundEntryCycleMask   uint32 = boundEntryPendingMask - 1
)

// boundEntry holds a series value stored in [boundLimitedSyncMap] and tracks
// whether it is bound (survives Clear), whether it has recorded at least one
// measurement in the current collection cycle, and the cycle in which an
// unbound entry was last active (for lazy reuse across delta cycles).
type boundEntry[V any] struct {
	val      V
	measured atomic.Bool
	// state packs boundEntryBoundMask, boundEntryPendingMask (set when a new
	// non-overflow entry is pinned into a draining cold buffer so in-flight
	// Measure calls still enforce the draining cycle's AggregationLimit), and,
	// for unbound entries, the 30-bit cycle counter in which the entry was last
	// active. Packing into one uint32 keeps boundEntry metadata at 8 bytes.
	state atomic.Uint32
}

func (e *boundEntry[V]) isBound() bool {
	return e.state.Load()&boundEntryBoundMask != 0
}

func (e *boundEntry[V]) isPendingBound() bool {
	return e.state.Load()&boundEntryPendingMask != 0
}

func (e *boundEntry[V]) isFullyBound() bool {
	return e.state.Load() == boundEntryBoundMask
}

func (e *boundEntry[V]) isActive(currentCycle uint32) bool {
	s := e.state.Load()
	return s == boundEntryBoundMask || s == currentCycle
}

func (e *boundEntry[V]) setBound() {
	e.state.Store(boundEntryBoundMask)
}

func (e *boundEntry[V]) setPendingBound() {
	e.state.Store(boundEntryBoundMask | boundEntryPendingMask)
}

func (e *boundEntry[V]) setCycle(cycle uint32) {
	e.state.Store(cycle & boundEntryCycleMask)
}

// boundLimitedSyncMap extends [limitedSyncMap] so bound series remain resident
// in the underlying [sync.Map] across [boundLimitedSyncMap.Clear] while unbound
// series are deleted or lazily reused across cycles.
type boundLimitedSyncMap[V any] struct {
	limitedSyncMap[*boundEntry[V]]
	cycle            atomic.Uint32
	draining         atomic.Bool
	boundOverflow    bool
	hasOverflowEntry bool
}

func (m *boundLimitedSyncMap[V]) currentCycle() uint32 {
	return m.cycle.Load() & boundEntryCycleMask
}

func (m *boundLimitedSyncMap[V]) advanceCycle() uint32 {
	prev := m.currentCycle()
	m.cycle.Add(1)
	return prev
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
	currentCycle := m.currentCycle()
	distinct := lazy.Distinct()
	if actual, loaded := m.Load(distinct); loaded {
		e := actual.(*boundEntry[V])
		if e.isActive(currentCycle) {
			return e
		}
	}
	if m.aggLimit > 0 && m.overflow.Load() {
		if actual, loaded := m.Load(overflowSet.Equivalent()); loaded {
			e := actual.(*boundEntry[V])
			if e.isActive(currentCycle) {
				return e
			}
		}
	}

	m.lenMux.Lock()
	defer m.lenMux.Unlock()

	currentCycle = m.currentCycle()
	actual, loaded := m.Load(distinct)
	if loaded {
		e := actual.(*boundEntry[V])
		if e.isActive(currentCycle) {
			return e
		}
	}

	overflow := m.atLimitLocked()
	if overflow {
		distinct = overflowSet.Equivalent()
		actual, loaded = m.Load(distinct)
		if loaded {
			e := actual.(*boundEntry[V])
			if e.isActive(currentCycle) {
				m.overflow.Store(true)
				return e
			}
			// Reuse stale unbound overflow entry, or activate a literal
			// overflowSet entry pinned while this buffer was draining.
			if e.isPendingBound() {
				e.setBound()
			} else {
				e.setCycle(currentCycle)
			}
			m.len++
			m.hasOverflowEntry = true
			m.overflow.Store(true)
			return e
		}
		e := &boundEntry[V]{}
		e.setCycle(currentCycle)
		initValue(&e.val, overflowSet)
		m.Store(distinct, e)
		m.len++
		m.hasOverflowEntry = true
		m.overflow.Store(true)
		return e
	}

	if loaded {
		// Reuse stale unbound concrete entry, or activate a concrete entry
		// pinned while this buffer was draining (slot is available).
		e := actual.(*boundEntry[V])
		if e.isPendingBound() {
			e.setBound()
		} else {
			e.setCycle(currentCycle)
		}
		m.len++
		return e
	}

	e := &boundEntry[V]{}
	e.setCycle(currentCycle)
	initValue(&e.val, lazy.Set())
	m.Store(distinct, e)
	m.len++
	return e
}

type pinPlan[V any] struct {
	existing        *boundEntry[V]
	d               attribute.Distinct
	attrs           attribute.Set
	overflow        bool
	setOverflowFlag bool
	incrementLen    bool
	setHasOverflow  bool
}

func (m *boundLimitedSyncMap[V]) preparePinLocked(lazy lazyFilteredAttributes) pinPlan[V] {
	currentCycle := m.currentCycle()
	d := lazy.Distinct()
	var stale *boundEntry[V]
	if actual, loaded := m.Load(d); loaded {
		e := actual.(*boundEntry[V])
		if e.isActive(currentCycle) {
			overflow := m.hasOverflowEntry && d == overflowSet.Equivalent()
			attrs := overflowSet
			if !overflow {
				attrs = lazy.Set()
			}
			return pinPlan[V]{
				existing: e,
				d:        d,
				attrs:    attrs,
				overflow: overflow,
			}
		}
		stale = e
	}
	if m.atLimitLocked() {
		d = overflowSet.Equivalent()
		if actual, loaded := m.Load(d); loaded {
			e := actual.(*boundEntry[V])
			if e.isActive(currentCycle) {
				return pinPlan[V]{
					existing:        e,
					d:               d,
					attrs:           overflowSet,
					overflow:        m.boundOverflow || !e.isBound(),
					setOverflowFlag: true,
				}
			}
			return pinPlan[V]{
				existing:        e,
				d:               d,
				attrs:           overflowSet,
				overflow:        true,
				setOverflowFlag: true,
				incrementLen:    true,
				setHasOverflow:  true,
			}
		}
		return pinPlan[V]{
			d:        d,
			attrs:    overflowSet,
			overflow: true,
		}
	}
	if stale != nil {
		return pinPlan[V]{
			existing:     stale,
			d:            d,
			attrs:        lazy.Set(),
			incrementLen: true,
		}
	}
	return pinPlan[V]{
		d:     d,
		attrs: lazy.Set(),
	}
}

func (m *boundLimitedSyncMap[V]) commitPinLocked(plan pinPlan[V], e *boundEntry[V]) {
	if plan.existing != nil {
		if !e.isBound() {
			e.setBound()
			if plan.overflow {
				m.boundOverflow = true
			}
		}
		if plan.incrementLen {
			m.len++
		}
		if plan.setHasOverflow {
			m.hasOverflowEntry = true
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

func (m *boundLimitedSyncMap[V]) loadFullyBoundConcrete(
	d attribute.Distinct,
) (*boundEntry[V], bool) {
	if d == overflowSet.Equivalent() {
		return nil, false
	}
	if actual, loaded := m.Load(d); loaded {
		e := actual.(*boundEntry[V])
		if e.isFullyBound() {
			return e, true
		}
	}
	return nil, false
}

func (m *boundLimitedSyncMap[V]) pin(
	lazy lazyFilteredAttributes,
	initValue func(*V, attribute.Set),
) *boundEntry[V] {
	// Lock-free fast path for already fully bound concrete entries. Keeps
	// overflow entries on the locked path and avoids deadlocking when a
	// ReservoirFunc re-entrantly binds an already-bound concrete series.
	if e, ok := m.loadFullyBoundConcrete(lazy.Distinct()); ok {
		return e
	}

	m.lenMux.Lock()
	defer m.lenMux.Unlock()
	plan := m.preparePinLocked(lazy)
	e := plan.existing
	if e == nil {
		e = &boundEntry[V]{}
		e.setBound()
		initValue(&e.val, plan.attrs)
	}
	m.commitPinLocked(plan, e)
	return e
}

func (m *boundLimitedSyncMap[V]) Clear() {
	m.lenMux.Lock()
	defer m.lenMux.Unlock()
	currentCycle := m.currentCycle()
	m.Range(func(key, value any) bool {
		e := value.(*boundEntry[V])
		if e.isPendingBound() {
			e.setBound()
			m.len++
			return true
		}
		if e.isBound() {
			if e.measured.Load() {
				e.measured.Store(false)
			}
		} else {
			if e.state.Load() == currentCycle {
				m.len--
			}
			m.Delete(key)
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
	// promoteActiveCold lets pin() promote an active uncollected unbound entry
	// in the cold buffer in-place rather than overwriting it when pin() runs
	// concurrently with the post-flip drain wait before cold.lenMux is acquired.
	// Callers enabling this must collect cold entries under cold.lenMux by
	// resetting promoted entries' val and measured flags, activating any
	// pending-bound entries, and advancing cold.cycle (instead of calling Clear,
	// which does not reset val).
	promoteActiveCold bool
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
	// Lock-free fast path when both buffers already hold a fully bound
	// concrete entry. Keeps pending-bound and overflow entries on the locked
	// path and avoids deadlocking when a ReservoirFunc re-entrantly binds an
	// already-bound concrete series.
	d := lazy.Distinct()
	if e0, ok := m.hotColdValMap[0].loadFullyBoundConcrete(d); ok {
		if e1, ok := m.hotColdValMap[1].loadFullyBoundConcrete(d); ok {
			return [2]*boundEntry[V]{e0, e1}
		}
	}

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
	coldWasActive := false
	coldActual, coldLoaded := cold.Load(planHot.d)
	if coldLoaded {
		e := coldActual.(*boundEntry[V])
		if e.isBound() {
			eColdExisting = e
			coldWasActive = true
		} else if e.state.Load() == cold.currentCycle() {
			coldWasActive = true
			if m.promoteActiveCold {
				eColdExisting = e
			}
		}
	}

	// Phase 1: run initValue (external ReservoirFunc) before mutating either
	// buffer, preserving hot-then-cold call order. If either call panics,
	// both maps remain untouched.
	eHot := planHot.existing
	if eHot == nil {
		eHot = &boundEntry[V]{}
		eHot.setBound()
		initValue(&eHot.val, planHot.attrs)
	}
	eCold := eColdExisting
	coldPending := false
	if eCold == nil {
		eCold = &boundEntry[V]{}
		if !planHot.overflow && cold.draining.Load() {
			eCold.setPendingBound()
			coldPending = true
		} else {
			eCold.setBound()
		}
		initValue(&eCold.val, planHot.attrs)
	}

	// Phase 2: commit both buffers atomically (no panicking operations).
	hot.commitPinLocked(planHot, eHot)
	if eColdExisting == nil {
		cold.Store(planHot.d, eCold)
		if !coldWasActive && !coldPending {
			cold.len++
		}
	} else if !eColdExisting.isBound() {
		eColdExisting.setBound()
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
// Measurements recorded via Measure (unbound) and Bind (bound) for the same
// attribute set are aggregated into a single data point on collection and count
// as a single series toward the configured AggregationLimit.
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
	if !e.measured.Load() {
		e.measured.Store(true)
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
			if !e.measured.Load() {
				e.measured.Store(true)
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
		if !e.measured.Load() {
			e.measured.Store(true)
		}
		if !e.val.dropExemplars {
			e.val.res.Offer(ctx, val, lazy)
		}
	}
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

	n := cold.len
	dPts := reset(sData.DataPoints, n, n)

	var i int
	cold.Range(func(key, value any) bool {
		e := value.(*boundEntry[sumValue[N]])
		if e.measured.Load() {
			collectExemplarsAfter[N](&dPts[i].Exemplars, s.start, e.val.res.Collect)
			dPts[i].Attributes = e.val.attrs
			dPts[i].StartTime = s.start
			dPts[i].Time = t
			dPts[i].Value = e.val.n.load()
			i++
			if e.isBound() {
				e.val.n.reset()
				e.measured.Store(false)
			}
		}
		if !e.isBound() {
			cold.Delete(key)
			cold.len--
		}
		return true
	})
	cold.hasOverflowEntry = cold.boundOverflow
	cold.overflow.Store(cold.boundOverflow && cold.atLimitLocked())

	s.start = t

	sData.DataPoints = dPts[:i]
	*dest = sData

	return i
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
		e.measured.Store(true)
	})
}

func (s *boundCumulativeSum[N]) measure(ctx context.Context, value N, lazy lazyFilteredAttributes) {
	e := s.values.LoadOrStoreAttr(lazy, s.initValue)
	e.val.n.add(value)
	if !e.measured.Load() {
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
			if !e.measured.Load() {
				markCumulativeMeasured(e)
			}
		}
	}
	return func(ctx context.Context, val N) {
		e.val.n.add(val)
		if !e.measured.Load() {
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

	dPts := reset(sData.DataPoints, 0, s.values.Len())

	perSeriesStartTimeEnabled := x.PerSeriesStartTimestamps.Enabled()

	var i int
	s.values.Range(func(_, value any) bool {
		e := value.(*boundEntry[boundCumulativeSumValue[N]])
		if !e.measured.Load() {
			return true
		}

		startTime := s.start
		if perSeriesStartTimeEnabled {
			startTime = e.val.startTime
		}
		newPt := metricdata.DataPoint[N]{
			Attributes: e.val.attrs,
			StartTime:  startTime,
			Time:       t,
			Value:      e.val.n.load(),
		}
		collectExemplars(&newPt.Exemplars, e.val.res.Collect)
		dPts = append(dPts, newPt)
		i++
		return true
	})

	sData.DataPoints = dPts
	*dest = sData

	return i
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
