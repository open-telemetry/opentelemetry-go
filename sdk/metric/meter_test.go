// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/go-logr/logr/testr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/x"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest"
	"go.opentelemetry.io/otel/sdk/resource"
)

// A meter should be able to make instruments concurrently.
func TestMeterInstrumentConcurrentSafe(*testing.T) {
	wg := &sync.WaitGroup{}
	wg.Add(12)

	m := NewMeterProvider().Meter("inst-concurrency")

	go func() {
		_, _ = m.Float64ObservableCounter("AFCounter")
		wg.Done()
	}()
	go func() {
		_, _ = m.Float64ObservableUpDownCounter("AFUpDownCounter")
		wg.Done()
	}()
	go func() {
		_, _ = m.Float64ObservableGauge("AFGauge")
		wg.Done()
	}()
	go func() {
		_, _ = m.Int64ObservableCounter("AICounter")
		wg.Done()
	}()
	go func() {
		_, _ = m.Int64ObservableUpDownCounter("AIUpDownCounter")
		wg.Done()
	}()
	go func() {
		_, _ = m.Int64ObservableGauge("AIGauge")
		wg.Done()
	}()
	go func() {
		_, _ = m.Float64Counter("SFCounter")
		wg.Done()
	}()
	go func() {
		_, _ = m.Float64UpDownCounter("SFUpDownCounter")
		wg.Done()
	}()
	go func() {
		_, _ = m.Float64Histogram("SFHistogram")
		wg.Done()
	}()
	go func() {
		_, _ = m.Int64Counter("SICounter")
		wg.Done()
	}()
	go func() {
		_, _ = m.Int64UpDownCounter("SIUpDownCounter")
		wg.Done()
	}()
	go func() {
		_, _ = m.Int64Histogram("SIHistogram")
		wg.Done()
	}()

	wg.Wait()
}

func TestMapDeduplication(t *testing.T) {
	t.Setenv(envVarResourceAttributes, "")

	dup := attribute.Map(
		"map",
		attribute.String("key", "first"),
		attribute.String("key", "second"),
	)
	dedup := attribute.Map("map", attribute.String("key", "second"))
	res := resource.NewSchemaless(dup)

	reader := NewManualReader()
	mp := NewMeterProvider(WithReader(reader), WithResource(res))
	meter := mp.Meter("scope", metric.WithInstrumentationAttributes(dup))
	counter, err := meter.Int64Counter("counter")
	require.NoError(t, err)

	counter.Add(t.Context(), 1, metric.WithAttributes(dup))

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &rm))

	assert.Equal(t, []attribute.KeyValue{dedup}, rm.Resource.Attributes())
	require.Len(t, rm.ScopeMetrics, 1)
	assert.Equal(t, attribute.NewSet(dedup), rm.ScopeMetrics[0].Scope.Attributes)
	require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
	sum, ok := rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Sum[int64])
	require.True(t, ok)
	require.Len(t, sum.DataPoints, 1)
	assert.Equal(t, attribute.NewSet(dedup), sum.DataPoints[0].Attributes)
}

var emptyCallback metric.Callback = func(context.Context, metric.Observer) error { return nil }

// A Meter Should be able register Callbacks Concurrently.
func TestMeterCallbackCreationConcurrency(*testing.T) {
	wg := &sync.WaitGroup{}
	wg.Add(2)

	m := NewMeterProvider().Meter("callback-concurrency")

	go func() {
		_, _ = m.RegisterCallback(emptyCallback)
		wg.Done()
	}()
	go func() {
		_, _ = m.RegisterCallback(emptyCallback)
		wg.Done()
	}()
	wg.Wait()
}

func TestNoopCallbackUnregisterConcurrency(t *testing.T) {
	m := NewMeterProvider().Meter("noop-unregister-concurrency")
	reg, err := m.RegisterCallback(emptyCallback)
	require.NoError(t, err)

	wg := &sync.WaitGroup{}
	wg.Add(2)
	go func() {
		_ = reg.Unregister()
		wg.Done()
	}()
	go func() {
		_ = reg.Unregister()
		wg.Done()
	}()
	wg.Wait()
}

func TestCallbackUnregisterConcurrency(t *testing.T) {
	reader := NewManualReader()
	provider := NewMeterProvider(WithReader(reader))
	meter := provider.Meter("unregister-concurrency")

	actr, err := meter.Float64ObservableCounter("counter")
	require.NoError(t, err)

	ag, err := meter.Int64ObservableGauge("gauge")
	require.NoError(t, err)

	regCtr, err := meter.RegisterCallback(emptyCallback, actr)
	require.NoError(t, err)

	regG, err := meter.RegisterCallback(emptyCallback, ag)
	require.NoError(t, err)

	wg := &sync.WaitGroup{}
	wg.Add(2)
	go func() {
		_ = regCtr.Unregister()
		_ = regG.Unregister()
		wg.Done()
	}()
	go func() {
		_ = regCtr.Unregister()
		_ = regG.Unregister()
		wg.Done()
	}()
	wg.Wait()
}

func TestMeterNilCallbackOptions(t *testing.T) {
	reader := NewManualReader()
	provider := NewMeterProvider(WithReader(reader), WithResource(resource.Empty()))
	t.Cleanup(func() { assert.NoError(t, provider.Shutdown(t.Context())) })
	m := provider.Meter("nil-callback")

	_, err := m.Int64ObservableCounter("int64.counter",
		metric.WithInt64Callback(func(_ context.Context, observer metric.Int64Observer) error {
			observer.Observe(1)
			return nil
		}),
		metric.WithInt64Callback(nil),
	)
	require.NoError(t, err)
	_, err = m.Float64ObservableCounter("float64.counter",
		metric.WithFloat64Callback(func(_ context.Context, observer metric.Float64Observer) error {
			observer.Observe(2)
			return nil
		}),
		metric.WithFloat64Callback(nil),
	)
	require.NoError(t, err)

	var got metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &got))
	metricdatatest.AssertEqual(t, metricdata.ResourceMetrics{
		Resource: resource.Empty(),
		ScopeMetrics: []metricdata.ScopeMetrics{{
			Scope: instrumentation.Scope{Name: "nil-callback"},
			Metrics: []metricdata.Metrics{
				{
					Name: "int64.counter",
					Data: metricdata.Sum[int64]{
						Temporality: metricdata.CumulativeTemporality,
						IsMonotonic: true,
						DataPoints:  []metricdata.DataPoint[int64]{{Value: 1}},
					},
				},
				{
					Name: "float64.counter",
					Data: metricdata.Sum[float64]{
						Temporality: metricdata.CumulativeTemporality,
						IsMonotonic: true,
						DataPoints:  []metricdata.DataPoint[float64]{{Value: 2}},
					},
				},
			},
		}},
	}, got, metricdatatest.IgnoreTimestamp())
}

func TestRegisterNilCallback(t *testing.T) {
	reader := NewManualReader()
	provider := NewMeterProvider(WithReader(reader), WithResource(resource.Empty()))
	t.Cleanup(func() { assert.NoError(t, provider.Shutdown(t.Context())) })
	m := provider.Meter("nil-callback")
	counter, err := m.Int64ObservableCounter("counter")
	require.NoError(t, err)

	valid, err := m.RegisterCallback(func(_ context.Context, observer metric.Observer) error {
		observer.ObserveInt64(counter, 7)
		return nil
	}, counter)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, valid.Unregister()) })

	registration, err := m.RegisterCallback(nil, counter)
	require.NoError(t, err)
	require.NotNil(t, registration)

	var got metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &got))
	metricdatatest.AssertEqual(t, metricdata.ResourceMetrics{
		Resource: resource.Empty(),
		ScopeMetrics: []metricdata.ScopeMetrics{{
			Scope: instrumentation.Scope{Name: "nil-callback"},
			Metrics: []metricdata.Metrics{{
				Name: "counter",
				Data: metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints:  []metricdata.DataPoint[int64]{{Value: 7}},
				},
			}},
		}},
	}, got, metricdatatest.IgnoreTimestamp())
	require.NoError(t, registration.Unregister())
	assert.NoError(t, registration.Unregister())
}

// Instruments should produce correct ResourceMetrics.
func TestMeterCreatesInstruments(t *testing.T) {
	// The synchronous measurement methods must ignore the context cancellation.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	alice := attribute.NewSet(
		attribute.String("name", "Alice"),
		attribute.Bool("admin", true),
	)
	optAlice := metric.WithAttributeSet(alice)

	bob := attribute.NewSet(
		attribute.String("name", "Bob"),
		attribute.Bool("admin", false),
	)
	optBob := metric.WithAttributeSet(bob)

	testCases := []struct {
		name string
		fn   func(*testing.T, metric.Meter)
		want metricdata.Metrics
	}{
		{
			name: "ObservableInt64Count",
			fn: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Int64ObservableCounter(
					"aint",
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(4, optAlice)
						return nil
					}),
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(5, optBob)
						return nil
					}),
				)
				assert.NoError(t, err)
				_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveInt64(ctr, 3)
					return nil
				}, ctr)
				assert.NoError(t, err)
			},
			want: metricdata.Metrics{
				Name: "aint",
				Data: metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: alice, Value: 4},
						{Attributes: bob, Value: 5},
						{Value: 3},
					},
				},
			},
		},
		{
			name: "ObservableInt64UpDownCount",
			fn: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Int64ObservableUpDownCounter(
					"aint",
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(4, optAlice)
						return nil
					}),
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(5, optBob)
						return nil
					}),
				)
				assert.NoError(t, err)
				_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveInt64(ctr, 11)
					return nil
				}, ctr)
				assert.NoError(t, err)
			},
			want: metricdata.Metrics{
				Name: "aint",
				Data: metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: false,
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: alice, Value: 4},
						{Attributes: bob, Value: 5},
						{Value: 11},
					},
				},
			},
		},
		{
			name: "ObservableInt64Gauge",
			fn: func(t *testing.T, m metric.Meter) {
				gauge, err := m.Int64ObservableGauge(
					"agauge",
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(4, optAlice)
						return nil
					}),
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(5, optBob)
						return nil
					}),
				)
				assert.NoError(t, err)
				_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveInt64(gauge, 11)
					return nil
				}, gauge)
				assert.NoError(t, err)
			},
			want: metricdata.Metrics{
				Name: "agauge",
				Data: metricdata.Gauge[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: alice, Value: 4},
						{Attributes: bob, Value: 5},
						{Value: 11},
					},
				},
			},
		},
		{
			name: "ObservableFloat64Count",
			fn: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Float64ObservableCounter(
					"afloat",
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(4, optAlice)
						return nil
					}),
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(5, optBob)
						return nil
					}),
				)
				assert.NoError(t, err)
				_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveFloat64(ctr, 3)
					return nil
				}, ctr)
				assert.NoError(t, err)
			},
			want: metricdata.Metrics{
				Name: "afloat",
				Data: metricdata.Sum[float64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints: []metricdata.DataPoint[float64]{
						{Attributes: alice, Value: 4},
						{Attributes: bob, Value: 5},
						{Value: 3},
					},
				},
			},
		},
		{
			name: "ObservableFloat64UpDownCount",
			fn: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Float64ObservableUpDownCounter(
					"afloat",
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(4, optAlice)
						return nil
					}),
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(5, optBob)
						return nil
					}),
				)
				assert.NoError(t, err)
				_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveFloat64(ctr, 11)
					return nil
				}, ctr)
				assert.NoError(t, err)
			},
			want: metricdata.Metrics{
				Name: "afloat",
				Data: metricdata.Sum[float64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: false,
					DataPoints: []metricdata.DataPoint[float64]{
						{Attributes: alice, Value: 4},
						{Attributes: bob, Value: 5},
						{Value: 11},
					},
				},
			},
		},
		{
			name: "ObservableFloat64Gauge",
			fn: func(t *testing.T, m metric.Meter) {
				gauge, err := m.Float64ObservableGauge(
					"agauge",
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(4, optAlice)
						return nil
					}),
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(5, optBob)
						return nil
					}),
				)
				assert.NoError(t, err)
				_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveFloat64(gauge, 11)
					return nil
				}, gauge)
				assert.NoError(t, err)
			},
			want: metricdata.Metrics{
				Name: "agauge",
				Data: metricdata.Gauge[float64]{
					DataPoints: []metricdata.DataPoint[float64]{
						{Attributes: alice, Value: 4},
						{Attributes: bob, Value: 5},
						{Value: 11},
					},
				},
			},
		},

		{
			name: "SyncInt64Count",
			fn: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Int64Counter("sint")
				assert.NoError(t, err)

				assert.True(t, ctr.Enabled(t.Context()))
				ctr.Add(ctx, 3)
			},
			want: metricdata.Metrics{
				Name: "sint",
				Data: metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints: []metricdata.DataPoint[int64]{
						{Value: 3},
					},
				},
			},
		},
		{
			name: "SyncInt64UpDownCount",
			fn: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Int64UpDownCounter("sint")
				assert.NoError(t, err)

				assert.True(t, ctr.Enabled(t.Context()))
				ctr.Add(ctx, 11)
			},
			want: metricdata.Metrics{
				Name: "sint",
				Data: metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: false,
					DataPoints: []metricdata.DataPoint[int64]{
						{Value: 11},
					},
				},
			},
		},
		{
			name: "SyncInt64Histogram",
			fn: func(t *testing.T, m metric.Meter) {
				histo, err := m.Int64Histogram("histogram")
				assert.NoError(t, err)

				histo.Record(ctx, 7)
			},
			want: metricdata.Metrics{
				Name: "histogram",
				Data: metricdata.Histogram[int64]{
					Temporality: metricdata.CumulativeTemporality,
					DataPoints: []metricdata.HistogramDataPoint[int64]{
						{
							Attributes: attribute.Set{},
							Count:      1,
							Bounds: []float64{
								0, 5, 10, 25, 50, 75, 100, 250, 500,
								750, 1000, 2500, 5000, 7500, 10000,
							},
							BucketCounts: []uint64{0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
							Min:          metricdata.NewExtrema[int64](7),
							Max:          metricdata.NewExtrema[int64](7),
							Sum:          7,
						},
					},
				},
			},
		},
		{
			name: "SyncFloat64Count",
			fn: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Float64Counter("sfloat")
				assert.NoError(t, err)

				assert.True(t, ctr.Enabled(t.Context()))
				ctr.Add(ctx, 3)
			},
			want: metricdata.Metrics{
				Name: "sfloat",
				Data: metricdata.Sum[float64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints: []metricdata.DataPoint[float64]{
						{Value: 3},
					},
				},
			},
		},
		{
			name: "SyncFloat64UpDownCount",
			fn: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Float64UpDownCounter("sfloat")
				assert.NoError(t, err)

				assert.True(t, ctr.Enabled(t.Context()))
				ctr.Add(ctx, 11)
			},
			want: metricdata.Metrics{
				Name: "sfloat",
				Data: metricdata.Sum[float64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: false,
					DataPoints: []metricdata.DataPoint[float64]{
						{Value: 11},
					},
				},
			},
		},
		{
			name: "SyncFloat64Histogram",
			fn: func(t *testing.T, m metric.Meter) {
				histo, err := m.Float64Histogram("histogram")
				assert.NoError(t, err)

				histo.Record(ctx, 7)
			},
			want: metricdata.Metrics{
				Name: "histogram",
				Data: metricdata.Histogram[float64]{
					Temporality: metricdata.CumulativeTemporality,
					DataPoints: []metricdata.HistogramDataPoint[float64]{
						{
							Attributes: attribute.Set{},
							Count:      1,
							Bounds: []float64{
								0, 5, 10, 25, 50, 75, 100, 250, 500,
								750, 1000, 2500, 5000, 7500, 10000,
							},
							BucketCounts: []uint64{0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
							Min:          metricdata.NewExtrema[float64](7.),
							Max:          metricdata.NewExtrema[float64](7.),
							Sum:          7.0,
						},
					},
				},
			},
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			rdr := NewManualReader()
			m := NewMeterProvider(WithReader(rdr)).Meter("testInstruments")

			tt.fn(t, m)

			rm := metricdata.ResourceMetrics{}
			err := rdr.Collect(t.Context(), &rm)
			assert.NoError(t, err)

			require.Len(t, rm.ScopeMetrics, 1)
			sm := rm.ScopeMetrics[0]
			require.Len(t, sm.Metrics, 1)
			got := sm.Metrics[0]
			metricdatatest.AssertEqual(t, tt.want, got, metricdatatest.IgnoreTimestamp())
		})
	}
}

func TestMeterWithDropView(t *testing.T) {
	dropView := NewView(
		Instrument{Name: "*"},
		Stream{Aggregation: AggregationDrop{}},
	)
	m := NewMeterProvider(WithView(dropView)).Meter(t.Name())

	testCases := []struct {
		name string
		fn   func(*testing.T) (any, error)
	}{
		{
			name: "Int64Counter",
			fn: func(*testing.T) (any, error) {
				return m.Int64Counter("sint")
			},
		},
		{
			name: "Int64UpDownCounter",
			fn: func(*testing.T) (any, error) {
				return m.Int64UpDownCounter("sint")
			},
		},
		{
			name: "Int64Gauge",
			fn: func(*testing.T) (any, error) {
				return m.Int64Gauge("sint")
			},
		},
		{
			name: "Int64Histogram",
			fn: func(*testing.T) (any, error) {
				return m.Int64Histogram("histogram")
			},
		},
		{
			name: "Float64Counter",
			fn: func(*testing.T) (any, error) {
				return m.Float64Counter("sfloat")
			},
		},
		{
			name: "Float64UpDownCounter",
			fn: func(*testing.T) (any, error) {
				return m.Float64UpDownCounter("sfloat")
			},
		},
		{
			name: "Float64Gauge",
			fn: func(*testing.T) (any, error) {
				return m.Float64Gauge("sfloat")
			},
		},
		{
			name: "Float64Histogram",
			fn: func(*testing.T) (any, error) {
				return m.Float64Histogram("histogram")
			},
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.fn(t)
			require.NoError(t, err)
			c, ok := got.(interface {
				Enabled(context.Context) bool
			})
			require.True(t, ok)
			assert.False(t, c.Enabled(t.Context()))
		})
	}
}

func TestMeterCreatesInstrumentsValidations(t *testing.T) {
	testCases := []struct {
		name string
		fn   func(*testing.T, metric.Meter) error

		wantErr error
	}{
		{
			name: "Int64Counter with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64Counter("counter")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Int64Counter with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64Counter("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Int64UpDownCounter with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64UpDownCounter("upDownCounter")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Int64UpDownCounter with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64UpDownCounter("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Int64Histogram with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64Histogram("histogram")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Int64Histogram with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64Histogram("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Int64Histogram with invalid buckets",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64Histogram("histogram", metric.WithExplicitBucketBoundaries(-1, 1, -5))
				assert.NotNil(t, i)
				return err
			},

			wantErr: errors.Join(fmt.Errorf("%w: non-monotonic boundaries: %v", errHist, []float64{-1, 1, -5})),
		},
		{
			name: "Int64ObservableCounter with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64ObservableCounter("aint")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Int64ObservableCounter with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64ObservableCounter("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Int64ObservableUpDownCounter with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64ObservableUpDownCounter("aint")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Int64ObservableUpDownCounter with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64ObservableUpDownCounter("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Int64ObservableGauge with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64ObservableGauge("aint")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Int64ObservableGauge with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64ObservableGauge("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Float64Counter with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64Counter("counter")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Float64Counter with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64Counter("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Float64UpDownCounter with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64UpDownCounter("upDownCounter")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Float64UpDownCounter with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64UpDownCounter("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Float64Histogram with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64Histogram("histogram")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Float64Histogram with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64Histogram("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Float64Histogram with invalid buckets",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64Histogram("histogram", metric.WithExplicitBucketBoundaries(-1, 1, -5))
				assert.NotNil(t, i)
				return err
			},

			wantErr: errors.Join(fmt.Errorf("%w: non-monotonic boundaries: %v", errHist, []float64{-1, 1, -5})),
		},
		{
			name: "Float64ObservableCounter with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64ObservableCounter("aint")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Float64ObservableCounter with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Int64ObservableCounter("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Float64ObservableUpDownCounter with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64ObservableUpDownCounter("aint")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Float64ObservableUpDownCounter with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64ObservableUpDownCounter("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
		{
			name: "Float64ObservableGauge with no validation issues",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64ObservableGauge("aint")
				assert.NotNil(t, i)
				return err
			},
		},
		{
			name: "Float64ObservableGauge with an invalid name",

			fn: func(t *testing.T, m metric.Meter) error {
				i, err := m.Float64ObservableGauge("_")
				assert.NotNil(t, i)
				return err
			},

			wantErr: fmt.Errorf("%w: _: must start with a letter", ErrInstrumentName),
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			m := NewMeterProvider().Meter("testInstruments")
			err := tt.fn(t, m)
			assert.Equal(t, tt.wantErr, err)
		})
	}
}

func TestValidateInstrumentName(t *testing.T) {
	const longName = "longNameOver255characters" +
		"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" +
		"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" +
		"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" +
		"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
	testCases := []struct {
		name string

		wantErr error
	}{
		{
			name:    "",
			wantErr: fmt.Errorf("%w: : is empty", ErrInstrumentName),
		},
		{
			name:    "1",
			wantErr: fmt.Errorf("%w: 1: must start with a letter", ErrInstrumentName),
		},
		{
			name: "a",
		},
		{
			name: "n4me",
		},
		{
			name: "n-me",
		},
		{
			name: "na_e",
		},
		{
			name: "nam.",
		},
		{
			name: "nam/e",
		},
		{
			name:    "name!",
			wantErr: fmt.Errorf("%w: name!: must only contain [A-Za-z0-9_.-/]", ErrInstrumentName),
		},
		{
			name:    longName,
			wantErr: fmt.Errorf("%w: %s: longer than 255 characters", ErrInstrumentName, longName),
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantErr, validateInstrumentName(tt.name))
		})
	}
}

func TestRegisterNonSDKObserverErrors(t *testing.T) {
	rdr := NewManualReader()
	mp := NewMeterProvider(WithReader(rdr))
	meter := mp.Meter("scope")

	type obsrv struct{ metric.Observable }
	o := obsrv{}

	_, err := meter.RegisterCallback(
		func(context.Context, metric.Observer) error { return nil },
		o,
	)
	assert.ErrorContains(
		t,
		err,
		"invalid observable: from different implementation",
		"External instrument registered",
	)
}

func TestMeterMixingOnRegisterErrors(t *testing.T) {
	rdr := NewManualReader()
	mp := NewMeterProvider(WithReader(rdr))

	m1 := mp.Meter("scope1")
	m2 := mp.Meter("scope2")
	iCtr, err := m2.Int64ObservableCounter("int64ctr")
	require.NoError(t, err)
	fCtr, err := m2.Float64ObservableCounter("float64ctr")
	require.NoError(t, err)
	_, err = m1.RegisterCallback(
		func(context.Context, metric.Observer) error { return nil },
		iCtr, fCtr,
	)
	assert.ErrorContains(
		t,
		err,
		`invalid registration: observable "int64ctr" from Meter "scope2", registered with Meter "scope1"`,
		"Instrument registered with non-creation Meter",
	)
	assert.ErrorContains(
		t,
		err,
		`invalid registration: observable "float64ctr" from Meter "scope2", registered with Meter "scope1"`,
		"Instrument registered with non-creation Meter",
	)
}

func TestCallbackObserverNonRegistered(t *testing.T) {
	rdr := NewManualReader()
	mp := NewMeterProvider(WithReader(rdr))

	m1 := mp.Meter("scope1")
	valid, err := m1.Int64ObservableCounter("ctr")
	require.NoError(t, err)

	m2 := mp.Meter("scope2")
	iCtr, err := m2.Int64ObservableCounter("int64ctr")
	require.NoError(t, err)
	fCtr, err := m2.Float64ObservableCounter("float64ctr")
	require.NoError(t, err)

	type int64Obsrv struct{ metric.Int64Observable }
	int64Foreign := int64Obsrv{}
	type float64Obsrv struct{ metric.Float64Observable }
	float64Foreign := float64Obsrv{}

	_, err = m1.RegisterCallback(
		func(_ context.Context, o metric.Observer) error {
			o.ObserveInt64(valid, 1)
			o.ObserveInt64(iCtr, 1)
			o.ObserveFloat64(fCtr, 1)
			o.ObserveInt64(int64Foreign, 1)
			o.ObserveFloat64(float64Foreign, 1)
			return nil
		},
		valid,
	)
	require.NoError(t, err)

	var got metricdata.ResourceMetrics
	assert.NotPanics(t, func() {
		err = rdr.Collect(t.Context(), &got)
	})

	assert.NoError(t, err)
	want := metricdata.ResourceMetrics{
		Resource: resource.Default(),
		ScopeMetrics: []metricdata.ScopeMetrics{
			{
				Scope: instrumentation.Scope{
					Name: "scope1",
				},
				Metrics: []metricdata.Metrics{
					{
						Name: "ctr",
						Data: metricdata.Sum[int64]{
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
							DataPoints: []metricdata.DataPoint[int64]{
								{
									Value: 1,
								},
							},
						},
					},
				},
			},
		},
	}
	metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp())
}

type logSink struct {
	logr.LogSink

	messages []string
}

func newLogSink(t *testing.T) *logSink {
	return &logSink{LogSink: testr.New(t).GetSink()}
}

func (l *logSink) Info(level int, msg string, keysAndValues ...any) {
	l.messages = append(l.messages, msg)
	l.LogSink.Info(level, msg, keysAndValues...)
}

func (l *logSink) Error(err error, msg string, keysAndValues ...any) {
	l.messages = append(l.messages, fmt.Sprintf("%s: %s", err, msg))
	l.LogSink.Error(err, msg, keysAndValues...)
}

func (l *logSink) String() string {
	out := make([]string, len(l.messages))
	for i := range l.messages {
		out[i] = "\t-" + l.messages[i]
	}
	return strings.Join(out, "\n")
}

func TestGlobalInstRegisterCallback(t *testing.T) {
	// Run in a subprocess to get fresh global MeterProvider and delegate state.
	// Restoring the global MeterProvider is not sufficient because
	// delegateMeterOnce cannot be reset after it has executed.
	if runInSubprocess(t, "OTEL_TEST_GLOBAL_INST_REGISTER_CALLBACK") {
		return
	}

	l := newLogSink(t)
	otel.SetLogger(logr.New(l))

	const mtrName = "TestGlobalInstRegisterCallback"

	preMtr := otel.Meter(mtrName)
	preInt64Ctr, err := preMtr.Int64ObservableCounter("pre.int64.counter")
	require.NoError(t, err)

	preFloat64Ctr, err := preMtr.Float64ObservableCounter("pre.float64.counter")
	require.NoError(t, err)

	rdr := NewManualReader()
	mp := NewMeterProvider(
		WithReader(rdr),
		WithResource(resource.Empty()),
	)
	otel.SetMeterProvider(mp)

	postMtr := otel.Meter(mtrName)
	postInt64Ctr, err := postMtr.Int64ObservableCounter("post.int64.counter")
	require.NoError(t, err)

	postFloat64Ctr, err := postMtr.Float64ObservableCounter("post.float64.counter")
	require.NoError(t, err)

	cb := func(_ context.Context, o metric.Observer) error {
		o.ObserveInt64(preInt64Ctr, 1)
		o.ObserveFloat64(preFloat64Ctr, 2)
		o.ObserveInt64(postInt64Ctr, 3)
		o.ObserveFloat64(postFloat64Ctr, 4)
		return nil
	}

	_, err = preMtr.RegisterCallback(
		cb,
		preInt64Ctr,
		preFloat64Ctr,
		postInt64Ctr,
		postFloat64Ctr,
	)
	require.NoError(t, err)

	got := metricdata.ResourceMetrics{}
	require.NoError(t, rdr.Collect(t.Context(), &got))

	assert.Emptyf(t, l.messages, "Warnings and errors logged:\n%s", l)

	metricdatatest.AssertEqual(t, metricdata.ResourceMetrics{
		ScopeMetrics: []metricdata.ScopeMetrics{
			{
				Scope: instrumentation.Scope{Name: mtrName},
				Metrics: []metricdata.Metrics{
					{
						Name: "pre.int64.counter",
						Data: metricdata.Sum[int64]{
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
							DataPoints:  []metricdata.DataPoint[int64]{{Value: 1}},
						},
					},
					{
						Name: "pre.float64.counter",
						Data: metricdata.Sum[float64]{
							DataPoints:  []metricdata.DataPoint[float64]{{Value: 2}},
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
						},
					},
					{
						Name: "post.int64.counter",
						Data: metricdata.Sum[int64]{
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
							DataPoints:  []metricdata.DataPoint[int64]{{Value: 3}},
						},
					},
					{
						Name: "post.float64.counter",
						Data: metricdata.Sum[float64]{
							DataPoints:  []metricdata.DataPoint[float64]{{Value: 4}},
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
						},
					},
				},
			},
		},
	}, got, metricdatatest.IgnoreTimestamp())
}

func TestMetersProvideScope(t *testing.T) {
	rdr := NewManualReader()
	mp := NewMeterProvider(WithReader(rdr))

	m1 := mp.Meter("scope1")
	ctr1, err := m1.Float64ObservableCounter("ctr1")
	assert.NoError(t, err)
	_, err = m1.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		o.ObserveFloat64(ctr1, 5)
		return nil
	}, ctr1)
	assert.NoError(t, err)

	m2 := mp.Meter("scope2")
	ctr2, err := m2.Int64ObservableCounter("ctr2")
	assert.NoError(t, err)
	_, err = m2.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		o.ObserveInt64(ctr2, 7)
		return nil
	}, ctr2)
	assert.NoError(t, err)

	want := metricdata.ResourceMetrics{
		Resource: resource.Default(),
		ScopeMetrics: []metricdata.ScopeMetrics{
			{
				Scope: instrumentation.Scope{
					Name: "scope1",
				},
				Metrics: []metricdata.Metrics{
					{
						Name: "ctr1",
						Data: metricdata.Sum[float64]{
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
							DataPoints: []metricdata.DataPoint[float64]{
								{
									Value: 5,
								},
							},
						},
					},
				},
			},
			{
				Scope: instrumentation.Scope{
					Name: "scope2",
				},
				Metrics: []metricdata.Metrics{
					{
						Name: "ctr2",
						Data: metricdata.Sum[int64]{
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
							DataPoints: []metricdata.DataPoint[int64]{
								{
									Value: 7,
								},
							},
						},
					},
				},
			},
		},
	}

	got := metricdata.ResourceMetrics{}
	err = rdr.Collect(t.Context(), &got)
	assert.NoError(t, err)
	metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp())
}

func TestUnregisterUnregisters(t *testing.T) {
	r := NewManualReader()
	mp := NewMeterProvider(WithReader(r))
	m := mp.Meter("TestUnregisterUnregisters")

	int64Counter, err := m.Int64ObservableCounter("int64.counter")
	require.NoError(t, err)

	int64UpDownCounter, err := m.Int64ObservableUpDownCounter("int64.up_down_counter")
	require.NoError(t, err)

	int64Gauge, err := m.Int64ObservableGauge("int64.gauge")
	require.NoError(t, err)

	float64Counter, err := m.Float64ObservableCounter("float64.counter")
	require.NoError(t, err)

	float64UpDownCounter, err := m.Float64ObservableUpDownCounter("float64.up_down_counter")
	require.NoError(t, err)

	float64Gauge, err := m.Float64ObservableGauge("float64.gauge")
	require.NoError(t, err)

	var called bool
	reg, err := m.RegisterCallback(
		func(context.Context, metric.Observer) error {
			called = true
			return nil
		},
		int64Counter,
		int64UpDownCounter,
		int64Gauge,
		float64Counter,
		float64UpDownCounter,
		float64Gauge,
	)
	require.NoError(t, err)

	ctx := t.Context()
	err = r.Collect(ctx, &metricdata.ResourceMetrics{})
	require.NoError(t, err)
	assert.True(t, called, "callback not called for registered callback")

	called = false
	require.NoError(t, reg.Unregister(), "unregister")

	err = r.Collect(ctx, &metricdata.ResourceMetrics{})
	require.NoError(t, err)
	assert.False(t, called, "callback called for unregistered callback")
}

func TestRegisterCallbackDropAggregations(t *testing.T) {
	aggFn := func(InstrumentKind) Aggregation {
		return AggregationDrop{}
	}
	r := NewManualReader(WithAggregationSelector(aggFn))
	mp := NewMeterProvider(WithReader(r))
	m := mp.Meter("testRegisterCallbackDropAggregations")

	int64Counter, err := m.Int64ObservableCounter("int64.counter")
	require.NoError(t, err)

	int64UpDownCounter, err := m.Int64ObservableUpDownCounter("int64.up_down_counter")
	require.NoError(t, err)

	int64Gauge, err := m.Int64ObservableGauge("int64.gauge")
	require.NoError(t, err)

	float64Counter, err := m.Float64ObservableCounter("float64.counter")
	require.NoError(t, err)

	float64UpDownCounter, err := m.Float64ObservableUpDownCounter("float64.up_down_counter")
	require.NoError(t, err)

	float64Gauge, err := m.Float64ObservableGauge("float64.gauge")
	require.NoError(t, err)

	var called bool
	_, err = m.RegisterCallback(
		func(context.Context, metric.Observer) error {
			called = true
			return nil
		},
		int64Counter,
		int64UpDownCounter,
		int64Gauge,
		float64Counter,
		float64UpDownCounter,
		float64Gauge,
	)
	require.NoError(t, err)

	data := metricdata.ResourceMetrics{}
	err = r.Collect(t.Context(), &data)
	require.NoError(t, err)

	assert.False(t, called, "callback called for all drop instruments")
	assert.Empty(t, data.ScopeMetrics, "metrics exported for drop instruments")
}

func TestAttributeFilter(t *testing.T) {
	t.Run("Delta", testAttributeFilter(metricdata.DeltaTemporality))
	t.Run("Cumulative", testAttributeFilter(metricdata.CumulativeTemporality))
}

func testAttributeFilter(temporality metricdata.Temporality) func(*testing.T) {
	fooBar := attribute.NewSet(attribute.String("foo", "bar"))
	withFooBar := metric.WithAttributeSet(fooBar)
	v1 := attribute.NewSet(attribute.String("foo", "bar"), attribute.Int("version", 1))
	withV1 := metric.WithAttributeSet(v1)
	v2 := attribute.NewSet(attribute.String("foo", "bar"), attribute.Int("version", 2))
	withV2 := metric.WithAttributeSet(v2)
	testcases := []struct {
		name       string
		register   func(t *testing.T, mtr metric.Meter) error
		wantMetric metricdata.Metrics
	}{
		{
			name: "ObservableFloat64Counter",
			register: func(_ *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Float64ObservableCounter("afcounter")
				if err != nil {
					return err
				}
				_, err = mtr.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveFloat64(ctr, 1.0, withV1)
					o.ObserveFloat64(ctr, 2.0, withFooBar)
					o.ObserveFloat64(ctr, 1.0, withV2)
					return nil
				}, ctr)
				return err
			},
			wantMetric: metricdata.Metrics{
				Name: "afcounter",
				Data: metricdata.Sum[float64]{
					DataPoints: []metricdata.DataPoint[float64]{
						{Attributes: fooBar, Value: 4.0},
					},
					Temporality: temporality,
					IsMonotonic: true,
				},
			},
		},
		{
			name: "ObservableFloat64UpDownCounter",
			register: func(_ *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Float64ObservableUpDownCounter("afupdowncounter")
				if err != nil {
					return err
				}
				_, err = mtr.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveFloat64(ctr, 1.0, withV1)
					o.ObserveFloat64(ctr, 2.0, withFooBar)
					o.ObserveFloat64(ctr, 1.0, withV2)
					return nil
				}, ctr)
				return err
			},
			wantMetric: metricdata.Metrics{
				Name: "afupdowncounter",
				Data: metricdata.Sum[float64]{
					DataPoints: []metricdata.DataPoint[float64]{
						{
							Attributes: attribute.NewSet(attribute.String("foo", "bar")),
							Value:      4.0,
						},
					},
					Temporality: temporality,
					IsMonotonic: false,
				},
			},
		},
		{
			name: "ObservableFloat64Gauge",
			register: func(_ *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Float64ObservableGauge("afgauge")
				if err != nil {
					return err
				}
				_, err = mtr.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveFloat64(ctr, 1.0, withV1)
					o.ObserveFloat64(ctr, 2.0, withV2)
					return nil
				}, ctr)
				return err
			},
			wantMetric: metricdata.Metrics{
				Name: "afgauge",
				Data: metricdata.Gauge[float64]{
					DataPoints: []metricdata.DataPoint[float64]{
						{Attributes: fooBar, Value: 2.0},
					},
				},
			},
		},
		{
			name: "ObservableInt64Counter",
			register: func(_ *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Int64ObservableCounter("aicounter")
				if err != nil {
					return err
				}
				_, err = mtr.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveInt64(ctr, 10, withV1)
					o.ObserveInt64(ctr, 20, withFooBar)
					o.ObserveInt64(ctr, 10, withV2)
					return nil
				}, ctr)
				return err
			},
			wantMetric: metricdata.Metrics{
				Name: "aicounter",
				Data: metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: fooBar, Value: 40},
					},
					Temporality: temporality,
					IsMonotonic: true,
				},
			},
		},
		{
			name: "ObservableInt64UpDownCounter",
			register: func(_ *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Int64ObservableUpDownCounter("aiupdowncounter")
				if err != nil {
					return err
				}
				_, err = mtr.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveInt64(ctr, 10, withV1)
					o.ObserveInt64(ctr, 20, withFooBar)
					o.ObserveInt64(ctr, 10, withV2)
					return nil
				}, ctr)
				return err
			},
			wantMetric: metricdata.Metrics{
				Name: "aiupdowncounter",
				Data: metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: fooBar, Value: 40},
					},
					Temporality: temporality,
					IsMonotonic: false,
				},
			},
		},
		{
			name: "ObservableInt64Gauge",
			register: func(_ *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Int64ObservableGauge("aigauge")
				if err != nil {
					return err
				}
				_, err = mtr.RegisterCallback(func(_ context.Context, o metric.Observer) error {
					o.ObserveInt64(ctr, 10, withV1)
					o.ObserveInt64(ctr, 20, withV2)
					return nil
				}, ctr)
				return err
			},
			wantMetric: metricdata.Metrics{
				Name: "aigauge",
				Data: metricdata.Gauge[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: fooBar, Value: 20},
					},
				},
			},
		},
		{
			name: "SyncFloat64Counter",
			register: func(t *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Float64Counter("sfcounter")
				if err != nil {
					return err
				}

				ctr.Add(t.Context(), 1.0, withV1)
				ctr.Add(t.Context(), 2.0, withV2)
				return nil
			},
			wantMetric: metricdata.Metrics{
				Name: "sfcounter",
				Data: metricdata.Sum[float64]{
					DataPoints: []metricdata.DataPoint[float64]{
						{Attributes: fooBar, Value: 3.0},
					},
					Temporality: temporality,
					IsMonotonic: true,
				},
			},
		},
		{
			name: "SyncFloat64UpDownCounter",
			register: func(t *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Float64UpDownCounter("sfupdowncounter")
				if err != nil {
					return err
				}

				ctr.Add(t.Context(), 1.0, withV1)
				ctr.Add(t.Context(), 2.0, withV2)
				return nil
			},
			wantMetric: metricdata.Metrics{
				Name: "sfupdowncounter",
				Data: metricdata.Sum[float64]{
					DataPoints: []metricdata.DataPoint[float64]{
						{Attributes: fooBar, Value: 3.0},
					},
					Temporality: temporality,
					IsMonotonic: false,
				},
			},
		},
		{
			name: "SyncFloat64Histogram",
			register: func(t *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Float64Histogram("sfhistogram")
				if err != nil {
					return err
				}

				ctr.Record(t.Context(), 1.0, withV1)
				ctr.Record(t.Context(), 2.0, withV2)
				return nil
			},
			wantMetric: metricdata.Metrics{
				Name: "sfhistogram",
				Data: metricdata.Histogram[float64]{
					DataPoints: []metricdata.HistogramDataPoint[float64]{
						{
							Attributes: fooBar,
							Bounds: []float64{
								0, 5, 10, 25, 50, 75, 100, 250, 500,
								750, 1000, 2500, 5000, 7500, 10000,
							},
							BucketCounts: []uint64{0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
							Count:        2,
							Min:          metricdata.NewExtrema(1.),
							Max:          metricdata.NewExtrema(2.),
							Sum:          3.0,
						},
					},
					Temporality: temporality,
				},
			},
		},
		{
			name: "SyncInt64Counter",
			register: func(t *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Int64Counter("sicounter")
				if err != nil {
					return err
				}

				ctr.Add(t.Context(), 10, withV1)
				ctr.Add(t.Context(), 20, withV2)
				return nil
			},
			wantMetric: metricdata.Metrics{
				Name: "sicounter",
				Data: metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: fooBar, Value: 30},
					},
					Temporality: temporality,
					IsMonotonic: true,
				},
			},
		},
		{
			name: "SyncInt64UpDownCounter",
			register: func(t *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Int64UpDownCounter("siupdowncounter")
				if err != nil {
					return err
				}

				ctr.Add(t.Context(), 10, withV1)
				ctr.Add(t.Context(), 20, withV2)
				return nil
			},
			wantMetric: metricdata.Metrics{
				Name: "siupdowncounter",
				Data: metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: fooBar, Value: 30},
					},
					Temporality: temporality,
					IsMonotonic: false,
				},
			},
		},
		{
			name: "SyncInt64Histogram",
			register: func(t *testing.T, mtr metric.Meter) error {
				ctr, err := mtr.Int64Histogram("sihistogram")
				if err != nil {
					return err
				}

				ctr.Record(t.Context(), 1, withV1)
				ctr.Record(t.Context(), 2, withV2)
				return nil
			},
			wantMetric: metricdata.Metrics{
				Name: "sihistogram",
				Data: metricdata.Histogram[int64]{
					DataPoints: []metricdata.HistogramDataPoint[int64]{
						{
							Attributes: fooBar,
							Bounds: []float64{
								0, 5, 10, 25, 50, 75, 100, 250, 500,
								750, 1000, 2500, 5000, 7500, 10000,
							},
							BucketCounts: []uint64{0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
							Count:        2,
							Min:          metricdata.NewExtrema[int64](1),
							Max:          metricdata.NewExtrema[int64](2),
							Sum:          3.0,
						},
					},
					Temporality: temporality,
				},
			},
		},
	}

	return func(t *testing.T) {
		for _, tt := range testcases {
			t.Run(tt.name, func(t *testing.T) {
				rdr := NewManualReader(WithTemporalitySelector(func(InstrumentKind) metricdata.Temporality {
					return temporality
				}))
				mtr := NewMeterProvider(
					WithReader(rdr),
					WithView(NewView(
						Instrument{Name: "*"},
						Stream{AttributeFilter: attribute.NewAllowKeysFilter("foo")},
					)),
				).Meter("TestAttributeFilter")
				require.NoError(t, tt.register(t, mtr))

				m := metricdata.ResourceMetrics{}
				err := rdr.Collect(t.Context(), &m)
				assert.NoError(t, err)

				require.Len(t, m.ScopeMetrics, 1)
				require.Len(t, m.ScopeMetrics[0].Metrics, 1)

				metricdatatest.AssertEqual(
					t,
					tt.wantMetric,
					m.ScopeMetrics[0].Metrics[0],
					metricdatatest.IgnoreTimestamp(),
				)
			})
		}
	}
}

func TestObservableExample(t *testing.T) {
	// This example can be found:
	// https://github.com/open-telemetry/opentelemetry-specification/blob/v1.20.0/specification/metrics/supplementary-guidelines.md#asynchronous-example
	var (
		threadID1 = attribute.Int("tid", 1)
		threadID2 = attribute.Int("tid", 2)
		threadID3 = attribute.Int("tid", 3)

		processID1001 = attribute.String("pid", "1001")

		thread1 = attribute.NewSet(processID1001, threadID1)
		thread2 = attribute.NewSet(processID1001, threadID2)
		thread3 = attribute.NewSet(processID1001, threadID3)

		process1001 = attribute.NewSet(processID1001)
	)

	type observation struct {
		attrs attribute.Set
		value int64
	}

	setup := func(t *testing.T, temp metricdata.Temporality) (map[attribute.Distinct]observation, func(*testing.T), *metricdata.ScopeMetrics, *int64, *int64, *int64) {
		t.Helper()

		const (
			instName       = "pageFaults"
			filteredStream = "filteredPageFaults"
			scopeName      = "ObservableExample"
		)

		selector := func(InstrumentKind) metricdata.Temporality { return temp }
		reader1 := NewManualReader(WithTemporalitySelector(selector))
		reader2 := NewManualReader(WithTemporalitySelector(selector))

		allowAll := attribute.NewDenyKeysFilter()
		noFiltered := NewView(Instrument{Name: instName}, Stream{Name: instName, AttributeFilter: allowAll})

		filter := attribute.NewDenyKeysFilter("tid")
		filtered := NewView(Instrument{Name: instName}, Stream{Name: filteredStream, AttributeFilter: filter})

		mp := NewMeterProvider(WithReader(reader1), WithReader(reader2), WithView(noFiltered, filtered))
		meter := mp.Meter(scopeName)

		observations := make(map[attribute.Distinct]observation)
		_, err := meter.Int64ObservableCounter(instName, metric.WithInt64Callback(
			func(_ context.Context, o metric.Int64Observer) error {
				for _, val := range observations {
					o.Observe(val.value, metric.WithAttributeSet(val.attrs))
				}
				return nil
			},
		))
		require.NoError(t, err)

		want := &metricdata.ScopeMetrics{
			Scope: instrumentation.Scope{Name: scopeName},
			Metrics: []metricdata.Metrics{
				{
					Name: filteredStream,
					Data: metricdata.Sum[int64]{
						Temporality: temp,
						IsMonotonic: true,
						DataPoints: []metricdata.DataPoint[int64]{
							{Attributes: process1001},
						},
					},
				},
				{
					Name: instName,
					Data: metricdata.Sum[int64]{
						Temporality: temp,
						IsMonotonic: true,
						DataPoints: []metricdata.DataPoint[int64]{
							{Attributes: thread1},
							{Attributes: thread2},
						},
					},
				},
			},
		}
		wantFiltered := &want.Metrics[0].Data.(metricdata.Sum[int64]).DataPoints[0].Value
		wantThread1 := &want.Metrics[1].Data.(metricdata.Sum[int64]).DataPoints[0].Value
		wantThread2 := &want.Metrics[1].Data.(metricdata.Sum[int64]).DataPoints[1].Value

		collect := func(t *testing.T) {
			t.Helper()
			got := metricdata.ResourceMetrics{}
			err := reader1.Collect(t.Context(), &got)
			require.NoError(t, err)
			require.Len(t, got.ScopeMetrics, 1)
			metricdatatest.AssertEqual(t, *want, got.ScopeMetrics[0], metricdatatest.IgnoreTimestamp())

			got = metricdata.ResourceMetrics{}
			err = reader2.Collect(t.Context(), &got)
			require.NoError(t, err)
			require.Len(t, got.ScopeMetrics, 1)
			metricdatatest.AssertEqual(t, *want, got.ScopeMetrics[0], metricdatatest.IgnoreTimestamp())
		}

		return observations, collect, want, wantFiltered, wantThread1, wantThread2
	}

	t.Run("Cumulative", func(t *testing.T) {
		temporality := metricdata.CumulativeTemporality
		observations, verify, want, wantFiltered, wantThread1, wantThread2 := setup(t, temporality)

		// During the time range (T0, T1]:
		//     pid = 1001, tid = 1, #PF = 50
		//     pid = 1001, tid = 2, #PF = 30
		observations[thread1.Equivalent()] = observation{attrs: thread1, value: 50}
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 30}

		*wantFiltered = 80
		*wantThread1 = 50
		*wantThread2 = 30

		verify(t)

		// During the time range (T1, T2]:
		//     pid = 1001, tid = 1, #PF = 53
		//     pid = 1001, tid = 2, #PF = 38
		observations[thread1.Equivalent()] = observation{attrs: thread1, value: 53}
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 38}

		*wantFiltered = 91
		*wantThread1 = 53
		*wantThread2 = 38

		verify(t)

		// During the time range (T2, T3]
		//     pid = 1001, tid = 1, #PF = 56
		//     pid = 1001, tid = 2, #PF = 42
		observations[thread1.Equivalent()] = observation{attrs: thread1, value: 56}
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 42}

		*wantFiltered = 98
		*wantThread1 = 56
		*wantThread2 = 42

		verify(t)

		// During the time range (T3, T4]:
		//     pid = 1001, tid = 1, #PF = 60
		//     pid = 1001, tid = 2, #PF = 47
		observations[thread1.Equivalent()] = observation{attrs: thread1, value: 60}
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 47}

		*wantFiltered = 107
		*wantThread1 = 60
		*wantThread2 = 47

		verify(t)

		// During the time range (T4, T5]:
		//     thread 1 died, thread 3 started
		//     pid = 1001, tid = 2, #PF = 53
		//     pid = 1001, tid = 3, #PF = 5
		delete(observations, thread1.Equivalent())
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 53}
		observations[thread3.Equivalent()] = observation{attrs: thread3, value: 5}

		*wantFiltered = 58
		want.Metrics[1].Data = metricdata.Sum[int64]{
			Temporality: temporality,
			IsMonotonic: true,
			DataPoints: []metricdata.DataPoint[int64]{
				// Thread 1 is no longer exported.
				{Attributes: thread2, Value: 53},
				{Attributes: thread3, Value: 5},
			},
		}

		verify(t)
	})

	t.Run("Delta", func(t *testing.T) {
		temporality := metricdata.DeltaTemporality
		observations, verify, want, wantFiltered, wantThread1, wantThread2 := setup(t, temporality)

		// During the time range (T0, T1]:
		//     pid = 1001, tid = 1, #PF = 50
		//     pid = 1001, tid = 2, #PF = 30
		observations[thread1.Equivalent()] = observation{attrs: thread1, value: 50}
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 30}

		*wantFiltered = 80
		*wantThread1 = 50
		*wantThread2 = 30

		verify(t)

		// During the time range (T1, T2]:
		//     pid = 1001, tid = 1, #PF = 53
		//     pid = 1001, tid = 2, #PF = 38
		observations[thread1.Equivalent()] = observation{attrs: thread1, value: 53}
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 38}

		*wantFiltered = 11
		*wantThread1 = 3
		*wantThread2 = 8

		verify(t)

		// During the time range (T2, T3]
		//     pid = 1001, tid = 1, #PF = 56
		//     pid = 1001, tid = 2, #PF = 42
		observations[thread1.Equivalent()] = observation{attrs: thread1, value: 56}
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 42}

		*wantFiltered = 7
		*wantThread1 = 3
		*wantThread2 = 4

		verify(t)

		// During the time range (T3, T4]:
		//     pid = 1001, tid = 1, #PF = 60
		//     pid = 1001, tid = 2, #PF = 47
		observations[thread1.Equivalent()] = observation{attrs: thread1, value: 60}
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 47}

		*wantFiltered = 9
		*wantThread1 = 4
		*wantThread2 = 5

		verify(t)

		// During the time range (T4, T5]:
		//     thread 1 died, thread 3 started
		//     pid = 1001, tid = 2, #PF = 53
		//     pid = 1001, tid = 3, #PF = 5
		delete(observations, thread1.Equivalent())
		observations[thread2.Equivalent()] = observation{attrs: thread2, value: 53}
		observations[thread3.Equivalent()] = observation{attrs: thread3, value: 5}

		*wantFiltered = -49
		want.Metrics[1].Data = metricdata.Sum[int64]{
			Temporality: temporality,
			IsMonotonic: true,
			DataPoints: []metricdata.DataPoint[int64]{
				// Thread 1 is no longer exported.
				{Attributes: thread2, Value: 6},
				{Attributes: thread3, Value: 5},
			},
		}

		verify(t)
	})
}

var (
	aiCounter       metric.Int64ObservableCounter
	aiUpDownCounter metric.Int64ObservableUpDownCounter
	aiGauge         metric.Int64ObservableGauge

	afCounter       metric.Float64ObservableCounter
	afUpDownCounter metric.Float64ObservableUpDownCounter
	afGauge         metric.Float64ObservableGauge

	siCounter       metric.Int64Counter
	siUpDownCounter metric.Int64UpDownCounter
	siHistogram     metric.Int64Histogram

	sfCounter       metric.Float64Counter
	sfUpDownCounter metric.Float64UpDownCounter
	sfHistogram     metric.Float64Histogram
)

func BenchmarkInstrumentCreation(b *testing.B) {
	provider := NewMeterProvider(WithReader(NewManualReader()))
	meter := provider.Meter("BenchmarkInstrumentCreation")

	b.ReportAllocs()
	b.ResetTimer()

	for n := 0; n < b.N; n++ {
		aiCounter, _ = meter.Int64ObservableCounter("observable.int64.counter")
		aiUpDownCounter, _ = meter.Int64ObservableUpDownCounter("observable.int64.up.down.counter")
		aiGauge, _ = meter.Int64ObservableGauge("observable.int64.gauge")

		afCounter, _ = meter.Float64ObservableCounter("observable.float64.counter")
		afUpDownCounter, _ = meter.Float64ObservableUpDownCounter("observable.float64.up.down.counter")
		afGauge, _ = meter.Float64ObservableGauge("observable.float64.gauge")

		siCounter, _ = meter.Int64Counter("sync.int64.counter")
		siUpDownCounter, _ = meter.Int64UpDownCounter("sync.int64.up.down.counter")
		siHistogram, _ = meter.Int64Histogram("sync.int64.histogram")

		sfCounter, _ = meter.Float64Counter("sync.float64.counter")
		sfUpDownCounter, _ = meter.Float64UpDownCounter("sync.float64.up.down.counter")
		sfHistogram, _ = meter.Float64Histogram("sync.float64.histogram")
	}
}

func testNilAggregationSelector(InstrumentKind) Aggregation {
	return nil
}

func testDefaultAggregationSelector(InstrumentKind) Aggregation {
	return AggregationDefault{}
}

func testUndefinedTemporalitySelector(InstrumentKind) metricdata.Temporality {
	return metricdata.Temporality(0)
}

func testInvalidTemporalitySelector(InstrumentKind) metricdata.Temporality {
	return metricdata.Temporality(255)
}

type noErrorHandler struct {
	t *testing.T
}

func (h noErrorHandler) Handle(err error) {
	assert.NoError(h.t, err)
}

func TestMalformedSelectors(t *testing.T) {
	type testCase struct {
		name   string
		reader Reader
	}
	testCases := []testCase{
		{
			name:   "nil aggregation selector",
			reader: NewManualReader(WithAggregationSelector(testNilAggregationSelector)),
		},
		{
			name:   "nil aggregation selector periodic",
			reader: NewPeriodicReader(&fnExporter{aggregationFunc: testNilAggregationSelector}),
		},
		{
			name:   "default aggregation selector",
			reader: NewManualReader(WithAggregationSelector(testDefaultAggregationSelector)),
		},
		{
			name:   "default aggregation selector periodic",
			reader: NewPeriodicReader(&fnExporter{aggregationFunc: testDefaultAggregationSelector}),
		},
		{
			name:   "undefined temporality selector",
			reader: NewManualReader(WithTemporalitySelector(testUndefinedTemporalitySelector)),
		},
		{
			name:   "undefined temporality selector periodic",
			reader: NewPeriodicReader(&fnExporter{temporalityFunc: testUndefinedTemporalitySelector}),
		},
		{
			name:   "invalid temporality selector",
			reader: NewManualReader(WithTemporalitySelector(testInvalidTemporalitySelector)),
		},
		{
			name:   "invalid temporality selector periodic",
			reader: NewPeriodicReader(&fnExporter{temporalityFunc: testInvalidTemporalitySelector}),
		},
		{
			name: "both aggregation and temporality selector",
			reader: NewManualReader(
				WithAggregationSelector(testNilAggregationSelector),
				WithTemporalitySelector(testUndefinedTemporalitySelector),
			),
		},
		{
			name: "both aggregation and temporality selector periodic",
			reader: NewPeriodicReader(&fnExporter{
				aggregationFunc: testNilAggregationSelector,
				temporalityFunc: testUndefinedTemporalitySelector,
			}),
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			setErrorHandler(t, noErrorHandler{t})

			defer func() {
				_ = tt.reader.Shutdown(t.Context())
			}()

			meter := NewMeterProvider(WithReader(tt.reader)).Meter("TestNilAggregationSelector")

			// Create All instruments, they should not error
			aiCounter, err := meter.Int64ObservableCounter("observable.int64.counter")
			require.NoError(t, err)
			aiUpDownCounter, err := meter.Int64ObservableUpDownCounter("observable.int64.up.down.counter")
			require.NoError(t, err)
			aiGauge, err := meter.Int64ObservableGauge("observable.int64.gauge")
			require.NoError(t, err)

			afCounter, err := meter.Float64ObservableCounter("observable.float64.counter")
			require.NoError(t, err)
			afUpDownCounter, err := meter.Float64ObservableUpDownCounter("observable.float64.up.down.counter")
			require.NoError(t, err)
			afGauge, err := meter.Float64ObservableGauge("observable.float64.gauge")
			require.NoError(t, err)

			siCounter, err := meter.Int64Counter("sync.int64.counter")
			require.NoError(t, err)
			siUpDownCounter, err := meter.Int64UpDownCounter("sync.int64.up.down.counter")
			require.NoError(t, err)
			siHistogram, err := meter.Int64Histogram("sync.int64.histogram")
			require.NoError(t, err)

			sfCounter, err := meter.Float64Counter("sync.float64.counter")
			require.NoError(t, err)
			sfUpDownCounter, err := meter.Float64UpDownCounter("sync.float64.up.down.counter")
			require.NoError(t, err)
			sfHistogram, err := meter.Float64Histogram("sync.float64.histogram")
			require.NoError(t, err)

			callback := func(_ context.Context, obs metric.Observer) error {
				obs.ObserveInt64(aiCounter, 1)
				obs.ObserveInt64(aiUpDownCounter, 1)
				obs.ObserveInt64(aiGauge, 1)
				obs.ObserveFloat64(afCounter, 1)
				obs.ObserveFloat64(afUpDownCounter, 1)
				obs.ObserveFloat64(afGauge, 1)
				return nil
			}
			_, err = meter.RegisterCallback(
				callback,
				aiCounter,
				aiUpDownCounter,
				aiGauge,
				afCounter,
				afUpDownCounter,
				afGauge,
			)
			require.NoError(t, err)

			siCounter.Add(t.Context(), 1)
			siUpDownCounter.Add(t.Context(), 1)
			siHistogram.Record(t.Context(), 1)
			sfCounter.Add(t.Context(), 1)
			sfUpDownCounter.Add(t.Context(), 1)
			sfHistogram.Record(t.Context(), 1)

			var rm metricdata.ResourceMetrics
			err = tt.reader.Collect(t.Context(), &rm)
			require.NoError(t, err)

			require.Len(t, rm.ScopeMetrics, 1)
			require.Len(t, rm.ScopeMetrics[0].Metrics, 12)
		})
	}
}

func TestHistogramBucketPrecedenceOrdering(t *testing.T) {
	defaultBuckets := []float64{0, 5, 10, 25, 50, 75, 100, 250, 500, 750, 1000, 2500, 5000, 7500, 10000}
	readerBuckets := []float64{0, 1, 2, 3, 4, 5}
	adviceBuckets := []float64{0, 2, 4, 6, 8, 10}
	viewBuckets := []float64{0, 3, 6, 9, 12, 15}
	customReader := WithAggregationSelector(func(InstrumentKind) Aggregation {
		return AggregationExplicitBucketHistogram{Boundaries: readerBuckets}
	})
	exponential := AggregationBase2ExponentialHistogram{MaxSize: 160, MaxScale: 20}
	for _, tt := range []struct {
		desc                     string
		readerOpts               []ManualReaderOption
		views                    []View
		histogramOpt             metric.HistogramOption
		expectedBucketBoundaries []float64
		expectedExponential      bool
	}{
		{
			desc:                     "default",
			expectedBucketBoundaries: defaultBuckets,
		},
		{
			desc:         "nil advice overrides default",
			histogramOpt: metric.WithExplicitBucketBoundaries(nil...),
		},
		{
			desc:                     "custom reader aggregation overrides default",
			readerOpts:               []ManualReaderOption{customReader},
			expectedBucketBoundaries: readerBuckets,
		},
		{
			desc:         "nil advice overrides custom reader aggregation",
			readerOpts:   []ManualReaderOption{customReader},
			histogramOpt: metric.WithExplicitBucketBoundaries(nil...),
		},
		{
			desc:         "no argument advice overrides default",
			histogramOpt: metric.WithExplicitBucketBoundaries(),
		},
		{
			desc:         "no argument advice overrides custom reader aggregation",
			readerOpts:   []ManualReaderOption{customReader},
			histogramOpt: metric.WithExplicitBucketBoundaries(),
		},
		{
			desc:         "empty advice overrides default",
			histogramOpt: metric.WithExplicitBucketBoundaries([]float64{}...),
		},
		{
			desc:         "empty advice overrides custom reader aggregation",
			readerOpts:   []ManualReaderOption{customReader},
			histogramOpt: metric.WithExplicitBucketBoundaries([]float64{}...),
		},
		{
			desc:                     "overridden by histogram option",
			readerOpts:               []ManualReaderOption{customReader},
			histogramOpt:             metric.WithExplicitBucketBoundaries(adviceBuckets...),
			expectedBucketBoundaries: adviceBuckets,
		},
		{
			desc:         "overridden by view",
			readerOpts:   []ManualReaderOption{customReader},
			histogramOpt: metric.WithExplicitBucketBoundaries(adviceBuckets...),
			views: []View{NewView(Instrument{Name: "*"}, Stream{
				Aggregation: AggregationExplicitBucketHistogram{Boundaries: viewBuckets},
			})},
			expectedBucketBoundaries: viewBuckets,
		},
		{
			desc:         "view overrides empty advice",
			histogramOpt: metric.WithExplicitBucketBoundaries(),
			views: []View{NewView(Instrument{Name: "*"}, Stream{
				Aggregation: AggregationExplicitBucketHistogram{Boundaries: viewBuckets},
			})},
			expectedBucketBoundaries: viewBuckets,
		},
		{
			desc:         "nil view boundaries override advice",
			histogramOpt: metric.WithExplicitBucketBoundaries(adviceBuckets...),
			views: []View{NewView(Instrument{Name: "*"}, Stream{
				Aggregation: AggregationExplicitBucketHistogram{Boundaries: nil},
			})},
		},
		{
			desc:         "empty view boundaries override advice",
			histogramOpt: metric.WithExplicitBucketBoundaries(adviceBuckets...),
			views: []View{NewView(Instrument{Name: "*"}, Stream{
				Aggregation: AggregationExplicitBucketHistogram{Boundaries: []float64{}},
			})},
		},
		{
			desc:         "view without aggregation honors empty advice",
			readerOpts:   []ManualReaderOption{customReader},
			histogramOpt: metric.WithExplicitBucketBoundaries(),
			views:        []View{NewView(Instrument{Name: "*"}, Stream{Description: "view without aggregation"})},
		},
		{
			desc:         "exponential view overrides empty advice",
			histogramOpt: metric.WithExplicitBucketBoundaries(),
			views: []View{NewView(Instrument{Name: "*"}, Stream{
				Aggregation: exponential,
			})},
			expectedExponential: true,
		},
		{
			desc: "exponential reader ignores advice",
			readerOpts: []ManualReaderOption{WithAggregationSelector(func(InstrumentKind) Aggregation {
				return exponential
			})},
			histogramOpt:        metric.WithExplicitBucketBoundaries(adviceBuckets...),
			expectedExponential: true,
		},
		{
			desc: "exponential reader ignores empty advice",
			readerOpts: []ManualReaderOption{WithAggregationSelector(func(InstrumentKind) Aggregation {
				return exponential
			})},
			histogramOpt:        metric.WithExplicitBucketBoundaries(),
			expectedExponential: true,
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			reader := NewManualReader(tt.readerOpts...)
			meter := NewMeterProvider(
				WithView(tt.views...),
				WithReader(reader),
			).Meter("TestHistogramBucketPrecedenceOrdering")
			var intOpts []metric.Int64HistogramOption
			var floatOpts []metric.Float64HistogramOption
			if tt.histogramOpt != nil {
				intOpts = append(intOpts, tt.histogramOpt)
				floatOpts = append(floatOpts, tt.histogramOpt)
			}
			intHistogram, err := meter.Int64Histogram("sync.int64.histogram", intOpts...)
			require.NoError(t, err)
			floatHistogram, err := meter.Float64Histogram("sync.float64.histogram", floatOpts...)
			require.NoError(t, err)
			intHistogram.Record(t.Context(), 1)
			intHistogram.Record(t.Context(), 3)
			floatHistogram.Record(t.Context(), 1)
			floatHistogram.Record(t.Context(), 3)
			const (
				wantCount = 2
				wantSum   = 1 + 3
			)
			var rm metricdata.ResourceMetrics
			require.NoError(t, reader.Collect(t.Context(), &rm))
			require.Len(t, rm.ScopeMetrics, 1)
			require.Len(t, rm.ScopeMetrics[0].Metrics, 2)
			t.Run("Int64Histogram", func(t *testing.T) {
				assertHistogramBucketPrecedence[int64](t, rm.ScopeMetrics[0].Metrics[0].Data,
					tt.expectedBucketBoundaries, tt.expectedExponential, wantCount, wantSum)
			})
			t.Run("Float64Histogram", func(t *testing.T) {
				assertHistogramBucketPrecedence[float64](t, rm.ScopeMetrics[0].Metrics[1].Data,
					tt.expectedBucketBoundaries, tt.expectedExponential, wantCount, wantSum)
			})
		})
	}
}

func assertHistogramBucketPrecedence[N int64 | float64](
	t *testing.T, data metricdata.Aggregation, boundaries []float64, expectedExponential bool,
	wantCount uint64, wantSum N,
) {
	t.Helper()
	if hist, ok := data.(metricdata.ExponentialHistogram[N]); ok {
		assert.True(t, expectedExponential)
		require.Len(t, hist.DataPoints, 1)
		assert.Equal(t, wantCount, hist.DataPoints[0].Count)
		assert.Equal(t, wantSum, hist.DataPoints[0].Sum)
		return
	}
	assert.False(t, expectedExponential)
	hist, ok := data.(metricdata.Histogram[N])
	require.True(t, ok)
	require.Len(t, hist.DataPoints, 1)
	point := hist.DataPoints[0]
	assert.Equal(t, wantCount, point.Count)
	assert.Equal(t, wantSum, point.Sum)
	if len(boundaries) == 0 {
		assert.Empty(t, point.Bounds)
		assert.Equal(t, []uint64{wantCount}, point.BucketCounts)
	} else {
		assert.Equal(t, boundaries, point.Bounds)
	}
}

func TestObservableDropAggregation(t *testing.T) {
	const (
		intPrefix         = "observable.int64."
		intCntName        = "observable.int64.counter"
		intUDCntName      = "observable.int64.up.down.counter"
		intGaugeName      = "observable.int64.gauge"
		floatPrefix       = "observable.float64."
		floatCntName      = "observable.float64.counter"
		floatUDCntName    = "observable.float64.up.down.counter"
		floatGaugeName    = "observable.float64.gauge"
		unregPrefix       = "unregistered.observable."
		unregIntCntName   = "unregistered.observable.int64.counter"
		unregFloatCntName = "unregistered.observable.float64.counter"
	)

	type log struct {
		name   string
		number string
	}

	testcases := []struct {
		name            string
		views           []View
		wantObservables []string
		wantUnregLogs   []log
	}{
		{
			name:  "default",
			views: nil,
			wantObservables: []string{
				intCntName, intUDCntName, intGaugeName,
				floatCntName, floatUDCntName, floatGaugeName,
			},
			wantUnregLogs: []log{
				{
					name:   unregIntCntName,
					number: "int64",
				},
				{
					name:   unregFloatCntName,
					number: "float64",
				},
			},
		},
		{
			name: "drop all metrics",
			views: []View{
				func(Instrument) (Stream, bool) {
					return Stream{Aggregation: AggregationDrop{}}, true
				},
			},
			wantObservables: nil,
			wantUnregLogs:   nil,
		},
		{
			name: "drop float64 observable",
			views: []View{
				func(i Instrument) (Stream, bool) {
					if strings.HasPrefix(i.Name, floatPrefix) {
						return Stream{Aggregation: AggregationDrop{}}, true
					}
					return Stream{}, false
				},
			},
			wantObservables: []string{
				intCntName, intUDCntName, intGaugeName,
			},
			wantUnregLogs: []log{
				{
					name:   unregIntCntName,
					number: "int64",
				},
				{
					name:   unregFloatCntName,
					number: "float64",
				},
			},
		},
		{
			name: "drop int64 observable",
			views: []View{
				func(i Instrument) (Stream, bool) {
					if strings.HasPrefix(i.Name, intPrefix) {
						return Stream{Aggregation: AggregationDrop{}}, true
					}
					return Stream{}, false
				},
			},
			wantObservables: []string{
				floatCntName, floatUDCntName, floatGaugeName,
			},
			wantUnregLogs: []log{
				{
					name:   unregIntCntName,
					number: "int64",
				},
				{
					name:   unregFloatCntName,
					number: "float64",
				},
			},
		},
		{
			name: "drop unregistered observable",
			views: []View{
				func(i Instrument) (Stream, bool) {
					if strings.HasPrefix(i.Name, unregPrefix) {
						return Stream{Aggregation: AggregationDrop{}}, true
					}
					return Stream{}, false
				},
			},
			wantObservables: []string{
				intCntName, intUDCntName, intGaugeName,
				floatCntName, floatUDCntName, floatGaugeName,
			},
			wantUnregLogs: nil,
		},
	}
	for _, tt := range testcases {
		t.Run(tt.name, func(t *testing.T) {
			var unregLogs []log
			setLogger(
				t,
				funcr.NewJSON(
					func(obj string) {
						var entry map[string]any
						_ = json.Unmarshal([]byte(obj), &entry)

						// All unregistered observables should log `errUnregObserver` error.
						// A observable with drop aggregation is also unregistered,
						// however this is expected and should not log an error.
						assert.Equal(t, errUnregObserver.Error(), entry["error"])

						unregLogs = append(unregLogs, log{
							name:   fmt.Sprintf("%v", entry["name"]),
							number: fmt.Sprintf("%v", entry["number"]),
						})
					},
					funcr.Options{Verbosity: 0},
				),
			)

			reader := NewManualReader()
			meter := NewMeterProvider(WithView(tt.views...), WithReader(reader)).Meter("TestObservableDropAggregation")

			intCnt, err := meter.Int64ObservableCounter(intCntName)
			require.NoError(t, err)
			intUDCnt, err := meter.Int64ObservableUpDownCounter(intUDCntName)
			require.NoError(t, err)
			intGaugeCnt, err := meter.Int64ObservableGauge(intGaugeName)
			require.NoError(t, err)

			floatCnt, err := meter.Float64ObservableCounter(floatCntName)
			require.NoError(t, err)
			floatUDCnt, err := meter.Float64ObservableUpDownCounter(floatUDCntName)
			require.NoError(t, err)
			floatGaugeCnt, err := meter.Float64ObservableGauge(floatGaugeName)
			require.NoError(t, err)

			unregIntCnt, err := meter.Int64ObservableCounter(unregIntCntName)
			require.NoError(t, err)
			unregFloatCnt, err := meter.Float64ObservableCounter(unregFloatCntName)
			require.NoError(t, err)

			_, err = meter.RegisterCallback(
				func(_ context.Context, obs metric.Observer) error {
					obs.ObserveInt64(intCnt, 1)
					obs.ObserveInt64(intUDCnt, 1)
					obs.ObserveInt64(intGaugeCnt, 1)
					obs.ObserveFloat64(floatCnt, 1)
					obs.ObserveFloat64(floatUDCnt, 1)
					obs.ObserveFloat64(floatGaugeCnt, 1)
					// We deliberately call observe to unregistered observables
					obs.ObserveInt64(unregIntCnt, 1)
					obs.ObserveFloat64(unregFloatCnt, 1)

					return nil
				},
				intCnt, intUDCnt, intGaugeCnt,
				floatCnt, floatUDCnt, floatGaugeCnt,
				// We deliberately do not register `unregIntCnt` and `unregFloatCnt`
				// to test that `errUnregObserver` is logged when observed by callback.
			)
			require.NoError(t, err)

			var rm metricdata.ResourceMetrics
			err = reader.Collect(t.Context(), &rm)
			require.NoError(t, err)

			if len(tt.wantObservables) == 0 {
				require.Empty(t, rm.ScopeMetrics)
				return
			}

			require.Len(t, rm.ScopeMetrics, 1)
			require.Len(t, rm.ScopeMetrics[0].Metrics, len(tt.wantObservables))

			for i, m := range rm.ScopeMetrics[0].Metrics {
				assert.Equal(t, tt.wantObservables[i], m.Name)
			}
			assert.Equal(t, tt.wantUnregLogs, unregLogs)
		})
	}
}

func TestObservablePartialAggregationError(t *testing.T) {
	const name = "gauge"
	fromOption := attribute.NewSet(attribute.String("callback", "option"))
	fromRegister := attribute.NewSet(attribute.String("callback", "register"))

	instruments := []struct {
		name string
		// create returns a gauge with a callback that increments calls.
		create  func(m metric.Meter, calls *int) (metric.Observable, error)
		lookup  func(metric.Meter) (metric.Observable, error)
		observe func(metric.Observer, metric.Observable)
		want    metricdata.Aggregation
	}{
		{
			name: "Int64",
			create: func(m metric.Meter, calls *int) (metric.Observable, error) {
				return m.Int64ObservableGauge(name, metric.WithInt64Callback(
					func(_ context.Context, o metric.Int64Observer) error {
						*calls++
						o.Observe(1, metric.WithAttributeSet(fromOption))
						return nil
					},
				))
			},
			lookup: func(m metric.Meter) (metric.Observable, error) {
				return m.Int64ObservableGauge(name)
			},
			observe: func(o metric.Observer, inst metric.Observable) {
				o.ObserveInt64(inst.(metric.Int64Observable), 2, metric.WithAttributeSet(fromRegister))
			},
			want: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{
				{Attributes: fromOption, Value: 1},
				{Attributes: fromRegister, Value: 2},
			}},
		},
		{
			name: "Float64",
			create: func(m metric.Meter, calls *int) (metric.Observable, error) {
				return m.Float64ObservableGauge(name, metric.WithFloat64Callback(
					func(_ context.Context, o metric.Float64Observer) error {
						*calls++
						o.Observe(1, metric.WithAttributeSet(fromOption))
						return nil
					},
				))
			},
			lookup: func(m metric.Meter) (metric.Observable, error) {
				return m.Float64ObservableGauge(name)
			},
			observe: func(o metric.Observer, inst metric.Observable) {
				o.ObserveFloat64(inst.(metric.Float64Observable), 2, metric.WithAttributeSet(fromRegister))
			},
			want: metricdata.Gauge[float64]{DataPoints: []metricdata.DataPoint[float64]{
				{Attributes: fromOption, Value: 1},
				{Attributes: fromRegister, Value: 2},
			}},
		},
	}

	for _, tt := range instruments {
		// setup creates the instrument, which must return an error, and
		// registers another callback for it.
		setup := func(t *testing.T, calls *int, opts ...Option) {
			m := NewMeterProvider(opts...).Meter("TestObservablePartialAggregationError")
			inst, err := tt.create(m, calls)
			require.ErrorIs(t, err, errIncompatibleAggregation)

			cached, err := tt.lookup(m)
			require.ErrorIs(t, err, errIncompatibleAggregation)
			require.Equal(t, inst, cached)

			_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
				tt.observe(o, cached)
				return nil
			}, cached)
			require.NoError(t, err)
		}
		assertExported := func(t *testing.T, r Reader) {
			var rm metricdata.ResourceMetrics
			require.NoError(t, r.Collect(t.Context(), &rm))
			require.Len(t, rm.ScopeMetrics, 1)
			require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
			got := rm.ScopeMetrics[0].Metrics[0]
			assert.Equal(t, name, got.Name)
			metricdatatest.AssertAggregationsEqual(t, tt.want, got.Data, metricdatatest.IgnoreTimestamp())
		}

		t.Run(tt.name+"/Views", func(t *testing.T) {
			var calls int
			r := NewManualReader()
			setup(t, &calls, WithReader(r), WithView(
				NewView(Instrument{Name: name}, Stream{Name: "incompatible", Aggregation: AggregationSum{}}),
				NewView(Instrument{Name: name}, Stream{}),
			))

			assertExported(t, r)
			assert.Equal(t, 1, calls)
		})

		t.Run(tt.name+"/Readers", func(t *testing.T) {
			var calls int
			incompatible := NewManualReader(WithAggregationSelector(func(InstrumentKind) Aggregation {
				return AggregationSum{}
			}))
			r := NewManualReader()
			setup(t, &calls, WithReader(incompatible), WithReader(r))

			var rm metricdata.ResourceMetrics
			require.NoError(t, incompatible.Collect(t.Context(), &rm))
			assert.Empty(t, rm.ScopeMetrics)
			assert.Zero(t, calls, "callback called for a reader without measures")

			assertExported(t, r)
			assert.Equal(t, 1, calls)
		})
	}
}

func TestDuplicateInstrumentCreation(t *testing.T) {
	for _, tt := range []struct {
		desc             string
		createInstrument func(metric.Meter) error
	}{
		{
			desc: "Int64ObservableCounter",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Int64ObservableCounter("observable.int64.counter")
				return err
			},
		},
		{
			desc: "Int64ObservableUpDownCounter",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Int64ObservableUpDownCounter("observable.int64.up.down.counter")
				return err
			},
		},
		{
			desc: "Int64ObservableGauge",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Int64ObservableGauge("observable.int64.gauge")
				return err
			},
		},
		{
			desc: "Float64ObservableCounter",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Float64ObservableCounter("observable.float64.counter")
				return err
			},
		},
		{
			desc: "Float64ObservableUpDownCounter",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Float64ObservableUpDownCounter("observable.float64.up.down.counter")
				return err
			},
		},
		{
			desc: "Float64ObservableGauge",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Float64ObservableGauge("observable.float64.gauge")
				return err
			},
		},
		{
			desc: "Int64Counter",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Int64Counter("sync.int64.counter")
				return err
			},
		},
		{
			desc: "Int64UpDownCounter",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Int64UpDownCounter("sync.int64.up.down.counter")
				return err
			},
		},
		{
			desc: "Int64Histogram",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Int64Histogram("sync.int64.histogram")
				return err
			},
		},
		{
			desc: "Float64Counter",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Float64Counter("sync.float64.counter")
				return err
			},
		},
		{
			desc: "Float64UpDownCounter",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Float64UpDownCounter("sync.float64.up.down.counter")
				return err
			},
		},
		{
			desc: "Float64Histogram",
			createInstrument: func(meter metric.Meter) error {
				_, err := meter.Float64Histogram("sync.float64.histogram")
				return err
			},
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			reader := NewManualReader()
			defer func() {
				require.NoError(t, reader.Shutdown(t.Context()))
			}()

			m := NewMeterProvider(WithReader(reader)).Meter("TestDuplicateInstrumentCreation")
			for range 3 {
				require.NoError(t, tt.createInstrument(m))
			}
			internalMeter, ok := m.(*meter)
			require.True(t, ok)
			// check that multiple calls to create the same instrument only create 1 instrument
			numInstruments := len(
				internalMeter.int64Insts.data,
			) + len(
				internalMeter.float64Insts.data,
			) + len(
				internalMeter.int64ObservableInsts.data,
			) + len(
				internalMeter.float64ObservableInsts.data,
			)
			require.Equal(t, 1, numInstruments)
		})
	}
}

func TestMeterProviderDelegation(t *testing.T) {
	// Run in a subprocess to get fresh global MeterProvider and delegate state.
	// Restoring the global MeterProvider is not sufficient because
	// delegateMeterOnce cannot be reset after it has executed.
	if runInSubprocess(t, "OTEL_TEST_METER_PROVIDER_DELEGATION") {
		return
	}

	meter := otel.Meter("go.opentelemetry.io/otel/metric/internal/global/meter_test")
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { require.NoError(t, err) }))
	for range 5 {
		int64Counter, err := meter.Int64ObservableCounter("observable.int64.counter")
		require.NoError(t, err)
		int64UpDownCounter, err := meter.Int64ObservableUpDownCounter("observable.int64.up.down.counter")
		require.NoError(t, err)
		int64Gauge, err := meter.Int64ObservableGauge("observable.int64.gauge")
		require.NoError(t, err)
		floatCounter, err := meter.Float64ObservableCounter("observable.float.counter")
		require.NoError(t, err)
		floatUpDownCounter, err := meter.Float64ObservableUpDownCounter("observable.float.up.down.counter")
		require.NoError(t, err)
		floatGauge, err := meter.Float64ObservableGauge("observable.float.gauge")
		require.NoError(t, err)
		_, err = meter.RegisterCallback(func(_ context.Context, o metric.Observer) error {
			o.ObserveInt64(int64Counter, int64(10))
			o.ObserveInt64(int64UpDownCounter, int64(10))
			o.ObserveInt64(int64Gauge, int64(10))

			o.ObserveFloat64(floatCounter, float64(10))
			o.ObserveFloat64(floatUpDownCounter, float64(10))
			o.ObserveFloat64(floatGauge, float64(10))
			return nil
		}, int64Counter, int64UpDownCounter, int64Gauge, floatCounter, floatUpDownCounter, floatGauge)
		require.NoError(t, err)
	}
	provider := NewMeterProvider()

	assert.NotPanics(t, func() {
		otel.SetMeterProvider(provider)
	})
}

func TestExemplarFilter(t *testing.T) {
	rdr := NewManualReader()
	mp := NewMeterProvider(
		WithReader(rdr),
		// Passing AlwaysOnFilter causes collection of the exemplar for the
		// counter increment below.
		WithExemplarFilter(exemplar.AlwaysOnFilter),
	)

	m1 := mp.Meter("scope")
	ctr1, err := m1.Float64Counter("ctr")
	assert.NoError(t, err)
	ctr1.Add(t.Context(), 1.0)

	want := metricdata.ResourceMetrics{
		Resource: resource.Default(),
		ScopeMetrics: []metricdata.ScopeMetrics{
			{
				Scope: instrumentation.Scope{
					Name: "scope",
				},
				Metrics: []metricdata.Metrics{
					{
						Name: "ctr",
						Data: metricdata.Sum[float64]{
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
							DataPoints: []metricdata.DataPoint[float64]{
								{
									Value: 1.0,
									Exemplars: []metricdata.Exemplar[float64]{
										{
											Value: 1.0,
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	got := metricdata.ResourceMetrics{}
	err = rdr.Collect(t.Context(), &got)
	assert.NoError(t, err)
	metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp())
}

func TestMeterDefaultAttributes(t *testing.T) {
	k1 := attribute.Key("k1")
	k2 := attribute.Key("k2")

	alice := attribute.NewSet(k1.String("alice"))
	combined := attribute.NewSet(k1.String("alice"), k2.String("bob"))

	testCases := []struct {
		name     string
		instName string
		record   func(t *testing.T, m metric.Meter)
		wantData func(attrs attribute.Set) metricdata.Aggregation
	}{
		{
			name:     "Int64Counter",
			instName: "sint",
			record: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Int64Counter("sint", x.WithDefaultAttributes(k1))
				require.NoError(t, err)
				ctr.Add(t.Context(), 3, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints:  []metricdata.DataPoint[int64]{{Attributes: attrs, Value: 3}},
				}
			},
		},
		{
			name:     "Float64Counter",
			instName: "sfloat",
			record: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Float64Counter("sfloat", x.WithDefaultAttributes(k1))
				require.NoError(t, err)
				ctr.Add(t.Context(), 3.5, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Sum[float64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints:  []metricdata.DataPoint[float64]{{Attributes: attrs, Value: 3.5}},
				}
			},
		},
		{
			name:     "Int64UpDownCounter",
			instName: "supdown",
			record: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Int64UpDownCounter("supdown", x.WithDefaultAttributes(k1))
				require.NoError(t, err)
				ctr.Add(t.Context(), 3, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: false,
					DataPoints:  []metricdata.DataPoint[int64]{{Attributes: attrs, Value: 3}},
				}
			},
		},
		{
			name:     "Float64UpDownCounter",
			instName: "supdown_float",
			record: func(t *testing.T, m metric.Meter) {
				ctr, err := m.Float64UpDownCounter("supdown_float", x.WithDefaultAttributes(k1))
				require.NoError(t, err)
				ctr.Add(t.Context(), 3.5, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Sum[float64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: false,
					DataPoints:  []metricdata.DataPoint[float64]{{Attributes: attrs, Value: 3.5}},
				}
			},
		},
		{
			name:     "Int64Gauge",
			instName: "sgauge",
			record: func(t *testing.T, m metric.Meter) {
				gauge, err := m.Int64Gauge("sgauge", x.WithDefaultAttributes(k1))
				require.NoError(t, err)
				gauge.Record(t.Context(), 11, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Gauge[int64]{
					DataPoints: []metricdata.DataPoint[int64]{{Attributes: attrs, Value: 11}},
				}
			},
		},
		{
			name:     "Float64Gauge",
			instName: "sgauge_float",
			record: func(t *testing.T, m metric.Meter) {
				gauge, err := m.Float64Gauge("sgauge_float", x.WithDefaultAttributes(k1))
				require.NoError(t, err)
				gauge.Record(t.Context(), 11.5, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Gauge[float64]{
					DataPoints: []metricdata.DataPoint[float64]{{Attributes: attrs, Value: 11.5}},
				}
			},
		},
		{
			name:     "Int64Histogram",
			instName: "shist",
			record: func(t *testing.T, m metric.Meter) {
				histo, err := m.Int64Histogram("shist", x.WithDefaultAttributes(k1))
				require.NoError(t, err)
				histo.Record(t.Context(), 7, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Histogram[int64]{
					Temporality: metricdata.CumulativeTemporality,
					DataPoints: []metricdata.HistogramDataPoint[int64]{
						{
							Attributes: attrs,
							Count:      1,
							Bounds: []float64{
								0,
								5,
								10,
								25,
								50,
								75,
								100,
								250,
								500,
								750,
								1000,
								2500,
								5000,
								7500,
								10000,
							},
							BucketCounts: []uint64{0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
							Min:          metricdata.NewExtrema[int64](7),
							Max:          metricdata.NewExtrema[int64](7),
							Sum:          7,
						},
					},
				}
			},
		},
		{
			name:     "Float64Histogram",
			instName: "shist_float",
			record: func(t *testing.T, m metric.Meter) {
				histo, err := m.Float64Histogram("shist_float", x.WithDefaultAttributes(k1))
				require.NoError(t, err)
				histo.Record(t.Context(), 7.0, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Histogram[float64]{
					Temporality: metricdata.CumulativeTemporality,
					DataPoints: []metricdata.HistogramDataPoint[float64]{
						{
							Attributes: attrs,
							Count:      1,
							Bounds: []float64{
								0,
								5,
								10,
								25,
								50,
								75,
								100,
								250,
								500,
								750,
								1000,
								2500,
								5000,
								7500,
								10000,
							},
							BucketCounts: []uint64{0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
							Min:          metricdata.NewExtrema[float64](7.0),
							Max:          metricdata.NewExtrema[float64](7.0),
							Sum:          7.0,
						},
					},
				}
			},
		},
		{
			name:     "Int64ObservableCounter",
			instName: "aint",
			record: func(t *testing.T, m metric.Meter) {
				_, err := m.Int64ObservableCounter(
					"aint",
					x.WithDefaultAttributes(k1),
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(4, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
						return nil
					}),
				)
				require.NoError(t, err)
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints:  []metricdata.DataPoint[int64]{{Attributes: attrs, Value: 4}},
				}
			},
		},
		{
			name:     "Float64ObservableCounter",
			instName: "afloat",
			record: func(t *testing.T, m metric.Meter) {
				_, err := m.Float64ObservableCounter(
					"afloat",
					x.WithDefaultAttributes(k1),
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(4.5, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
						return nil
					}),
				)
				require.NoError(t, err)
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Sum[float64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
					DataPoints:  []metricdata.DataPoint[float64]{{Attributes: attrs, Value: 4.5}},
				}
			},
		},
		{
			name:     "Int64ObservableUpDownCounter",
			instName: "aud",
			record: func(t *testing.T, m metric.Meter) {
				_, err := m.Int64ObservableUpDownCounter(
					"aud",
					x.WithDefaultAttributes(k1),
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(4, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
						return nil
					}),
				)
				require.NoError(t, err)
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Sum[int64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: false,
					DataPoints:  []metricdata.DataPoint[int64]{{Attributes: attrs, Value: 4}},
				}
			},
		},
		{
			name:     "Float64ObservableUpDownCounter",
			instName: "aud_float",
			record: func(t *testing.T, m metric.Meter) {
				_, err := m.Float64ObservableUpDownCounter(
					"aud_float",
					x.WithDefaultAttributes(k1),
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(4.5, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
						return nil
					}),
				)
				require.NoError(t, err)
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Sum[float64]{
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: false,
					DataPoints:  []metricdata.DataPoint[float64]{{Attributes: attrs, Value: 4.5}},
				}
			},
		},
		{
			name:     "Int64ObservableGauge",
			instName: "agauge_async",
			record: func(t *testing.T, m metric.Meter) {
				_, err := m.Int64ObservableGauge(
					"agauge_async",
					x.WithDefaultAttributes(k1),
					metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
						o.Observe(4, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
						return nil
					}),
				)
				require.NoError(t, err)
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Gauge[int64]{
					DataPoints: []metricdata.DataPoint[int64]{{Attributes: attrs, Value: 4}},
				}
			},
		},
		{
			name:     "Float64ObservableGauge",
			instName: "agauge_float_async",
			record: func(t *testing.T, m metric.Meter) {
				_, err := m.Float64ObservableGauge(
					"agauge_float_async",
					x.WithDefaultAttributes(k1),
					metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
						o.Observe(4.5, metric.WithAttributes(k1.String("alice"), k2.String("bob")))
						return nil
					}),
				)
				require.NoError(t, err)
			},
			wantData: func(attrs attribute.Set) metricdata.Aggregation {
				return metricdata.Gauge[float64]{
					DataPoints: []metricdata.DataPoint[float64]{{Attributes: attrs, Value: 4.5}},
				}
			},
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name+"_DefaultBehavior", func(t *testing.T) {
			rdr := NewManualReader()
			m := NewMeterProvider(WithReader(rdr)).Meter("test")
			tt.record(t, m)

			rm := metricdata.ResourceMetrics{}
			err := rdr.Collect(t.Context(), &rm)
			require.NoError(t, err)

			require.Len(t, rm.ScopeMetrics, 1)
			sm := rm.ScopeMetrics[0]
			require.Len(t, sm.Metrics, 1)
			got := sm.Metrics[0]

			want := metricdata.Metrics{
				Name: tt.instName,
				Data: tt.wantData(alice),
			}
			metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp(), metricdatatest.IgnoreExemplars())
		})

		t.Run(tt.name+"_ViewWithoutFilter", func(t *testing.T) {
			rdr := NewManualReader()
			view := NewView(
				Instrument{Name: "*"},
				Stream{Description: "updated"},
			) // Match all instruments, no attribute filter
			m := NewMeterProvider(WithReader(rdr), WithView(view)).Meter("test")
			tt.record(t, m)

			rm := metricdata.ResourceMetrics{}
			err := rdr.Collect(t.Context(), &rm)
			require.NoError(t, err)

			require.Len(t, rm.ScopeMetrics, 1)
			sm := rm.ScopeMetrics[0]
			require.Len(t, sm.Metrics, 1)
			got := sm.Metrics[0]

			want := metricdata.Metrics{
				Name:        tt.instName,
				Description: "updated",
				Data:        tt.wantData(alice),
			}
			metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp(), metricdatatest.IgnoreExemplars())
		})

		t.Run(tt.name+"_ViewWithFilterOverride", func(t *testing.T) {
			rdr := NewManualReader()
			view := NewView(Instrument{Name: "*"}, Stream{
				AttributeFilter: attribute.NewAllowKeysFilter(k1, k2),
			}) // Match all instruments, override filter
			m := NewMeterProvider(WithReader(rdr), WithView(view)).Meter("test")
			tt.record(t, m)

			rm := metricdata.ResourceMetrics{}
			err := rdr.Collect(t.Context(), &rm)
			require.NoError(t, err)

			require.Len(t, rm.ScopeMetrics, 1)
			sm := rm.ScopeMetrics[0]
			require.Len(t, sm.Metrics, 1)
			got := sm.Metrics[0]

			want := metricdata.Metrics{
				Name: tt.instName,
				Data: tt.wantData(combined),
			}
			metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp(), metricdatatest.IgnoreExemplars())
		})
	}
}

func TestMeterDefaultAttributes_FilterAll(t *testing.T) {
	k1 := attribute.Key("k1")
	k2 := attribute.Key("k2")

	t.Run("DefaultBehavior", func(t *testing.T) {
		rdr := NewManualReader()
		m := NewMeterProvider(WithReader(rdr)).Meter("test")

		ctr, err := m.Int64Counter("sint", x.WithDefaultAttributes())
		require.NoError(t, err)
		ctr.Add(t.Context(), 3, metric.WithAttributes(k1.String("alice"), k2.String("bob")))

		rm := metricdata.ResourceMetrics{}
		err = rdr.Collect(t.Context(), &rm)
		require.NoError(t, err)

		require.Len(t, rm.ScopeMetrics, 1)
		sm := rm.ScopeMetrics[0]
		require.Len(t, sm.Metrics, 1)
		got := sm.Metrics[0]

		want := metricdata.Metrics{
			Name: "sint",
			Data: metricdata.Sum[int64]{
				Temporality: metricdata.CumulativeTemporality,
				IsMonotonic: true,
				DataPoints:  []metricdata.DataPoint[int64]{{Attributes: attribute.NewSet(), Value: 3}},
			},
		}
		metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp(), metricdatatest.IgnoreExemplars())
	})

	t.Run("ViewWithoutFilter", func(t *testing.T) {
		rdr := NewManualReader()
		view := NewView(Instrument{Name: "*"}, Stream{Description: "updated"})
		m := NewMeterProvider(WithReader(rdr), WithView(view)).Meter("test")

		ctr, err := m.Int64Counter("sint", x.WithDefaultAttributes())
		require.NoError(t, err)
		ctr.Add(t.Context(), 3, metric.WithAttributes(k1.String("alice"), k2.String("bob")))

		rm := metricdata.ResourceMetrics{}
		err = rdr.Collect(t.Context(), &rm)
		require.NoError(t, err)

		require.Len(t, rm.ScopeMetrics, 1)
		sm := rm.ScopeMetrics[0]
		require.Len(t, sm.Metrics, 1)
		got := sm.Metrics[0]

		want := metricdata.Metrics{
			Name:        "sint",
			Description: "updated",
			Data: metricdata.Sum[int64]{
				Temporality: metricdata.CumulativeTemporality,
				IsMonotonic: true,
				DataPoints:  []metricdata.DataPoint[int64]{{Attributes: attribute.NewSet(), Value: 3}},
			},
		}
		metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp(), metricdatatest.IgnoreExemplars())
	})

	t.Run("ViewWithFilterOverride", func(t *testing.T) {
		rdr := NewManualReader()
		view := NewView(Instrument{Name: "*"}, Stream{
			AttributeFilter: attribute.NewAllowKeysFilter(k1),
		})
		m := NewMeterProvider(WithReader(rdr), WithView(view)).Meter("test")

		ctr, err := m.Int64Counter("sint", x.WithDefaultAttributes())
		require.NoError(t, err)
		ctr.Add(t.Context(), 3, metric.WithAttributes(k1.String("alice"), k2.String("bob")))

		rm := metricdata.ResourceMetrics{}
		err = rdr.Collect(t.Context(), &rm)
		require.NoError(t, err)

		require.Len(t, rm.ScopeMetrics, 1)
		sm := rm.ScopeMetrics[0]
		require.Len(t, sm.Metrics, 1)
		got := sm.Metrics[0]

		want := metricdata.Metrics{
			Name: "sint",
			Data: metricdata.Sum[int64]{
				Temporality: metricdata.CumulativeTemporality,
				IsMonotonic: true,
				DataPoints: []metricdata.DataPoint[int64]{
					{Attributes: attribute.NewSet(k1.String("alice")), Value: 3},
				},
			},
		}
		metricdatatest.AssertEqual(t, want, got, metricdatatest.IgnoreTimestamp(), metricdatatest.IgnoreExemplars())
	})
}
