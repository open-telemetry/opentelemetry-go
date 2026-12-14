// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr/testr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/internal/global"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
)

type readerTestSuite struct {
	suite.Suite

	Factory func(...ReaderOption) Reader
	Reader  Reader
}

func (ts *readerTestSuite) SetupSuite() {
	originalLogger := global.GetLogger()
	ts.T().Cleanup(func() {
		global.SetLogger(originalLogger)
	})

	otel.SetLogger(testr.New(ts.T()))
}

func (ts *readerTestSuite) TearDownTest() {
	// Ensure Reader is allowed attempt to clean up.
	_ = ts.Reader.Shutdown(context.Background())
}

func (ts *readerTestSuite) TestErrorForNotRegistered() {
	ts.Reader = ts.Factory()
	err := ts.Reader.Collect(context.Background(), &metricdata.ResourceMetrics{})
	ts.ErrorIs(err, ErrReaderNotRegistered)
}

func (ts *readerTestSuite) TestSDKProducer() {
	ts.Reader = ts.Factory()
	ts.Reader.register(testSDKProducer{})
	m := metricdata.ResourceMetrics{}
	err := ts.Reader.Collect(context.Background(), &m)
	ts.NoError(err)
	ts.Equal(testResourceMetricsA(), m)
}

func (ts *readerTestSuite) TestExternalProducer() {
	ts.Reader = ts.Factory(WithProducer(testExternalProducer{}))
	ts.Reader.register(testSDKProducer{})
	m := metricdata.ResourceMetrics{}
	err := ts.Reader.Collect(context.Background(), &m)
	ts.NoError(err)
	ts.Equal(testResourceMetricsAB(), m)
}

func (ts *readerTestSuite) TestMetricFilterExternalProducer() {
	ts.Reader = ts.Factory(
		WithProducer(testExternalProducer{}),
		testAggregationMetricFilter{
			testMetric: func(_ instrumentation.Scope, name string, _ uint8, _ string) int {
				if name == "fake scope data" {
					return metricFilterDrop
				}
				return metricFilterAccept
			},
		},
	)
	ts.Reader.register(testSDKProducer{})

	m := metricdata.ResourceMetrics{}
	err := ts.Reader.Collect(context.Background(), &m)
	ts.NoError(err)
	ts.Equal(testResourceMetricsA(), m)
}

func (ts *readerTestSuite) TestMetricFilterExternalProducerReusesSlices() {
	keep := attribute.NewSet(attribute.String("keep", "true"))
	drop := attribute.NewSet(attribute.String("keep", "false"))
	makeScopes := func() []metricdata.ScopeMetrics {
		return []metricdata.ScopeMetrics{
			{
				Scope:   instrumentation.Scope{Name: "drop-scope"},
				Metrics: []metricdata.Metrics{{Name: "drop"}},
			},
			{
				Scope: instrumentation.Scope{Name: "first"},
				Metrics: []metricdata.Metrics{
					{Name: "drop"},
					{Name: "partial", Data: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: drop, Value: 1},
						{Attributes: keep, Value: 2},
						{Attributes: drop, Value: 3},
					}}},
					{Name: "accept", Data: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: keep, Value: 4},
					}}},
				},
			},
			{
				Scope: instrumentation.Scope{Name: "second"},
				Metrics: []metricdata.Metrics{
					{Name: "drop"},
					{Name: "accept", Data: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: keep, Value: 5},
					}}},
				},
			},
		}
	}
	shared := makeScopes()
	ts.Reader = ts.Factory(
		WithProducer(testExternalProducer{produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
			return shared, nil
		}}),
		testAggregationMetricFilter{
			testMetric: func(_ instrumentation.Scope, name string, _ uint8, _ string) int {
				switch name {
				case "drop":
					return metricFilterDrop
				case "partial":
					return metricFilterAcceptPartial
				default:
					return metricFilterAccept
				}
			},
			testAttrs: func(_ instrumentation.Scope, _ string, _ uint8, _ string, attrs attribute.Set) int {
				if attrs.Equals(&keep) {
					return metricFilterAttrAccept
				}
				return metricFilterAttrDrop
			},
		},
	)
	ts.Reader.register(testSDKProducer{produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
		*rm = metricdata.ResourceMetrics{}
		return nil
	}})

	want := metricdata.ResourceMetrics{ScopeMetrics: []metricdata.ScopeMetrics{
		{
			Scope: instrumentation.Scope{Name: "first"},
			Metrics: []metricdata.Metrics{
				{Name: "partial", Data: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{
					{Attributes: keep, Value: 2},
				}}},
				{Name: "accept", Data: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{
					{Attributes: keep, Value: 4},
				}}},
			},
		},
		{
			Scope: instrumentation.Scope{Name: "second"},
			Metrics: []metricdata.Metrics{
				{Name: "accept", Data: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{
					{Attributes: keep, Value: 5},
				}}},
			},
		},
	}}
	ctx := context.Background()
	for range 2 {
		var got metricdata.ResourceMetrics
		ts.Require().NoError(ts.Reader.Collect(ctx, &got))
		ts.Equal(want, got)
		ts.Equal(makeScopes(), shared)
	}
}

func (ts *readerTestSuite) TestMetricFilterExternalProducerReusedResourceMetrics() {
	ctx := ts.T().Context()
	accepted := []metricdata.DataPoint[int64]{{Value: 42}}
	dropped := []metricdata.DataPoint[int64]{{Value: 99}}
	cached := []metricdata.ScopeMetrics{{
		Scope: instrumentation.Scope{Name: "external"},
		Metrics: []metricdata.Metrics{
			{Name: "external.accepted", Data: metricdata.Sum[int64]{DataPoints: accepted}},
			{Name: "external.dropped", Data: metricdata.Sum[int64]{DataPoints: dropped}},
		},
	}}
	ts.Reader = ts.Factory(
		WithProducer(testExternalProducer{produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
			ts.Equal(int64(42), accepted[0].Value, "SDK collection overwrote the accepted sum")
			ts.Equal(int64(99), dropped[0].Value, "SDK collection overwrote the dropped sum")
			return cached, nil
		}}),
		testAggregationMetricFilter{testMetric: func(scope instrumentation.Scope, name string, _ uint8, _ string) int {
			if scope.Name == "external" && name == "external.accepted" {
				return metricFilterAccept
			}
			return metricFilterDrop
		}},
	)
	mp := NewMeterProvider(WithReader(ts.Reader))
	meter := mp.Meter("sdk")
	counter, err := meter.Int64Counter("sdk.first")
	ts.Require().NoError(err)
	counter.Add(ctx, 7)
	counter, err = meter.Int64Counter("sdk.second")
	ts.Require().NoError(err)
	counter.Add(ctx, 11)

	var rm metricdata.ResourceMetrics
	for range 2 {
		ts.Require().NoError(ts.Reader.Collect(ctx, &rm))
		ts.Require().Len(rm.ScopeMetrics, 1)
		ts.Equal(cached[0].Scope, rm.ScopeMetrics[0].Scope)
		ts.Equal(cached[0].Metrics[:1], rm.ScopeMetrics[0].Metrics)
	}
}

func TestNilMetricFilterPassThrough(t *testing.T) {
	ctx := t.Context()

	t.Run("SDK producer", func(t *testing.T) {
		for _, produceErr := range []error{nil, assert.AnError} {
			want := testResourceMetricsA()
			produce := wrapProduce(func(_ context.Context, rm *metricdata.ResourceMetrics) error {
				*rm = want
				return produceErr
			}, nil)

			var got metricdata.ResourceMetrics
			err := produce(ctx, &got)
			assert.Equal(t, want, got)
			assert.Equal(t, produceErr, err)
		}
	})

	t.Run("external producer", func(t *testing.T) {
		for _, produceErr := range []error{nil, assert.AnError} {
			want := []metricdata.ScopeMetrics{testScopeMetricsB()}
			producer := filteringProducer{inner: testExternalProducer{
				produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
					return want, produceErr
				},
			}}

			got, err := producer.Produce(ctx)
			assert.Equal(t, want, got)
			if assert.Len(t, got, len(want)) {
				assert.Same(t, &want[0], &got[0])
			}
			assert.Equal(t, produceErr, err)
		}
	})
}

func (ts *readerTestSuite) TestNilProducer() {
	ts.Reader = ts.Factory(WithProducer(nil))
	ts.Reader.register(testSDKProducer{})
	var m metricdata.ResourceMetrics
	ts.Require().NoError(ts.Reader.Collect(context.Background(), &m))
	ts.Equal(testResourceMetricsA(), m)
}

func (ts *readerTestSuite) TestNilProducerPreservesExternalProducerOrder() {
	ts.Reader = ts.Factory(
		WithProducer(testExternalProducer{}),
		WithProducer(nil),
		WithProducer(testExternalProducer{produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
			return []metricdata.ScopeMetrics{testScopeMetricsA()}, nil
		}}),
	)
	ts.Reader.register(testSDKProducer{})
	var m metricdata.ResourceMetrics
	ts.Require().NoError(ts.Reader.Collect(context.Background(), &m))
	ts.Equal(metricdata.ResourceMetrics{
		Resource:     testResourceMetricsA().Resource,
		ScopeMetrics: []metricdata.ScopeMetrics{testScopeMetricsA(), testScopeMetricsB(), testScopeMetricsA()},
	}, m)
}

func (ts *readerTestSuite) TestNilCardinalityLimitSelector() {
	ts.Reader = ts.Factory(WithCardinalityLimitSelector(nil))
	limit, fallback := ts.Reader.cardinalityLimit(InstrumentKindCounter)
	ts.Zero(limit)
	ts.True(fallback)
}

func (ts *readerTestSuite) TestNilCardinalityLimitSelectorPreservesPrevious() {
	ts.Reader = ts.Factory(
		WithCardinalityLimitSelector(func(InstrumentKind) (int, bool) { return 5, false }),
		WithCardinalityLimitSelector(nil),
	)
	limit, fallback := ts.Reader.cardinalityLimit(InstrumentKindCounter)
	ts.Equal(5, limit)
	ts.False(fallback)
}

func (ts *readerTestSuite) TestCollectAfterShutdown() {
	ts.Reader = ts.Factory(WithProducer(testExternalProducer{}))
	ctx := context.Background()
	ts.Reader.register(testSDKProducer{})
	ts.Require().NoError(ts.Reader.Shutdown(ctx))

	m := metricdata.ResourceMetrics{}
	err := ts.Reader.Collect(ctx, &m)
	ts.ErrorIs(err, ErrReaderShutdown)
	ts.Equal(metricdata.ResourceMetrics{}, m)
}

func (ts *readerTestSuite) TestShutdownTwice() {
	ts.Reader = ts.Factory(WithProducer(testExternalProducer{}))
	ctx := context.Background()
	ts.Reader.register(testSDKProducer{})
	ts.Require().NoError(ts.Reader.Shutdown(ctx))
	ts.ErrorIs(ts.Reader.Shutdown(ctx), ErrReaderShutdown)
}

func (ts *readerTestSuite) TestMultipleRegister() {
	ts.Reader = ts.Factory()
	p0 := testSDKProducer{
		produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
			// Differentiate this producer from the second by returning an
			// error.
			*rm = testResourceMetricsA()
			return assert.AnError
		},
	}
	p1 := testSDKProducer{}

	ts.Reader.register(p0)
	// This should be ignored.
	ts.Reader.register(p1)

	err := ts.Reader.Collect(context.Background(), &metricdata.ResourceMetrics{})
	ts.Equal(assert.AnError, err)
}

func (ts *readerTestSuite) TestExternalProducerPartialSuccess() {
	ts.Reader = ts.Factory(
		WithProducer(testExternalProducer{
			produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
				return []metricdata.ScopeMetrics{}, assert.AnError
			},
		}),
		WithProducer(testExternalProducer{
			produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
				return []metricdata.ScopeMetrics{testScopeMetricsB()}, nil
			},
		}),
	)
	ts.Reader.register(testSDKProducer{})

	m := metricdata.ResourceMetrics{}
	err := ts.Reader.Collect(context.Background(), &m)
	ts.ErrorIs(err, assert.AnError)
	ts.Equal(testResourceMetricsAB(), m)
}

func (ts *readerTestSuite) TestSDKFailureBlocksExternalProducer() {
	ts.Reader = ts.Factory(WithProducer(testExternalProducer{}))
	ts.Reader.register(testSDKProducer{
		produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
			*rm = metricdata.ResourceMetrics{}
			return assert.AnError
		},
	})

	m := metricdata.ResourceMetrics{}
	err := ts.Reader.Collect(context.Background(), &m)
	ts.Equal(assert.AnError, err)
	ts.Equal(metricdata.ResourceMetrics{}, m)
}

func (ts *readerTestSuite) TestMethodConcurrentSafe() {
	ts.Reader = ts.Factory(WithProducer(testExternalProducer{}))
	// Requires the race-detector (a default test option for the project).

	// All reader methods should be concurrent-safe.
	ts.Reader.register(testSDKProducer{})
	ctx := context.Background()

	var wg sync.WaitGroup
	const threads = 2
	for range threads {
		wg.Go(func() {
			_ = ts.Reader.temporality(InstrumentKindCounter)
		})

		wg.Go(func() {
			_ = ts.Reader.aggregation(InstrumentKindCounter)
		})

		wg.Go(func() {
			_ = ts.Reader.Collect(ctx, &metricdata.ResourceMetrics{})
		})

		if f, ok := ts.Reader.(interface{ ForceFlush(context.Context) error }); ok {
			wg.Go(func() {
				_ = f.ForceFlush(ctx)
			})
		}

		wg.Go(func() {
			_ = ts.Reader.Shutdown(ctx)
		})
	}
	wg.Wait()
}

func (ts *readerTestSuite) TestShutdownBeforeRegister() {
	ts.Reader = ts.Factory(WithProducer(testExternalProducer{}))
	ctx := context.Background()
	ts.Require().NoError(ts.Reader.Shutdown(ctx))
	// Registering after shutdown should not revert the shutdown.
	ts.Reader.register(testSDKProducer{})

	m := metricdata.ResourceMetrics{}
	err := ts.Reader.Collect(ctx, &m)
	ts.ErrorIs(err, ErrReaderShutdown)
	ts.Equal(metricdata.ResourceMetrics{}, m)
}

func (ts *readerTestSuite) TestCollectNilResourceMetricError() {
	ts.Reader = ts.Factory()
	ctx := context.Background()
	ts.Error(ts.Reader.Collect(ctx, nil))
}

var nowForMetrics = time.Now()

func testScopeMetricsA() metricdata.ScopeMetrics {
	return metricdata.ScopeMetrics{
		Scope: instrumentation.Scope{Name: "sdk/metric/test/reader"},
		Metrics: []metricdata.Metrics{{
			Name:        "fake data",
			Description: "Data used to test a reader",
			Unit:        "1",
			Data: metricdata.Sum[int64]{
				Temporality: metricdata.CumulativeTemporality,
				IsMonotonic: true,
				DataPoints: []metricdata.DataPoint[int64]{{
					Attributes: attribute.NewSet(attribute.String("user", "alice")),
					StartTime:  nowForMetrics,
					Time:       nowForMetrics.Add(time.Second),
					Value:      -1,
				}},
			},
		}},
	}
}

func testScopeMetricsB() metricdata.ScopeMetrics {
	return metricdata.ScopeMetrics{
		Scope: instrumentation.Scope{Name: "sdk/metric/test/reader/external"},
		Metrics: []metricdata.Metrics{{
			Name:        "fake scope data",
			Description: "Data used to test a Producer reader",
			Unit:        "ms",
			Data: metricdata.Gauge[int64]{
				DataPoints: []metricdata.DataPoint[int64]{{
					Attributes: attribute.NewSet(attribute.String("user", "ben")),
					StartTime:  nowForMetrics,
					Time:       nowForMetrics.Add(time.Second),
					Value:      10,
				}},
			},
		}},
	}
}

func testResourceMetricsA() metricdata.ResourceMetrics {
	return metricdata.ResourceMetrics{
		Resource:     resource.NewSchemaless(attribute.String("test", "Reader")),
		ScopeMetrics: []metricdata.ScopeMetrics{testScopeMetricsA()},
	}
}

func testResourceMetricsAB() metricdata.ResourceMetrics {
	return metricdata.ResourceMetrics{
		Resource:     resource.NewSchemaless(attribute.String("test", "Reader")),
		ScopeMetrics: []metricdata.ScopeMetrics{testScopeMetricsA(), testScopeMetricsB()},
	}
}

type testSDKProducer struct {
	produceFunc func(context.Context, *metricdata.ResourceMetrics) error
}

var prebuiltTestResourceMetricsA = testResourceMetricsA()

func (p testSDKProducer) produce(ctx context.Context, rm *metricdata.ResourceMetrics) error {
	if p.produceFunc != nil {
		return p.produceFunc(ctx, rm)
	}
	*rm = prebuiltTestResourceMetricsA
	return nil
}

type testExternalProducer struct {
	produceFunc func(context.Context) ([]metricdata.ScopeMetrics, error)
}

func (p testExternalProducer) Produce(ctx context.Context) ([]metricdata.ScopeMetrics, error) {
	if p.produceFunc != nil {
		return p.produceFunc(ctx)
	}
	return []metricdata.ScopeMetrics{testScopeMetricsB()}, nil
}

func benchReaderCollectFunc(r Reader) func(b *testing.B) {
	r.register(testSDKProducer{})

	// Store benchmark results in a closure to prevent the compiler from
	// inlining and skipping the function.
	var (
		collectedMetrics metricdata.ResourceMetrics
		err              error
	)
	expectedMetrics := testResourceMetricsA()

	return func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()

		for n := 0; n < b.N; n++ {
			err = r.Collect(b.Context(), &collectedMetrics)
			assert.Equalf(
				b,
				expectedMetrics,
				collectedMetrics,
				"unexpected Collect response: (%#v, %v)",
				collectedMetrics,
				err,
			)
		}
	}
}

func TestDefaultAggregationSelector(t *testing.T) {
	var undefinedInstrument InstrumentKind
	assert.Panics(t, func() { DefaultAggregationSelector(undefinedInstrument) })

	iKinds := []InstrumentKind{
		InstrumentKindCounter,
		InstrumentKindUpDownCounter,
		InstrumentKindHistogram,
		InstrumentKindGauge,
		InstrumentKindObservableCounter,
		InstrumentKindObservableUpDownCounter,
		InstrumentKindObservableGauge,
	}

	for _, ik := range iKinds {
		assert.NoError(t, DefaultAggregationSelector(ik).err(), "%+v", ik)
	}
}

func TestDefaultTemporalitySelector(t *testing.T) {
	var undefinedInstrument InstrumentKind
	for _, ik := range []InstrumentKind{
		undefinedInstrument,
		InstrumentKindCounter,
		InstrumentKindUpDownCounter,
		InstrumentKindHistogram,
		InstrumentKindGauge,
		InstrumentKindObservableCounter,
		InstrumentKindObservableUpDownCounter,
		InstrumentKindObservableGauge,
	} {
		assert.Equal(t, metricdata.CumulativeTemporality, DefaultTemporalitySelector(ik))
	}
}

func TestCumulativeTemporalitySelector(t *testing.T) {
	var undefinedInstrument InstrumentKind
	for _, ik := range []InstrumentKind{
		undefinedInstrument,
		InstrumentKindCounter,
		InstrumentKindUpDownCounter,
		InstrumentKindHistogram,
		InstrumentKindGauge,
		InstrumentKindObservableCounter,
		InstrumentKindObservableUpDownCounter,
		InstrumentKindObservableGauge,
	} {
		assert.Equal(t, metricdata.CumulativeTemporality, CumulativeTemporalitySelector(ik))
	}
}

func TestDeltaTemporalitySelector(t *testing.T) {
	var undefinedInstrument InstrumentKind
	for _, ik := range []InstrumentKind{
		InstrumentKindCounter,
		InstrumentKindHistogram,
		InstrumentKindObservableCounter,
	} {
		assert.Equal(t, metricdata.DeltaTemporality, DeltaTemporalitySelector(ik))
	}

	for _, ik := range []InstrumentKind{
		undefinedInstrument,
		InstrumentKindGauge,
		InstrumentKindObservableGauge,
		InstrumentKindObservableUpDownCounter,
		InstrumentKindUpDownCounter,
	} {
		assert.Equal(t, metricdata.CumulativeTemporality, DeltaTemporalitySelector(ik))
	}
}

func TestLowMemoryTemporalitySelector(t *testing.T) {
	var undefinedInstrument InstrumentKind
	for _, ik := range []InstrumentKind{
		InstrumentKindCounter,
		InstrumentKindHistogram,
	} {
		assert.Equal(t, metricdata.DeltaTemporality, LowMemoryTemporalitySelector(ik))
	}

	for _, ik := range []InstrumentKind{
		undefinedInstrument,
		InstrumentKindGauge,
		InstrumentKindObservableCounter,
		InstrumentKindObservableGauge,
		InstrumentKindObservableUpDownCounter,
		InstrumentKindUpDownCounter,
	} {
		assert.Equal(t, metricdata.CumulativeTemporality, LowMemoryTemporalitySelector(ik))
	}
}

type notComparable [0]func() // nolint:unused  // non-comparable type itself is used.

type noCompareReader struct {
	notComparable // nolint:unused  // non-comparable type itself is used.
	Reader
}

func TestReadersNotRequiredToBeComparable(t *testing.T) {
	r := noCompareReader{Reader: NewManualReader()}
	assert.NotPanics(t, func() { _ = NewMeterProvider(WithReader(r)) })
}

func TestExperimentalReaderOptionDoesNotPanic(t *testing.T) {
	opt := experimentalReaderOption{}

	assert.NotPanics(t, func() { _ = NewManualReader(opt) })
	assert.NotPanics(t, func() { _ = NewPeriodicReader(testExporter{}, opt) })
}
