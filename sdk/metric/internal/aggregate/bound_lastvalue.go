// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/internal/x"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func initBoundLastValuePoint[N int64 | float64](
	v *lastValuePoint[N],
	attr attribute.Set,
	newRes func(attribute.Set) FilteredExemplarReservoir[N],
) {
	r := newRes(attr)
	_, isDrop := r.(*dropRes[N])
	v.res = r
	v.attrs = attr
	v.dropExemplars = isDrop
}

// BoundLastValue contains the operations of a bound-aware LastValue aggregation.
//
// A bound handle's destination series (concrete or overflow) is fixed at Bind
// time and does not change across collection cycles. Measurements recorded via
// Measure (unbound) and Bind (bound) that resolve to the same series are
// aggregated into a single data point on collection and count as a single
// series toward the configured AggregationLimit.
type BoundLastValue[N int64 | float64] struct {
	Measure            Measure[N]
	ComputeAggregation ComputeAggregation
	Bind               Binder[N]
}

type boundDeltaLastValue[N int64 | float64] struct {
	start time.Time

	vals   boundHotColdMap[lastValuePoint[N]]
	newRes func(attribute.Set) FilteredExemplarReservoir[N]
}

func newBoundDeltaLastValue[N int64 | float64](
	limit int,
	r func(attribute.Set) FilteredExemplarReservoir[N],
) *boundDeltaLastValue[N] {
	s := &boundDeltaLastValue[N]{
		start:  now(),
		newRes: r,
	}
	s.vals.init(limit)
	return s
}

func (s *boundDeltaLastValue[N]) initValue(v *lastValuePoint[N], attr attribute.Set) {
	initBoundLastValuePoint(v, attr, s.newRes)
}

func (s *boundDeltaLastValue[N]) measure(ctx context.Context, value N, lazy lazyFilteredAttributes) {
	hotIdx := s.vals.start()
	defer s.vals.done(hotIdx)

	e := s.vals.hot(hotIdx).LoadOrStoreAttr(lazy, s.initValue)
	e.val.value.Store(value)
	if !e.measured.Load() {
		e.measured.Store(true)
	}
	if !e.val.dropExemplars {
		e.val.res.Offer(ctx, value, lazy)
	}
}

func (s *boundDeltaLastValue[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	entries := s.vals.pin(lazy, s.initValue)
	if entries[0].val.dropExemplars && entries[1].val.dropExemplars {
		return func(_ context.Context, val N) {
			hotIdx := s.vals.start()
			e := entries[hotIdx]
			e.val.value.Store(val)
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
		e.val.value.Store(val)
		if !e.measured.Load() {
			e.measured.Store(true)
		}
		if !e.val.dropExemplars {
			e.val.res.Offer(ctx, val, lazy)
		}
	}
}

func (s *boundDeltaLastValue[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	t := now()

	gData, _ := (*dest).(metricdata.Gauge[N])

	s.vals.pinMux.Lock()
	defer s.vals.pinMux.Unlock()

	readIdx := s.vals.swapHotAndWait()
	cold := &s.vals.hotColdValMap[readIdx]
	cold.lenMux.Lock()
	defer cold.lenMux.Unlock()

	n := cold.len
	dPts := reset(gData.DataPoints, n, n)

	var i int
	cold.Range(func(key, value any) bool {
		e := value.(*boundEntry[lastValuePoint[N]])
		if e.measured.Load() {
			collectExemplarsAfter[N](&dPts[i].Exemplars, s.start, e.val.res.Collect)
			dPts[i].Attributes = e.val.attrs
			dPts[i].StartTime = s.start
			dPts[i].Time = t
			dPts[i].Value = e.val.value.Load()
			i++
			if e.bound {
				e.val.value.Store(0)
				e.measured.Store(false)
			}
		}
		if !e.bound {
			cold.Delete(key)
			cold.len--
		}
		return true
	})
	cold.hasOverflowEntry = cold.boundOverflow
	cold.overflow.Store(cold.boundOverflow && cold.atLimitLocked())

	s.start = t

	gData.DataPoints = dPts[:i]
	*dest = gData

	return i
}

type boundCumulativeLastValuePoint[N int64 | float64] struct {
	lastValuePoint[N]
	once sync.Once
}

type boundCumulativeLastValue[N int64 | float64] struct {
	start time.Time

	values boundLimitedSyncMap[boundCumulativeLastValuePoint[N]]
	newRes func(attribute.Set) FilteredExemplarReservoir[N]
}

func newBoundCumulativeLastValue[N int64 | float64](
	limit int,
	r func(attribute.Set) FilteredExemplarReservoir[N],
) *boundCumulativeLastValue[N] {
	return &boundCumulativeLastValue[N]{
		start: now(),
		values: boundLimitedSyncMap[boundCumulativeLastValuePoint[N]]{
			limitedSyncMap: limitedSyncMap[*boundEntry[boundCumulativeLastValuePoint[N]]]{aggLimit: limit},
		},
		newRes: r,
	}
}

func (s *boundCumulativeLastValue[N]) initValue(v *boundCumulativeLastValuePoint[N], attr attribute.Set) {
	initBoundLastValuePoint(&v.lastValuePoint, attr, s.newRes)
}

func markCumulativeLastValueMeasured[N int64 | float64](e *boundEntry[boundCumulativeLastValuePoint[N]]) {
	e.val.once.Do(func() {
		e.val.startTime = now()
		e.measured.Store(true)
	})
}

func (s *boundCumulativeLastValue[N]) measure(ctx context.Context, value N, lazy lazyFilteredAttributes) {
	e := s.values.LoadOrStoreAttr(lazy, s.initValue)
	e.val.value.Store(value)
	if !e.measured.Load() {
		markCumulativeLastValueMeasured(e)
	}
	if !e.val.dropExemplars {
		e.val.res.Offer(ctx, value, lazy)
	}
}

func (s *boundCumulativeLastValue[N]) bind(lazy lazyFilteredAttributes) BoundMeasure[N] {
	e := s.values.pin(lazy, s.initValue)
	if e.val.dropExemplars {
		return func(_ context.Context, val N) {
			e.val.value.Store(val)
			if !e.measured.Load() {
				markCumulativeLastValueMeasured(e)
			}
		}
	}
	return func(ctx context.Context, val N) {
		e.val.value.Store(val)
		if !e.measured.Load() {
			markCumulativeLastValueMeasured(e)
		}
		e.val.res.Offer(ctx, val, lazy)
	}
}

func (s *boundCumulativeLastValue[N]) collect(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	t := now()

	gData, _ := (*dest).(metricdata.Gauge[N])

	dPts := reset(gData.DataPoints, 0, s.values.Len())

	perSeriesStartTimeEnabled := x.PerSeriesStartTimestamps.Enabled()

	var i int
	s.values.Range(func(_, value any) bool {
		e := value.(*boundEntry[boundCumulativeLastValuePoint[N]])
		if !e.measured.Load() {
			return true
		}

		startTime := s.start
		if perSeriesStartTimeEnabled {
			startTime = e.val.startTime
			if startTime.After(t) {
				return true
			}
		}
		newPt := metricdata.DataPoint[N]{
			Attributes: e.val.attrs,
			StartTime:  startTime,
			Time:       t,
			Value:      e.val.value.Load(),
		}
		collectExemplars[N](&newPt.Exemplars, e.val.res.Collect)
		dPts = append(dPts, newPt)
		i++
		return true
	})

	gData.DataPoints = dPts
	*dest = gData

	return i
}

// BoundLastValue returns a LastValue aggregation with bound-instrument support.
func (b Builder[N]) BoundLastValue() BoundLastValue[N] {
	switch b.Temporality {
	case metricdata.DeltaTemporality:
		lv := newBoundDeltaLastValue[N](b.AggregationLimit, b.resFunc())
		return BoundLastValue[N]{
			Measure:            b.filter(lv.measure),
			ComputeAggregation: lv.collect,
			Bind:               b.bind(lv.bind),
		}
	default:
		lv := newBoundCumulativeLastValue[N](b.AggregationLimit, b.resFunc())
		return BoundLastValue[N]{
			Measure:            b.filter(lv.measure),
			ComputeAggregation: lv.collect,
			Bind:               b.bind(lv.bind),
		}
	}
}
