// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"context"
	"errors"
	"slices"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/embedded"
	"go.opentelemetry.io/otel/sdk/metric/internal/aggregate"
)

// bindMeter decorates a meter to construct bound-capable synchronous
// instruments when experimental binding is enabled.
type bindMeter struct {
	metric.Meter
	meter                 *meter
	int64Counters         cacheWithErr[instID, metric.Int64Counter]
	float64Counters       cacheWithErr[instID, metric.Float64Counter]
	int64UpDownCounters   cacheWithErr[instID, metric.Int64UpDownCounter]
	float64UpDownCounters cacheWithErr[instID, metric.Float64UpDownCounter]
}

var _ metric.Meter = (*bindMeter)(nil)

func newBindMeter(base metric.Meter, m *meter) metric.Meter {
	return &bindMeter{Meter: base, meter: m}
}

func (m *bindMeter) Int64Counter(name string, options ...metric.Int64CounterOption) (metric.Int64Counter, error) {
	cfg := metric.NewInt64CounterConfig(options...)
	inst := Instrument{
		Name:        name,
		Description: cfg.Description(),
		Unit:        cfg.Unit(),
		Kind:        InstrumentKindCounter,
		Scope:       m.meter.scope,
	}
	return lookupBindableAdd(
		&m.int64Counters,
		m.meter.int64Resolver,
		inst,
		defaultAttributes(options),
		isOptIn(options),
		func(b bindableAdd[int64]) metric.Int64Counter { return &bindInt64Counter{bindableAdd: b} },
	)
}

func (m *bindMeter) Float64Counter(name string, options ...metric.Float64CounterOption) (metric.Float64Counter, error) {
	cfg := metric.NewFloat64CounterConfig(options...)
	inst := Instrument{
		Name:        name,
		Description: cfg.Description(),
		Unit:        cfg.Unit(),
		Kind:        InstrumentKindCounter,
		Scope:       m.meter.scope,
	}
	return lookupBindableAdd(
		&m.float64Counters,
		m.meter.float64Resolver,
		inst,
		defaultAttributes(options),
		isOptIn(options),
		func(b bindableAdd[float64]) metric.Float64Counter { return &bindFloat64Counter{bindableAdd: b} },
	)
}

func (m *bindMeter) Int64UpDownCounter(
	name string,
	options ...metric.Int64UpDownCounterOption,
) (metric.Int64UpDownCounter, error) {
	cfg := metric.NewInt64UpDownCounterConfig(options...)
	inst := Instrument{
		Name:        name,
		Description: cfg.Description(),
		Unit:        cfg.Unit(),
		Kind:        InstrumentKindUpDownCounter,
		Scope:       m.meter.scope,
	}
	return lookupBindableAdd(
		&m.int64UpDownCounters,
		m.meter.int64Resolver,
		inst,
		defaultAttributes(options),
		isOptIn(options),
		func(b bindableAdd[int64]) metric.Int64UpDownCounter { return &bindInt64UpDownCounter{bindableAdd: b} },
	)
}

func (m *bindMeter) Float64UpDownCounter(
	name string,
	options ...metric.Float64UpDownCounterOption,
) (metric.Float64UpDownCounter, error) {
	cfg := metric.NewFloat64UpDownCounterConfig(options...)
	inst := Instrument{
		Name:        name,
		Description: cfg.Description(),
		Unit:        cfg.Unit(),
		Kind:        InstrumentKindUpDownCounter,
		Scope:       m.meter.scope,
	}
	return lookupBindableAdd(
		&m.float64UpDownCounters,
		m.meter.float64Resolver,
		inst,
		defaultAttributes(options),
		isOptIn(options),
		func(b bindableAdd[float64]) metric.Float64UpDownCounter {
			return &bindFloat64UpDownCounter{bindableAdd: b}
		},
	)
}

func lookupBindableAdd[N int64 | float64, I any](
	c *cacheWithErr[instID, I],
	r resolver[N],
	inst Instrument,
	allowedKeys []attribute.Key,
	optIn bool,
	wrap func(bindableAdd[N]) I,
) (I, error) {
	id := instID{
		Name:        inst.Name,
		Description: inst.Description,
		Unit:        inst.Unit,
		Kind:        inst.Kind,
	}
	res, err := c.Lookup(id, func() (I, error) {
		b, err := newBindableAdd(r, inst, allowedKeys, optIn)
		return wrap(b), err
	})
	if err != nil {
		return res, err
	}
	return res, validateInstrumentName(inst.Name)
}

func (i *inserter[N]) newBoundStreamAggregation(
	builder aggregate.Builder[N],
	agg Aggregation,
	kind InstrumentKind,
) (streamAggregation[N], error) {
	_, isSum := agg.(AggregationSum)
	if isSum && (kind == InstrumentKindCounter || kind == InstrumentKindUpDownCounter) {
		sum := builder.BoundSum(kind == InstrumentKindCounter)
		return streamAggregation[N]{
			measure: sum.Measure,
			compute: sum.ComputeAggregation,
			bind:    sum.Bind,
		}, nil
	}
	return i.newStreamAggregation(builder, agg, kind)
}

// newBindableAdd adapts the SDK pipeline resolver to bound-capable
// aggregations. Streams supporting binding populate binders; other compatible
// streams populate fallbackMeasures so bound instruments continue to record
// their pre-bound attributes into every resolved stream.
func newBindableAdd[N int64 | float64](
	r resolver[N],
	id Instrument,
	allowedKeys []attribute.Key,
	optIn bool,
) (bindableAdd[N], error) {
	var (
		b   bindableAdd[N]
		err error
	)
	for _, i := range r.inserters {
		e := i.forEachStream(streamConfig[N]{
			inst:              id,
			allowedKeys:       allowedKeys,
			optIn:             optIn,
			readerAggregation: i.readerDefaultAggregation(id.Kind),
			newAggregation:    i.newBoundStreamAggregation,
			yield: func(agg aggVal[N]) {
				b.measures = append(b.measures, agg.Measure)
				if agg.Bind != nil {
					b.binders = append(b.binders, agg.Bind)
				} else {
					b.fallbackMeasures = append(b.fallbackMeasures, agg.Measure)
				}
			},
		})
		if e != nil {
			err = errors.Join(err, e)
		}
	}
	return b, err
}

type bindableAdd[N int64 | float64] struct {
	measures         []aggregate.Measure[N]
	binders          []aggregate.Binder[N]
	fallbackMeasures []aggregate.Measure[N]
}

func (i *bindableAdd[N]) Add(ctx context.Context, val N, opts ...metric.AddOption) {
	c := metric.NewAddConfig(opts)
	s := resolveAttributes(c.Attributes())
	for _, in := range i.measures {
		in(ctx, val, s)
	}
}

func (i *bindableAdd[N]) Enabled(context.Context) bool {
	return len(i.measures) != 0
}

func (i *bindableAdd[N]) bind(attrs []attribute.KeyValue) boundAdd[N] {
	if len(i.measures) == 0 {
		return boundAdd[N]{}
	}
	set := attribute.NewSet()
	if len(attrs) > 0 {
		// Clone before NewSet because attribute.NewSet sorts its input in place.
		set = resolveAttributes(attribute.NewSet(slices.Clone(attrs)...))
	}
	var boundMeasures []aggregate.BoundMeasure[N]
	if len(i.binders) > 0 {
		boundMeasures = make([]aggregate.BoundMeasure[N], len(i.binders))
		for idx, binder := range i.binders {
			boundMeasures[idx] = binder(set)
		}
	}
	return boundAdd[N]{
		boundMeasures:    boundMeasures,
		fallbackMeasures: i.fallbackMeasures,
		measures:         i.measures,
		attrs:            set,
	}
}

// boundAdd holds the measurement state for a bound synchronous instrument.
// measures holds every stream's Measure (used by Enabled and when record-time
// attributes are passed); boundMeasures and fallbackMeasures partition those
// streams by binding support (used by addBound).
type boundAdd[N int64 | float64] struct {
	boundMeasures    []aggregate.BoundMeasure[N]
	fallbackMeasures []aggregate.Measure[N]
	measures         []aggregate.Measure[N]
	attrs            attribute.Set
}

func (b *boundAdd[N]) Add(ctx context.Context, val N, opts ...metric.AddOption) {
	if len(opts) == 0 {
		b.addBound(ctx, val)
		return
	}
	if len(b.measures) == 0 {
		return
	}
	c := metric.NewAddConfig(opts)
	extra := c.Attributes()
	if extra.Len() == 0 {
		b.addBound(ctx, val)
		return
	}
	merged := mergeAttributeSets(b.attrs, resolveAttributes(extra))
	for _, in := range b.measures {
		in(ctx, val, merged)
	}
}

func (b *boundAdd[N]) addBound(ctx context.Context, val N) {
	for _, in := range b.boundMeasures {
		in(ctx, val)
	}
	for _, in := range b.fallbackMeasures {
		in(ctx, val, b.attrs)
	}
}

func (b *boundAdd[N]) Enabled(context.Context) bool {
	return len(b.measures) != 0
}

// mergeAttributeSets returns the union of base and extra.
// Duplicate keys use the value from extra.
func mergeAttributeSets(base, extra attribute.Set) attribute.Set {
	if base.Len() == 0 {
		return extra
	}
	iter := attribute.NewMergeIterator(&extra, &base)
	merged := make([]attribute.KeyValue, 0, base.Len()+extra.Len())
	for iter.Next() {
		merged = append(merged, iter.Attribute())
	}
	return attribute.NewSet(merged...)
}

type bindInt64Counter struct {
	bindableAdd[int64]
	embedded.Int64Counter
}

func (c *bindInt64Counter) Bind(attrs ...attribute.KeyValue) metric.Int64Counter {
	return &boundInt64Counter{boundAdd: c.bind(attrs)}
}

type boundInt64Counter struct {
	boundAdd[int64]
	embedded.Int64Counter
}

type bindFloat64Counter struct {
	bindableAdd[float64]
	embedded.Float64Counter
}

func (c *bindFloat64Counter) Bind(attrs ...attribute.KeyValue) metric.Float64Counter {
	return &boundFloat64Counter{boundAdd: c.bind(attrs)}
}

type boundFloat64Counter struct {
	boundAdd[float64]
	embedded.Float64Counter
}

type bindInt64UpDownCounter struct {
	bindableAdd[int64]
	embedded.Int64UpDownCounter
}

func (c *bindInt64UpDownCounter) Bind(attrs ...attribute.KeyValue) metric.Int64UpDownCounter {
	return &boundInt64UpDownCounter{boundAdd: c.bind(attrs)}
}

type boundInt64UpDownCounter struct {
	boundAdd[int64]
	embedded.Int64UpDownCounter
}

type bindFloat64UpDownCounter struct {
	bindableAdd[float64]
	embedded.Float64UpDownCounter
}

func (c *bindFloat64UpDownCounter) Bind(attrs ...attribute.KeyValue) metric.Float64UpDownCounter {
	return &boundFloat64UpDownCounter{boundAdd: c.bind(attrs)}
}

type boundFloat64UpDownCounter struct {
	boundAdd[float64]
	embedded.Float64UpDownCounter
}

var (
	_ metric.Int64Counter         = (*bindInt64Counter)(nil)
	_ metric.Int64Counter         = (*boundInt64Counter)(nil)
	_ metric.Float64Counter       = (*bindFloat64Counter)(nil)
	_ metric.Float64Counter       = (*boundFloat64Counter)(nil)
	_ metric.Int64UpDownCounter   = (*bindInt64UpDownCounter)(nil)
	_ metric.Int64UpDownCounter   = (*boundInt64UpDownCounter)(nil)
	_ metric.Float64UpDownCounter = (*bindFloat64UpDownCounter)(nil)
	_ metric.Float64UpDownCounter = (*boundFloat64UpDownCounter)(nil)
)
