// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/internal/aggregate"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/trace"
)

func testSumAggregateOutput(
	dest *metricdata.Aggregation, //nolint:gocritic // The pointer is needed for the ComputeAggregation interface
) int {
	*dest = metricdata.Sum[int64]{
		Temporality: metricdata.CumulativeTemporality,
		IsMonotonic: false,
		DataPoints:  []metricdata.DataPoint[int64]{{Value: 1}},
	}
	return 1
}

func TestNewPipeline(t *testing.T) {
	pipe := newPipeline(nil, nil, nil, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent)

	output := metricdata.ResourceMetrics{}
	err := pipe.produce(t.Context(), &output)
	require.NoError(t, err)
	assert.Equal(t, resource.Empty(), output.Resource)
	assert.Empty(t, output.ScopeMetrics)

	iSync := instrumentSync{"name", "desc", "1", testSumAggregateOutput}
	assert.NotPanics(t, func() {
		pipe.addSync(instrumentation.Scope{}, iSync)
	})

	require.NotPanics(t, func() {
		pipe.addMultiCallback(func(context.Context) error { return nil })
	})

	err = pipe.produce(t.Context(), &output)
	require.NoError(t, err)
	assert.Equal(t, resource.Empty(), output.Resource)
	require.Len(t, output.ScopeMetrics, 1)
	require.Len(t, output.ScopeMetrics[0].Metrics, 1)
}

func TestPipelineUsesResource(t *testing.T) {
	res := resource.NewWithAttributes("noSchema", attribute.String("test", "resource"))
	pipe := newPipeline(res, nil, nil, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent)

	output := metricdata.ResourceMetrics{}
	err := pipe.produce(t.Context(), &output)
	assert.NoError(t, err)
	assert.Equal(t, res, output.Resource)
}

func TestPipelineConcurrentSafe(t *testing.T) {
	pipe := newPipeline(nil, nil, nil, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent)
	ctx := t.Context()
	var output metricdata.ResourceMetrics

	var wg sync.WaitGroup
	const threads = 2
	for i := range threads {
		wg.Go(func() {
			_ = pipe.produce(ctx, &output)
		})

		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			name := fmt.Sprintf("name %d", n)
			sync := instrumentSync{name, "desc", "1", testSumAggregateOutput}
			pipe.addSync(instrumentation.Scope{}, sync)
		}(i)

		wg.Go(func() {
			pipe.addMultiCallback(func(context.Context) error { return nil })
		})

		wg.Go(func() {
			b := aggregate.Builder[int64]{
				Temporality:      metricdata.CumulativeTemporality,
				ReservoirFunc:    nil,
				AggregationLimit: 0,
			}
			var oID observableID[int64]
			m, _ := b.PrecomputedSum(false)
			measures := []aggregate.Measure[int64]{}
			measures = append(measures, m)
			pipe.addInt64Measure(oID, measures)
		})
	}
	wg.Wait()
}

func TestDefaultViewImplicit(t *testing.T) {
	t.Run("Int64", testDefaultViewImplicit[int64]())
	t.Run("Float64", testDefaultViewImplicit[float64]())
}

func testDefaultViewImplicit[N int64 | float64]() func(t *testing.T) {
	inst := Instrument{
		Name:        "requests",
		Description: "count of requests received",
		Kind:        InstrumentKindCounter,
		Unit:        "1",
	}
	return func(t *testing.T) {
		reader := NewManualReader()
		tests := []struct {
			name string
			pipe *pipeline
		}{
			{
				name: "NoView",
				pipe: newPipeline(nil, reader, nil, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent),
			},
			{
				name: "NoMatchingView",
				pipe: newPipeline(nil, reader, []View{
					NewView(Instrument{Name: "foo"}, Stream{Name: "bar"}),
				}, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent),
			},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				var c cache[string, instID]
				i := newInserter[N](test.pipe, &c)
				readerAggregation := i.readerDefaultAggregation(inst.Kind)
				got, err := i.Instrument(inst, nil, false, readerAggregation)
				require.NoError(t, err)
				assert.Len(t, got, 1, "default view not applied")
				for _, in := range got {
					in(t.Context(), 1, *attribute.EmptySet())
				}

				out := metricdata.ResourceMetrics{}
				err = test.pipe.produce(t.Context(), &out)
				require.NoError(t, err)
				require.Len(t, out.ScopeMetrics, 1, "Aggregator not registered with pipeline")
				sm := out.ScopeMetrics[0]
				require.Len(t, sm.Metrics, 1, "metrics not produced from default view")
				metricdatatest.AssertEqual(t, metricdata.Metrics{
					Name:        inst.Name,
					Description: inst.Description,
					Unit:        "1",
					Data: metricdata.Sum[N]{
						Temporality: metricdata.CumulativeTemporality,
						IsMonotonic: true,
						DataPoints:  []metricdata.DataPoint[N]{{Value: N(1)}},
					},
				}, sm.Metrics[0], metricdatatest.IgnoreTimestamp())
			})
		}
	}
}

func TestIndependentViewsWithSameName(t *testing.T) {
	var warnings []string
	setLogger(t, funcr.New(func(_, args string) {
		warnings = append(warnings, args)
	}, funcr.Options{Verbosity: 20}))

	reader := NewManualReader()
	views := []View{
		NewView(Instrument{Name: "X"}, Stream{Aggregation: AggregationSum{}}),
		NewView(
			Instrument{Name: "X"},
			Stream{AttributeFilter: attribute.NewAllowKeysFilter("a")},
		),
	}
	pipe := newPipeline(nil, reader, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent)
	reader.register(pipe)

	var viewCache cache[string, instID]
	ins := newInserter[int64](pipe, &viewCache)
	measures, err := ins.Instrument(
		Instrument{Name: "X", Kind: InstrumentKindCounter},
		nil,
		false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)
	require.Len(t, measures, 2, "each matching View should create a stream")
	_, err = ins.Instrument(
		Instrument{Name: "X", Kind: InstrumentKindCounter},
		nil,
		false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)
	require.Len(t, pipe.aggregations[instrumentation.Scope{}], 2, "repeated registration should reuse streams")

	attrs := attribute.NewSet(attribute.String("a", "1"), attribute.String("b", "2"))
	for _, measure := range measures {
		measure(t.Context(), 1, attrs)
	}

	var data metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &data))
	assert.Equal(t, 2, strings.Count(
		strings.Join(warnings, "\n"),
		"multiple Views produce metric streams with conflicting identities",
	))
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 2)
	metricdatatest.AssertEqual(t, metricdata.Metrics{
		Name: "X",
		Data: metricdata.Sum[int64]{
			Temporality: metricdata.CumulativeTemporality,
			IsMonotonic: true,
			DataPoints:  []metricdata.DataPoint[int64]{{Attributes: attrs, Value: 1}},
		},
	}, data.ScopeMetrics[0].Metrics[0], metricdatatest.IgnoreTimestamp())
	metricdatatest.AssertEqual(t, metricdata.Metrics{
		Name: "X",
		Data: metricdata.Sum[int64]{
			Temporality: metricdata.CumulativeTemporality,
			IsMonotonic: true,
			DataPoints: []metricdata.DataPoint[int64]{
				{Attributes: attribute.NewSet(attribute.String("a", "1")), Value: 1},
			},
		},
	}, data.ScopeMetrics[0].Metrics[1], metricdatatest.IgnoreTimestamp())
}

func TestIndependentViewRenameCollisionMergesWithDefaultInstrument(t *testing.T) {
	reader := NewManualReader()
	views := []View{
		NewView(Instrument{Name: "a"}, Stream{Name: "Y"}),
	}
	pipe := newPipeline(nil, reader, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent)
	reader.register(pipe)

	var viewCache cache[string, instID]
	ins := newInserter[int64](pipe, &viewCache)
	aMeasures, err := ins.Instrument(
		Instrument{Name: "a", Kind: InstrumentKindCounter},
		nil,
		false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)
	yMeasures, err := ins.Instrument(
		Instrument{Name: "Y", Kind: InstrumentKindCounter},
		nil,
		false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)

	for _, m := range aMeasures {
		m(t.Context(), 1, attribute.NewSet())
	}
	for _, m := range yMeasures {
		m(t.Context(), 10, attribute.NewSet())
	}

	var data metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &data))
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 1)
	metricdatatest.AssertEqual(t, metricdata.Metrics{
		Name: "Y",
		Data: metricdata.Sum[int64]{
			Temporality: metricdata.CumulativeTemporality,
			IsMonotonic: true,
			DataPoints:  []metricdata.DataPoint[int64]{{Attributes: attribute.NewSet(), Value: 11}},
		},
	}, data.ScopeMetrics[0].Metrics[0], metricdatatest.IgnoreTimestamp())
}

func TestLogConflictName(t *testing.T) {
	testcases := []struct {
		existing, name string
		conflict       bool
	}{
		{
			existing: "requestCount",
			name:     "requestCount",
			conflict: false,
		},
		{
			existing: "requestCount",
			name:     "requestDuration",
			conflict: false,
		},
		{
			existing: "requestCount",
			name:     "requestcount",
			conflict: true,
		},
		{
			existing: "requestCount",
			name:     "REQUESTCOUNT",
			conflict: true,
		},
		{
			existing: "requestCount",
			name:     "rEqUeStCoUnT",
			conflict: true,
		},
	}

	var msg string
	setLogger(t, funcr.New(func(_, args string) {
		msg = args
	}, funcr.Options{Verbosity: 20}))

	for _, tc := range testcases {
		var vc cache[string, instID]

		name := strings.ToLower(tc.existing)
		_ = vc.Lookup(name, func() instID {
			return instID{Name: tc.existing}
		})

		i := newInserter[int64](
			newPipeline(nil, nil, nil, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent),
			&vc,
		)
		i.logConflict(instID{Name: tc.name})

		if tc.conflict {
			assert.Containsf(
				t, msg, "duplicate metric stream definitions",
				"warning not logged for conflicting names: %s, %s",
				tc.existing, tc.name,
			)
		} else {
			assert.Emptyf(
				t, msg,
				"warning logged for non-conflicting names: %s, %s",
				tc.existing, tc.name,
			)
		}

		// Reset.
		msg = ""
	}
}

func TestLogConflictSuggestView(t *testing.T) {
	var msg string
	setLogger(t, funcr.New(func(_, args string) {
		msg = args
	}, funcr.Options{Verbosity: 20}))

	orig := instID{
		Name:        "requestCount",
		Description: "number of requests",
		Kind:        InstrumentKindCounter,
		Unit:        "1",
		Number:      "int64",
	}

	var vc cache[string, instID]
	name := strings.ToLower(orig.Name)
	_ = vc.Lookup(name, func() instID { return orig })
	i := newInserter[int64](newPipeline(nil, nil, nil, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent), &vc)

	viewSuggestion := func(inst instID, stream string) string {
		return `"NewView(Instrument{` +
			`Name: \"` + inst.Name +
			`\", Description: \"` + inst.Description +
			`\", Kind: \"InstrumentKind` + inst.Kind.String() +
			`\", Unit: \"` + inst.Unit +
			`\"}, ` +
			stream +
			`)"`
	}

	t.Run("Name", func(t *testing.T) {
		inst := instID{
			Name:        "requestcount",
			Description: orig.Description,
			Kind:        orig.Kind,
			Unit:        orig.Unit,
			Number:      orig.Number,
		}
		i.logConflict(inst)
		assert.Containsf(t, msg, viewSuggestion(
			inst, `Stream{Name: \"{{NEW_NAME}}\"}`,
		), "no suggestion logged: %v", inst)

		// Reset.
		msg = ""
	})

	t.Run("Description", func(t *testing.T) {
		inst := instID{
			Name:        orig.Name,
			Description: "alt",
			Kind:        orig.Kind,
			Unit:        orig.Unit,
			Number:      orig.Number,
		}
		i.logConflict(inst)
		assert.Containsf(t, msg, viewSuggestion(
			inst, `Stream{Description: \"`+orig.Description+`\"}`,
		), "no suggestion logged: %v", inst)

		// Reset.
		msg = ""
	})

	t.Run("Kind", func(t *testing.T) {
		inst := instID{
			Name:        orig.Name,
			Description: orig.Description,
			Kind:        InstrumentKindHistogram,
			Unit:        orig.Unit,
			Number:      orig.Number,
		}
		i.logConflict(inst)
		assert.Containsf(t, msg, viewSuggestion(
			inst, `Stream{Name: \"{{NEW_NAME}}\"}`,
		), "no suggestion logged: %v", inst)

		// Reset.
		msg = ""
	})

	t.Run("Unit", func(t *testing.T) {
		inst := instID{
			Name:        orig.Name,
			Description: orig.Description,
			Kind:        orig.Kind,
			Unit:        "ms",
			Number:      orig.Number,
		}
		i.logConflict(inst)
		assert.NotContains(t, msg, "NewView", "suggestion logged: %v", inst)

		// Reset.
		msg = ""
	})

	t.Run("Number", func(t *testing.T) {
		inst := instID{
			Name:        orig.Name,
			Description: orig.Description,
			Kind:        orig.Kind,
			Unit:        orig.Unit,
			Number:      "float64",
		}
		i.logConflict(inst)
		assert.NotContains(t, msg, "NewView", "suggestion logged: %v", inst)

		// Reset.
		msg = ""
	})
}

func TestInserterCachedAggregatorNameConflict(t *testing.T) {
	const name = "requestCount"
	scope := instrumentation.Scope{Name: "pipeline_test"}
	kind := InstrumentKindCounter
	stream := Stream{
		Name:        name,
		Aggregation: AggregationSum{},
	}

	var vc cache[string, instID]
	pipe := newPipeline(nil, NewManualReader(), nil, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent)
	i := newInserter[int64](pipe, &vc)

	readerAggregation := i.readerDefaultAggregation(kind)
	orig := i.cachedAggregator(scope, kind, stream, nil, false, readerAggregation, i.newStreamAggregation, noViewIndex)
	require.NoError(t, orig.Err)

	require.Len(t, pipe.aggregations, 1)
	require.Contains(t, pipe.aggregations, scope)
	iSync := pipe.aggregations[scope]
	require.Len(t, iSync, 1)
	require.Equal(t, name, iSync[0].name)

	stream.Name = "RequestCount"
	cached := i.cachedAggregator(scope, kind, stream, nil, false, readerAggregation, i.newStreamAggregation, noViewIndex)
	require.NoError(t, cached.Err)
	assert.Equal(t, orig.ID, cached.ID, "multiple aggregators for equivalent name")

	assert.Len(t, pipe.aggregations, 1, "additional scope added")
	require.Contains(t, pipe.aggregations, scope, "original scope removed")
	iSync = pipe.aggregations[scope]
	require.Len(t, iSync, 1, "registered instrumentSync changed")
	assert.Equal(t, name, iSync[0].name, "stream name changed")
}

func TestExemplars(t *testing.T) {
	nCPU := max(runtime.GOMAXPROCS(0), 1)
	setup := func(name string) (metric.Meter, Reader) {
		r := NewManualReader()
		v := NewView(Instrument{Name: "int64-expo-histogram"}, Stream{
			Aggregation: AggregationBase2ExponentialHistogram{
				MaxSize:  160, // > 20, reservoir size should default to 20.
				MaxScale: 20,
			},
		})
		return NewMeterProvider(WithReader(r), WithView(v)).Meter(name), r
	}

	measure := func(ctx context.Context, m metric.Meter) {
		i, err := m.Int64Counter("int64-counter")
		require.NoError(t, err)

		h, err := m.Int64Histogram("int64-histogram")
		require.NoError(t, err)

		e, err := m.Int64Histogram("int64-expo-histogram")
		require.NoError(t, err)

		for j := 0; j < 20*nCPU; j++ { // will be >= 20 and > nCPU
			i.Add(ctx, 1)
			h.Record(ctx, 1)
			e.Record(ctx, 1)
		}
	}

	check := func(t *testing.T, r Reader, nSum, nHist, nExpo int) {
		t.Helper()

		rm := new(metricdata.ResourceMetrics)
		require.NoError(t, r.Collect(t.Context(), rm))

		require.Len(t, rm.ScopeMetrics, 1, "ScopeMetrics")
		sm := rm.ScopeMetrics[0]
		require.Len(t, sm.Metrics, 3, "Metrics")

		require.IsType(t, metricdata.Sum[int64]{}, sm.Metrics[0].Data, sm.Metrics[0].Name)
		sum := sm.Metrics[0].Data.(metricdata.Sum[int64])
		assert.Len(t, sum.DataPoints[0].Exemplars, nSum)

		require.IsType(t, metricdata.Histogram[int64]{}, sm.Metrics[1].Data, sm.Metrics[1].Name)
		hist := sm.Metrics[1].Data.(metricdata.Histogram[int64])
		assert.Len(t, hist.DataPoints[0].Exemplars, nHist)

		require.IsType(t, metricdata.ExponentialHistogram[int64]{}, sm.Metrics[2].Data, sm.Metrics[2].Name)
		expo := sm.Metrics[2].Data.(metricdata.ExponentialHistogram[int64])
		assert.Len(t, expo.DataPoints[0].Exemplars, nExpo)
	}

	ctx := t.Context()
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		SpanID:     trace.SpanID{0o1},
		TraceID:    trace.TraceID{0o1},
		TraceFlags: trace.FlagsSampled,
	})
	sampled := trace.ContextWithSpanContext(t.Context(), sc)

	t.Run("Default", func(t *testing.T) {
		m, r := setup("default")
		measure(ctx, m)
		check(t, r, 0, 0, 0)

		measure(sampled, m)
		check(t, r, nCPU, 1, 20)
	})

	t.Run("Invalid", func(t *testing.T) {
		t.Setenv("OTEL_METRICS_EXEMPLAR_FILTER", "unrecognized")
		m, r := setup("default")
		measure(ctx, m)
		check(t, r, 0, 0, 0)

		measure(sampled, m)
		check(t, r, nCPU, 1, 20)
	})

	t.Run("always_on", func(t *testing.T) {
		t.Setenv("OTEL_METRICS_EXEMPLAR_FILTER", "always_on")
		m, r := setup("always_on")
		measure(ctx, m)
		check(t, r, nCPU, 1, 20)
	})

	t.Run("always_off", func(t *testing.T) {
		t.Setenv("OTEL_METRICS_EXEMPLAR_FILTER", "always_off")
		m, r := setup("always_off")
		measure(ctx, m)
		check(t, r, 0, 0, 0)
	})

	t.Run("trace_based", func(t *testing.T) {
		t.Setenv("OTEL_METRICS_EXEMPLAR_FILTER", "trace_based")
		m, r := setup("trace_based")
		measure(ctx, m)
		check(t, r, 0, 0, 0)

		measure(sampled, m)
		check(t, r, nCPU, 1, 20)
	})

	t.Run("Custom reservoir", func(t *testing.T) {
		r := NewManualReader()
		reservoirProviderSelector := func(Aggregation) exemplar.ReservoirProvider {
			return exemplar.FixedSizeReservoirProvider(2)
		}
		v1 := NewView(Instrument{Name: "int64-expo-histogram"}, Stream{
			Aggregation: AggregationBase2ExponentialHistogram{
				MaxSize:  160, // > 20, reservoir size should default to 20.
				MaxScale: 20,
			},
			ExemplarReservoirProviderSelector: reservoirProviderSelector,
		})
		v2 := NewView(Instrument{Name: "int64-counter"}, Stream{
			ExemplarReservoirProviderSelector: reservoirProviderSelector,
		})
		v3 := NewView(Instrument{Name: "int64-histogram"}, Stream{
			ExemplarReservoirProviderSelector: reservoirProviderSelector,
		})
		m := NewMeterProvider(WithReader(r), WithView(v1, v2, v3)).Meter("custom-reservoir")
		measure(ctx, m)
		check(t, r, 0, 0, 0)

		measure(sampled, m)
		check(t, r, 2, 2, 2)
	})
}

func TestAddingAndObservingMeasureConcurrentSafe(t *testing.T) {
	r1 := NewManualReader()
	r2 := NewManualReader()

	mp := NewMeterProvider(WithReader(r1), WithReader(r2))
	m := mp.Meter("test")

	oc1, err := m.Int64ObservableCounter("int64-observable-counter")
	require.NoError(t, err)

	wg := sync.WaitGroup{}
	wg.Go(func() {
		_, err := m.Int64ObservableCounter("int64-observable-counter-2")
		require.NoError(t, err)
	})

	wg.Go(func() {
		_, err := m.RegisterCallback(
			func(_ context.Context, o metric.Observer) error {
				o.ObserveInt64(oc1, 2)
				return nil
			}, oc1,
		)
		require.NoError(t, err)
	})

	wg.Go(func() {
		_ = mp.pipes[0].produce(t.Context(), &metricdata.ResourceMetrics{})
	})

	wg.Go(func() {
		_ = mp.pipes[1].produce(t.Context(), &metricdata.ResourceMetrics{})
	})

	wg.Wait()
}

func TestPipelineWithMultipleReaders(t *testing.T) {
	r1 := NewManualReader()
	r2 := NewManualReader()
	mp := NewMeterProvider(WithReader(r1), WithReader(r2))
	m := mp.Meter("test")
	var val atomic.Int64
	oc, err := m.Int64ObservableCounter("int64-observable-counter")
	require.NoError(t, err)
	reg, err := m.RegisterCallback(
		// SDK calls this function when collecting data.
		func(_ context.Context, o metric.Observer) error {
			o.ObserveInt64(oc, val.Load())
			return nil
		}, oc,
	)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, reg.Unregister()) })
	ctx := t.Context()
	rm := new(metricdata.ResourceMetrics)
	val.Add(1)
	err = r1.Collect(ctx, rm)
	require.NoError(t, err)
	if assert.Len(t, rm.ScopeMetrics, 1) &&
		assert.Len(t, rm.ScopeMetrics[0].Metrics, 1) {
		assert.Equal(t, int64(1), rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Sum[int64]).DataPoints[0].Value)
	}
	val.Add(1)
	err = r2.Collect(ctx, rm)
	require.NoError(t, err)
	if assert.Len(t, rm.ScopeMetrics, 1) &&
		assert.Len(t, rm.ScopeMetrics[0].Metrics, 1) {
		assert.Equal(t, int64(2), rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Sum[int64]).DataPoints[0].Value)
	}
}

// TestPipelineProduceErrors tests the issue described in https://github.com/open-telemetry/opentelemetry-go/issues/6344.
// Earlier implementations of the pipeline produce method could corrupt metric data point state when the passed context
// was canceled during execution of callbacks. In this case, corroption was the result of some or all callbacks being
// invoked without instrument compAgg functions called.
func TestPipelineProduceErrors(t *testing.T) {
	// Create a test pipeline with aggregations
	pipeReader := NewManualReader()
	pipe := newPipeline(nil, pipeReader, nil, exemplar.AlwaysOffFilter, 0, viewMatchingModeIndependent)

	// Set up an observable with callbacks
	var testObsID observableID[int64]
	aggBuilder := aggregate.Builder[int64]{Temporality: metricdata.CumulativeTemporality}
	measure, _ := aggBuilder.Sum(true)
	pipe.addInt64Measure(testObsID, []aggregate.Measure[int64]{measure})

	// Add an aggregation that just sets the data point value to the number of times the aggregation is invoked
	aggCallCount := 0
	inst := instrumentSync{
		name:        "test-metric",
		description: "test description",
		unit:        "test unit",
		compAgg: func(dest *metricdata.Aggregation) int {
			aggCallCount++

			*dest = metricdata.Sum[int64]{
				Temporality: metricdata.CumulativeTemporality,
				IsMonotonic: false,
				DataPoints:  []metricdata.DataPoint[int64]{{Value: int64(aggCallCount)}},
			}
			return aggCallCount
		},
	}
	pipe.addSync(instrumentation.Scope{Name: "test"}, inst)

	ctx, cancelCtx := context.WithCancel(t.Context())
	var shouldCancelContext bool // When true, the second callback cancels ctx
	var shouldReturnError bool   // When true, the third callback returns an error
	var callbackCounts [3]int

	pipe.callbacks = append(pipe.callbacks,
		// Callback 1: cancels the context during execution but continues to populate data
		func(ctx context.Context) error {
			callbackCounts[0]++
			for _, m := range pipe.int64Measures[testObsID] {
				m(ctx, 123, *attribute.EmptySet())
			}
			return nil
		},
		// Callback 2: populates int64 observable data
		func(context.Context) error {
			callbackCounts[1]++
			if shouldCancelContext {
				cancelCtx()
			}
			return nil
		},
		// Callback 3: return an error
		func(context.Context) error {
			callbackCounts[2]++
			if shouldReturnError {
				return fmt.Errorf("test callback error")
			}
			return nil
		})

	assertMetrics := func(rm *metricdata.ResourceMetrics, expectVal int64) {
		require.Len(t, rm.ScopeMetrics, 1)
		require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
		metricdatatest.AssertEqual(t, metricdata.Metrics{
			Name:        inst.name,
			Description: inst.description,
			Unit:        inst.unit,
			Data: metricdata.Sum[int64]{
				Temporality: metricdata.CumulativeTemporality,
				IsMonotonic: false,
				DataPoints:  []metricdata.DataPoint[int64]{{Value: expectVal}},
			},
		}, rm.ScopeMetrics[0].Metrics[0], metricdatatest.IgnoreTimestamp())
	}

	t.Run("no errors", func(t *testing.T) {
		var rm metricdata.ResourceMetrics
		err := pipe.produce(ctx, &rm)
		require.NoError(t, err)

		assert.Equal(t, [3]int{1, 1, 1}, callbackCounts)
		assert.Equal(t, 1, aggCallCount)

		assertMetrics(&rm, 1)
	})

	t.Run("callback returns error", func(t *testing.T) {
		shouldReturnError = true

		var rm metricdata.ResourceMetrics
		err := pipe.produce(ctx, &rm)
		require.ErrorContains(t, err, "test callback error")

		// Even though a callback returned an error, the agg function is still called
		assert.Equal(t, [3]int{2, 2, 2}, callbackCounts)
		assert.Equal(t, 2, aggCallCount)

		assertMetrics(&rm, 2)
	})

	t.Run("context canceled during produce", func(t *testing.T) {
		shouldCancelContext = true

		var rm metricdata.ResourceMetrics
		err := pipe.produce(ctx, &rm)
		require.ErrorContains(t, err, "test callback error")

		// Even though the context was canceled midway through invoking callbacks,
		// all remaining callbacks and agg functions are still called
		assert.Equal(t, [3]int{3, 3, 3}, callbackCounts)
		assert.Equal(t, 3, aggCallCount)
	})

	t.Run("context already cancelled", func(t *testing.T) {
		var output metricdata.ResourceMetrics
		err := pipe.produce(ctx, &output)
		require.ErrorIs(t, err, context.Canceled)

		// No callbacks or agg functions are called since the context was canceled prior to invoking
		// the produce method
		assert.Equal(t, [3]int{3, 3, 3}, callbackCounts)
		assert.Equal(t, 3, aggCallCount)
	})
}

func TestViewMatchingModeComposable(t *testing.T) {
	testcases := []struct {
		name        string
		views       []View
		inst        Instrument
		allowedKeys []attribute.Key
		wantCount   int
		wantErr     error
		wantDesc    string
		wantUnit    string
	}{
		{
			name: "ZeroViewsMatchAppliesDefault",
			views: []View{
				NewView(Instrument{Name: "other"}, Stream{Description: "other desc"}),
			},
			inst: Instrument{
				Name:        "foo",
				Description: "orig desc",
				Unit:        "orig unit",
				Kind:        InstrumentKindCounter,
			},
			wantCount: 1,
			wantDesc:  "orig desc",
			wantUnit:  "orig unit",
		},
		{
			name: "SingleViewMatchAppliesMask",
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{Description: "view desc", Unit: "By"}),
			},
			inst:      Instrument{Name: "foo", Description: "orig desc", Unit: "1", Kind: InstrumentKindCounter},
			wantCount: 1,
			wantDesc:  "view desc",
			wantUnit:  "By",
		},
		{
			name: "MultipleViewsMergeScalarPropertiesLastWins",
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{Description: "first desc"}),
				NewView(Instrument{Name: "foo"}, Stream{Description: "second desc", Unit: "ms"}),
				NewView(Instrument{Name: "foo"}, Stream{Unit: "s"}),
			},
			inst:      Instrument{Name: "foo", Description: "orig desc", Unit: "1", Kind: InstrumentKindCounter},
			wantCount: 1,
			wantDesc:  "second desc",
			wantUnit:  "s",
		},
		{
			name: "MultipleViewsDistinctExplicitNames",
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{Name: "foo_ms", Unit: "ms"}),
				NewView(Instrument{Name: "foo"}, Stream{Name: "foo_s", Unit: "s"}),
				NewView(
					Instrument{Name: "foo"},
					Stream{Description: "common desc"},
				), // Non-renaming view applies to each renamed stream group
			},
			inst:      Instrument{Name: "foo", Description: "orig desc", Unit: "1", Kind: InstrumentKindCounter},
			wantCount: 2,
		},
		{
			name: "IncompatibleAggregationFallbackToPrecedingView",
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{Aggregation: AggregationExplicitBucketHistogram{}}),
				NewView(Instrument{Name: "foo"}, Stream{Aggregation: AggregationLastValue{}}),
				NewView(Instrument{Name: "foo"}, Stream{Description: "fallback desc"}),
			},
			inst:      Instrument{Name: "foo", Kind: InstrumentKindCounter},
			wantCount: 1,
			wantDesc:  "fallback desc",
		},
		{
			name: "IncompatibleAggregationFallbackToDefault",
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{Aggregation: AggregationLastValue{}}),
				NewView(Instrument{Name: "foo"}, Stream{Description: "fallback desc"}),
			},
			inst:      Instrument{Name: "foo", Kind: InstrumentKindCounter},
			wantCount: 1,
			wantDesc:  "fallback desc",
		},
	}

	for _, tt := range testcases {
		t.Run(tt.name, func(t *testing.T) {
			r := NewManualReader()
			p := newPipeline(resource.Empty(), r, tt.views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
			var vc cache[string, instID]
			ins := newInserter[int64](p, &vc)
			got, err := ins.Instrument(tt.inst, tt.allowedKeys, false, DefaultAggregationSelector(tt.inst.Kind))
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Len(t, got, tt.wantCount)
			if tt.wantDesc != "" || tt.wantUnit != "" {
				cached := vc.Lookup(strings.ToLower(tt.inst.Name), func() instID { return instID{} })
				if tt.wantDesc != "" {
					assert.Equal(t, tt.wantDesc, cached.Description)
				}
				if tt.wantUnit != "" {
					assert.Equal(t, tt.wantUnit, cached.Unit)
				}
			}
		})
	}
}

func TestViewMatchingModeComposableExemplarSelectorLastWins(t *testing.T) {
	var called1, called2 bool
	sel1 := func(agg Aggregation) exemplar.ReservoirProvider {
		called1 = true
		return DefaultExemplarReservoirProviderSelector(agg)
	}
	sel2 := func(agg Aggregation) exemplar.ReservoirProvider {
		called2 = true
		return DefaultExemplarReservoirProviderSelector(agg)
	}

	views := []View{
		NewView(Instrument{Name: "foo"}, Stream{ExemplarReservoirProviderSelector: sel1}),
		NewView(Instrument{Name: "foo"}, Stream{ExemplarReservoirProviderSelector: sel2}),
	}

	r := NewManualReader()
	p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
	var vc cache[string, instID]
	ins := newInserter[int64](p, &vc)
	got, err := ins.Instrument(
		Instrument{Name: "foo", Kind: InstrumentKindCounter},
		nil, false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)
	assert.Len(t, got, 1)
	assert.False(t, called1, "first selector should not be called")
	assert.True(t, called2, "second selector should be called (last-wins)")
}

func TestViewMatchingModeComposableAggregationLastWins(t *testing.T) {
	views := []View{
		NewView(Instrument{Name: "foo"}, Stream{Aggregation: AggregationSum{}}),
		NewView(
			Instrument{Name: "foo"},
			Stream{Aggregation: AggregationExplicitBucketHistogram{Boundaries: []float64{1, 5, 10}}},
		),
	}

	r := NewManualReader()
	p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
	r.register(p)
	var vc cache[string, instID]
	ins := newInserter[int64](p, &vc)
	got, err := ins.Instrument(
		Instrument{Name: "foo", Kind: InstrumentKindCounter},
		nil, false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)
	require.Len(t, got, 1)

	got[0](t.Context(), 3, *attribute.EmptySet())

	var data metricdata.ResourceMetrics
	err = r.Collect(t.Context(), &data)
	require.NoError(t, err)
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 1)
	m := data.ScopeMetrics[0].Metrics[0]
	_, ok := m.Data.(metricdata.Histogram[int64])
	assert.True(t, ok, "expected Histogram aggregation to win over preceding Sum aggregation (last-wins)")
}

func TestComposeAttributeFilters(t *testing.T) {
	t.Run("NilFiltersReturnNil", func(t *testing.T) {
		composed := composeAttributeFilters([]Stream{
			{Name: "s1"},
			{Name: "s2"},
		})
		assert.Nil(t, composed)
	})

	testcases := []struct {
		name       string
		streams    []Stream
		checkTrue  []attribute.KeyValue
		checkFalse []attribute.KeyValue
	}{
		{
			name: "SingleFilter",
			streams: []Stream{
				{AttributeFilter: attribute.NewAllowKeysFilter("a", "b")},
			},
			checkTrue:  []attribute.KeyValue{attribute.Int("a", 1), attribute.Int("b", 1)},
			checkFalse: []attribute.KeyValue{attribute.Int("base", 1), attribute.Int("c", 1)},
		},
		{
			name: "AllowFiltersIntersection",
			streams: []Stream{
				{AttributeFilter: attribute.NewAllowKeysFilter("a", "b", "c")},
				{AttributeFilter: attribute.NewAllowKeysFilter("b", "c", "d")},
			},
			checkTrue:  []attribute.KeyValue{attribute.Int("b", 1), attribute.Int("c", 1)},
			checkFalse: []attribute.KeyValue{attribute.Int("base", 1), attribute.Int("a", 1), attribute.Int("d", 1)},
		},
		{
			name: "DenyFiltersUnion",
			streams: []Stream{
				{AttributeFilter: attribute.NewDenyKeysFilter("x")},
				{AttributeFilter: attribute.NewDenyKeysFilter("y")},
			},
			checkTrue:  []attribute.KeyValue{attribute.Int("a", 1), attribute.Int("z", 1)},
			checkFalse: []attribute.KeyValue{attribute.Int("x", 1), attribute.Int("y", 1)},
		},
		{
			name: "AllowAndDenyCombined",
			streams: []Stream{
				{AttributeFilter: attribute.NewAllowKeysFilter("a", "b", "c")},
				{AttributeFilter: attribute.NewDenyKeysFilter("b")},
			},
			checkTrue:  []attribute.KeyValue{attribute.Int("a", 1), attribute.Int("c", 1)},
			checkFalse: []attribute.KeyValue{attribute.Int("base", 1), attribute.Int("b", 1), attribute.Int("d", 1)},
		},
	}

	for _, tt := range testcases {
		t.Run(tt.name, func(t *testing.T) {
			composed := composeAttributeFilters(tt.streams)
			require.NotNil(t, composed)
			for _, kv := range tt.checkTrue {
				assert.Truef(t, composed(kv), "expected true for %v", kv)
			}
			for _, kv := range tt.checkFalse {
				assert.Falsef(t, composed(kv), "expected false for %v", kv)
			}
		})
	}
}

func TestViewMatchingModeComposableDefaultAttributes(t *testing.T) {
	// Case 1: Matching view with no attribute filter retains allowedKeys baseline.
	views := []View{
		NewView(Instrument{Name: "foo"}, Stream{Description: "custom desc"}),
	}
	r := NewManualReader()
	p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
	r.register(p)
	var vc cache[string, instID]
	ins := newInserter[int64](p, &vc)
	allowed := []attribute.Key{"k1"}
	got, err := ins.Instrument(
		Instrument{Name: "foo", Kind: InstrumentKindCounter},
		allowed, false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)
	require.Len(t, got, 1)

	got[0](t.Context(), 1, attribute.NewSet(attribute.String("k1", "v1"), attribute.String("k2", "v2")))
	var data metricdata.ResourceMetrics
	err = r.Collect(t.Context(), &data)
	require.NoError(t, err)
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 1)
	sum, ok := data.ScopeMetrics[0].Metrics[0].Data.(metricdata.Sum[int64])
	require.True(t, ok)
	require.Len(t, sum.DataPoints, 1)
	assert.Equal(t, attribute.NewSet(attribute.String("k1", "v1")), sum.DataPoints[0].Attributes)

	// Case 2: Matching view WITH attribute filter overrides allowedKeys baseline.
	r2 := NewManualReader()
	viewsWithFilter := []View{
		NewView(Instrument{Name: "foo"}, Stream{AttributeFilter: attribute.NewAllowKeysFilter("k2")}),
	}
	pWithFilter := newPipeline(
		resource.Empty(),
		r2,
		viewsWithFilter,
		exemplar.AlwaysOffFilter,
		0,
		viewMatchingModeComposable,
	)
	r2.register(pWithFilter)
	var vc2 cache[string, instID]
	ins2 := newInserter[int64](pWithFilter, &vc2)
	got2, err2 := ins2.Instrument(
		Instrument{Name: "foo", Kind: InstrumentKindCounter},
		allowed, false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err2)
	require.Len(t, got2, 1)

	got2[0](t.Context(), 1, attribute.NewSet(attribute.String("k1", "v1"), attribute.String("k2", "v2")))
	var data2 metricdata.ResourceMetrics
	err2 = r2.Collect(t.Context(), &data2)
	require.NoError(t, err2)
	require.Len(t, data2.ScopeMetrics, 1)
	require.Len(t, data2.ScopeMetrics[0].Metrics, 1)
	sum2, ok2 := data2.ScopeMetrics[0].Metrics[0].Data.(metricdata.Sum[int64])
	require.True(t, ok2)
	require.Len(t, sum2.DataPoints, 1)
	assert.Equal(t, attribute.NewSet(attribute.String("k2", "v2")), sum2.DataPoints[0].Attributes)
}

func TestViewMatchingModeComposableInvalidAggregationDirectView(t *testing.T) {
	// A custom View can return an invalid AggregationBase2ExponentialHistogram (MaxSize: 0)
	// without passing through NewView. In composable mode, it should be rejected and fall back
	// to preceding valid views or default aggregation, and measurement recording should work.
	invalidView := View(func(inst Instrument) (Stream, bool) {
		if inst.Name == "foo" {
			return Stream{
				Aggregation: AggregationBase2ExponentialHistogram{MaxSize: 0},
				Description: "direct view desc",
			}, true
		}
		return Stream{}, false
	})
	precedingView := NewView(
		Instrument{Name: "foo"},
		Stream{Aggregation: AggregationExplicitBucketHistogram{Boundaries: []float64{1, 5, 10}}},
	)

	r := NewManualReader()
	p := newPipeline(
		resource.Empty(),
		r,
		[]View{precedingView, invalidView},
		exemplar.AlwaysOffFilter,
		0,
		viewMatchingModeComposable,
	)
	r.register(p)
	var vc cache[string, instID]
	ins := newInserter[int64](p, &vc)
	got, err := ins.Instrument(
		Instrument{Name: "foo", Kind: InstrumentKindCounter},
		nil, false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)
	require.Len(t, got, 1)

	// Record a value to ensure aggregator operates correctly without underflow error.
	got[0](t.Context(), 3, *attribute.EmptySet())

	var data metricdata.ResourceMetrics
	err = r.Collect(t.Context(), &data)
	require.NoError(t, err)
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 1)
	m := data.ScopeMetrics[0].Metrics[0]
	assert.Equal(t, "direct view desc", m.Description)
	// Verify it fell back to ExplicitBucketHistogram from precedingView.
	_, ok := m.Data.(metricdata.Histogram[int64])
	assert.True(t, ok, "expected Histogram aggregation from preceding view")
}

func TestViewMatchingModeComposableCaseVariantTargetNames(t *testing.T) {
	views := []View{
		NewView(Instrument{Name: "foo"}, Stream{Name: "RENAMED", Description: "first desc"}),
		NewView(Instrument{Name: "foo"}, Stream{Name: "renamed", Description: "second desc", Unit: "ms"}),
	}

	r := NewManualReader()
	p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
	r.register(p)
	var vc cache[string, instID]
	ins := newInserter[int64](p, &vc)
	got, err := ins.Instrument(
		Instrument{Name: "foo", Kind: InstrumentKindCounter, Unit: "1", Description: "orig"},
		nil, false,
		DefaultAggregationSelector(InstrumentKindCounter),
	)
	require.NoError(t, err)
	assert.Len(t, got, 1)

	cached := vc.Lookup("renamed", func() instID { return instID{} })
	assert.Equal(t, "RENAMED", cached.Name, "first-seen spelling should be preserved")
	assert.Equal(t, "second desc", cached.Description, "last-wins description should apply")
	assert.Equal(t, "ms", cached.Unit, "last-wins unit should apply")

	// Verify single metric stream is collected with first-seen name casing
	got[0](t.Context(), 5, *attribute.EmptySet())
	var data metricdata.ResourceMetrics
	err = r.Collect(t.Context(), &data)
	require.NoError(t, err)
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 1)
	assert.Equal(t, "RENAMED", data.ScopeMetrics[0].Metrics[0].Name)
	assert.Equal(t, "second desc", data.ScopeMetrics[0].Metrics[0].Description)
	assert.Equal(t, "ms", data.ScopeMetrics[0].Metrics[0].Unit)
}

func TestViewMatchingModeComposableDirectViewZeroedFields(t *testing.T) {
	t.Run("DirectViewZerosDescriptionAndUnit", func(t *testing.T) {
		views := []View{
			NewView(Instrument{Name: "foo"}, Stream{Aggregation: AggregationSum{}}),
			View(func(inst Instrument) (Stream, bool) {
				if inst.Name == "foo" {
					return Stream{Name: inst.Name, Description: "", Unit: ""}, true
				}
				return Stream{}, false
			}),
		}

		r := NewManualReader()
		p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
		r.register(p)
		var vc cache[string, instID]
		ins := newInserter[int64](p, &vc)
		got, err := ins.Instrument(
			Instrument{Name: "foo", Kind: InstrumentKindCounter, Unit: "ms", Description: "original desc"},
			nil, false,
			DefaultAggregationSelector(InstrumentKindCounter),
		)
		require.NoError(t, err)
		require.Len(t, got, 1)

		got[0](t.Context(), 1, *attribute.EmptySet())
		var data metricdata.ResourceMetrics
		err = r.Collect(t.Context(), &data)
		require.NoError(t, err)
		require.Len(t, data.ScopeMetrics, 1)
		require.Len(t, data.ScopeMetrics[0].Metrics, 1)
		m := data.ScopeMetrics[0].Metrics[0]
		assert.Equal(t, "foo", m.Name)
		assert.Empty(t, m.Description, "direct view should explicitly clear description")
		assert.Empty(t, m.Unit, "direct view should explicitly clear unit")
	})

	t.Run("DirectViewUnsetNameJoinsInstrumentGroup", func(t *testing.T) {
		views := []View{
			View(func(inst Instrument) (Stream, bool) {
				if inst.Name == "foo" {
					return Stream{Name: "", Description: "updated desc", Unit: "1"}, true
				}
				return Stream{}, false
			}),
		}

		r := NewManualReader()
		p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
		r.register(p)
		var vc cache[string, instID]
		ins := newInserter[int64](p, &vc)
		got, err := ins.Instrument(
			Instrument{Name: "foo", Kind: InstrumentKindCounter, Unit: "ms", Description: "original desc"},
			nil, false,
			DefaultAggregationSelector(InstrumentKindCounter),
		)
		require.NoError(t, err)
		require.Len(t, got, 1)

		got[0](t.Context(), 1, *attribute.EmptySet())
		var data metricdata.ResourceMetrics
		err = r.Collect(t.Context(), &data)
		require.NoError(t, err)
		require.Len(t, data.ScopeMetrics, 1)
		require.Len(t, data.ScopeMetrics[0].Metrics, 1)
		m := data.ScopeMetrics[0].Metrics[0]
		assert.Equal(t, "foo", m.Name, "direct view with unset name should retain instrument name")
		assert.Equal(t, "updated desc", m.Description)
		assert.Equal(t, "1", m.Unit)
	})

	t.Run("SubsequentNewViewDoesNotRevertZeroedFieldsUnlessMaskSet", func(t *testing.T) {
		views := []View{
			// Direct view clears description and unit
			View(func(inst Instrument) (Stream, bool) {
				if inst.Name == "foo" {
					return Stream{Name: inst.Name, Description: "", Unit: ""}, true
				}
				return Stream{}, false
			}),
			// Subsequent NewView with no description/unit in mask should NOT restore instrument defaults
			NewView(
				Instrument{Name: "foo"},
				Stream{
					Aggregation: AggregationExplicitBucketHistogram{Boundaries: []float64{1, 5}},
				},
			),
		}

		r := NewManualReader()
		p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
		r.register(p)
		var vc cache[string, instID]
		ins := newInserter[int64](p, &vc)
		got, err := ins.Instrument(
			Instrument{Name: "foo", Kind: InstrumentKindCounter, Unit: "ms", Description: "original desc"},
			nil, false,
			DefaultAggregationSelector(InstrumentKindCounter),
		)
		require.NoError(t, err)
		require.Len(t, got, 1)

		got[0](t.Context(), 1, *attribute.EmptySet())
		var data metricdata.ResourceMetrics
		err = r.Collect(t.Context(), &data)
		require.NoError(t, err)
		require.Len(t, data.ScopeMetrics, 1)
		require.Len(t, data.ScopeMetrics[0].Metrics, 1)
		m := data.ScopeMetrics[0].Metrics[0]
		assert.Empty(t, m.Description, "subsequent NewView without description in mask should not restore default")
		assert.Empty(t, m.Unit, "subsequent NewView without unit in mask should not restore default")
	})

	t.Run("SubsequentNewViewExplicitMaskOverridesZeroedField", func(t *testing.T) {
		views := []View{
			// Direct view clears description
			View(func(inst Instrument) (Stream, bool) {
				if inst.Name == "foo" {
					return Stream{Name: inst.Name, Description: "", Unit: ""}, true
				}
				return Stream{}, false
			}),
			// Subsequent NewView explicitly sets Description in mask (last-wins)
			NewView(Instrument{Name: "foo"}, Stream{Description: "new explicit desc"}),
		}

		r := NewManualReader()
		p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
		r.register(p)
		var vc cache[string, instID]
		ins := newInserter[int64](p, &vc)
		got, err := ins.Instrument(
			Instrument{Name: "foo", Kind: InstrumentKindCounter, Unit: "ms", Description: "original desc"},
			nil, false,
			DefaultAggregationSelector(InstrumentKindCounter),
		)
		require.NoError(t, err)
		require.Len(t, got, 1)

		got[0](t.Context(), 1, *attribute.EmptySet())
		var data metricdata.ResourceMetrics
		err = r.Collect(t.Context(), &data)
		require.NoError(t, err)
		require.Len(t, data.ScopeMetrics, 1)
		require.Len(t, data.ScopeMetrics[0].Metrics, 1)
		m := data.ScopeMetrics[0].Metrics[0]
		assert.Equal(t, "new explicit desc", m.Description, "explicit NewView mask should override previous view")
		assert.Empty(t, m.Unit, "unit should remain zeroed from earlier direct view")
	})
}

func TestViewMatchingModeComposableEnabled(t *testing.T) {
	boolPtr := func(b bool) *bool { return &b }

	testcases := []struct {
		name      string
		optIn     bool
		views     []View
		wantCount int
		wantDesc  string
	}{
		{
			name:  "StandardInstrumentDisabledByView",
			optIn: false,
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{Description: "desc", enabled: boolPtr(false)}),
			},
			wantCount: 0,
		},
		{
			name:  "OptInInstrumentRemainsDisabledWhenViewLeavesEnabledNil",
			optIn: true,
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{Description: "desc"}),
			},
			wantCount: 0,
		},
		{
			name:  "OptInInstrumentEnabledByViewAndPreservedAcrossSubsequentView",
			optIn: true,
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{enabled: boolPtr(true)}),
				NewView(Instrument{Name: "foo"}, Stream{Description: "merged desc"}),
			},
			wantCount: 1,
			wantDesc:  "merged desc",
		},
		{
			name:  "EnabledLastWinsTrueThenFalseDisables",
			optIn: false,
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{enabled: boolPtr(true)}),
				NewView(Instrument{Name: "foo"}, Stream{enabled: boolPtr(false)}),
			},
			wantCount: 0,
		},
		{
			name:  "EnabledLastWinsFalseThenTrueEnables",
			optIn: false,
			views: []View{
				NewView(Instrument{Name: "foo"}, Stream{enabled: boolPtr(false)}),
				NewView(Instrument{Name: "foo"}, Stream{Description: "re-enabled", enabled: boolPtr(true)}),
			},
			wantCount: 1,
			wantDesc:  "re-enabled",
		},
	}

	for _, tt := range testcases {
		t.Run(tt.name, func(t *testing.T) {
			r := NewManualReader()
			p := newPipeline(resource.Empty(), r, tt.views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
			var vc cache[string, instID]
			ins := newInserter[int64](p, &vc)
			got, err := ins.Instrument(
				Instrument{Name: "foo", Kind: InstrumentKindCounter},
				nil, tt.optIn,
				DefaultAggregationSelector(InstrumentKindCounter),
			)
			require.NoError(t, err)
			assert.Len(t, got, tt.wantCount)
			if tt.wantDesc != "" {
				cached := vc.Lookup("foo", func() instID { return instID{} })
				assert.Equal(t, tt.wantDesc, cached.Description)
			}
		})
	}
}

func TestResolveAggregation(t *testing.T) {
	inst := Instrument{Name: "foo", Kind: InstrumentKindCounter}

	testcases := []struct {
		name    string
		streams []Stream
		want    Aggregation
	}{
		{
			name:    "NoAggregationReturnsNil",
			streams: []Stream{{Name: "foo"}, {Description: "desc"}},
			want:    nil,
		},
		{
			name: "LastValidAggregationWins",
			streams: []Stream{
				{Aggregation: AggregationSum{}},
				{Aggregation: AggregationExplicitBucketHistogram{Boundaries: []float64{1, 5}}},
			},
			want: AggregationExplicitBucketHistogram{Boundaries: []float64{1, 5}},
		},
		{
			name: "IncompatibleAggregationFallsBackToPrecedingValid",
			streams: []Stream{
				{Aggregation: AggregationSum{}},
				{Aggregation: AggregationLastValue{}},
			},
			want: AggregationSum{},
		},
		{
			name: "InvalidAggregationFallsBackToPrecedingValid",
			streams: []Stream{
				{Aggregation: AggregationSum{}},
				{Aggregation: AggregationBase2ExponentialHistogram{MaxSize: 0}},
			},
			want: AggregationSum{},
		},
		{
			name: "AllInvalidOrIncompatibleReturnsNil",
			streams: []Stream{
				{Aggregation: AggregationLastValue{}},
				{Aggregation: AggregationBase2ExponentialHistogram{MaxSize: 0}},
			},
			want: nil,
		},
	}

	for _, tt := range testcases {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, resolveAggregation(inst, tt.streams))
		})
	}
}

func TestViewMatchingModeComposableUnspecifiedStreamName(t *testing.T) {
	t.Run("EmptyAndInstrumentNameViewsMergeIntoDefaultStream", func(t *testing.T) {
		views := []View{
			// Direct view returning empty Name leaves stream name unspecified.
			View(func(inst Instrument) (Stream, bool) {
				if inst.Name == "foo" {
					return Stream{Name: "", Description: "desc from empty-name view", Unit: inst.Unit}, true
				}
				return Stream{}, false
			}),
			// Direct view returning instrument's own Name (even with different casing) leaves stream name unspecified,
			// and returning inst.Description leaves Description unspecified.
			View(func(inst Instrument) (Stream, bool) {
				if inst.Name == "foo" {
					return Stream{Name: "FOO", Description: inst.Description, Unit: "ms"}, true
				}
				return Stream{}, false
			}),
		}

		r := NewManualReader()
		p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
		r.register(p)
		var vc cache[string, instID]
		ins := newInserter[int64](p, &vc)
		got, err := ins.Instrument(
			Instrument{Name: "foo", Kind: InstrumentKindCounter, Description: "orig desc", Unit: "1"},
			nil, false,
			DefaultAggregationSelector(InstrumentKindCounter),
		)
		require.NoError(t, err)
		require.Len(t, got, 1)

		got[0](t.Context(), 1, *attribute.EmptySet())
		var data metricdata.ResourceMetrics
		err = r.Collect(t.Context(), &data)
		require.NoError(t, err)
		require.Len(t, data.ScopeMetrics, 1)
		require.Len(t, data.ScopeMetrics[0].Metrics, 1)
		m := data.ScopeMetrics[0].Metrics[0]
		assert.Equal(t, "foo", m.Name)
		assert.Equal(t, "desc from empty-name view", m.Description)
		assert.Equal(t, "ms", m.Unit)
	})

	t.Run("EmptyAndInstrumentNameViewsApplyAcrossRenamedStreamGroups", func(t *testing.T) {
		views := []View{
			NewView(Instrument{Name: "foo"}, Stream{Name: "foo_ms", Unit: "ms"}),
			NewView(Instrument{Name: "foo"}, Stream{Name: "foo_s", Unit: "s"}),
			// View returning instrument's own Name leaves stream name unspecified and applies to both groups.
			NewView(Instrument{Name: "foo"}, Stream{Description: "common desc"}),
			// Direct view returning empty Name leaves stream name unspecified and applies to both groups.
			View(func(inst Instrument) (Stream, bool) {
				if inst.Name == "foo" {
					return Stream{
						Name:            "",
						Description:     inst.Description,
						Unit:            inst.Unit,
						AttributeFilter: attribute.NewAllowKeysFilter("k1"),
					}, true
				}
				return Stream{}, false
			}),
		}

		r := NewManualReader()
		p := newPipeline(resource.Empty(), r, views, exemplar.AlwaysOffFilter, 0, viewMatchingModeComposable)
		r.register(p)
		var vc cache[string, instID]
		ins := newInserter[int64](p, &vc)
		got, err := ins.Instrument(
			Instrument{Name: "foo", Kind: InstrumentKindCounter, Description: "orig desc", Unit: "1"},
			nil, false,
			DefaultAggregationSelector(InstrumentKindCounter),
		)
		require.NoError(t, err)
		require.Len(t, got, 2)

		attrs := attribute.NewSet(attribute.String("k1", "v1"), attribute.String("k2", "v2"))
		for _, m := range got {
			m(t.Context(), 1, attrs)
		}

		var data metricdata.ResourceMetrics
		err = r.Collect(t.Context(), &data)
		require.NoError(t, err)
		require.Len(t, data.ScopeMetrics, 1)
		require.Len(t, data.ScopeMetrics[0].Metrics, 2)

		byName := make(map[string]metricdata.Metrics, 2)
		for _, m := range data.ScopeMetrics[0].Metrics {
			byName[m.Name] = m
		}
		require.Contains(t, byName, "foo_ms")
		require.Contains(t, byName, "foo_s")
		assert.NotContains(
			t,
			byName,
			"foo",
			"non-renaming views should not create an unrenamed stream when renaming views exist",
		)

		for name, wantUnit := range map[string]string{"foo_ms": "ms", "foo_s": "s"} {
			m := byName[name]
			assert.Equal(t, "common desc", m.Description)
			assert.Equal(t, wantUnit, m.Unit)
			sum, ok := m.Data.(metricdata.Sum[int64])
			require.True(t, ok)
			require.Len(t, sum.DataPoints, 1)
			assert.Equal(t, attribute.NewSet(attribute.String("k1", "v1")), sum.DataPoints[0].Attributes)
		}
	})
}
