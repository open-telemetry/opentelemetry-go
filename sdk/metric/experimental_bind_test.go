// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/go-logr/stdr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	api "go.opentelemetry.io/otel/metric"
	metricx "go.opentelemetry.io/otel/metric/x"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

var (
	_ metricx.Int64CounterBinder         = (*bindInt64Counter)(nil)
	_ metricx.Float64CounterBinder       = (*bindFloat64Counter)(nil)
	_ metricx.Int64UpDownCounterBinder   = (*bindInt64UpDownCounter)(nil)
	_ metricx.Float64UpDownCounterBinder = (*bindFloat64UpDownCounter)(nil)
)

type testBindOption bool

func (testBindOption) apply(config) config {
	panic("experimental options must not be applied as stable options")
}

func (testBindOption) Experimental() {}

func (o testBindOption) BindingEnabled() bool { return bool(o) }

type testObservedBindOption struct {
	testBindOption
	checked *int
}

func (o testObservedBindOption) BindingEnabled() bool {
	*o.checked++
	return o.testBindOption.BindingEnabled()
}

func TestBindOptionDisabled(t *testing.T) {
	factory, shutdown := newExperimentalMeterFactory([]experimentalOption{testBindOption(false)})

	assert.NotNil(t, factory)
	assert.Nil(t, shutdown)

	provider := NewMeterProvider(testBindOption(false))
	t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
	counter, err := provider.Meter("test").Int64Counter("requests")
	require.NoError(t, err)
	_, ok := counter.(metricx.Int64CounterBinder)
	assert.False(t, ok)
}

func TestExperimentalMeterFactoryChecksAllBindOptions(t *testing.T) {
	for _, enabled := range [][]bool{{true, false}, {false, true}, {true, true}} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			checked := 0
			options := []Option{testExperimentalOption{}}
			for _, value := range enabled {
				options = append(options, testObservedBindOption{
					testBindOption: testBindOption(value),
					checked:        &checked,
				})
			}
			provider := NewMeterProvider(options...)
			t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })

			assert.Equal(t, len(enabled), checked)
			counter, err := provider.Meter("test").Int64Counter("requests")
			require.NoError(t, err)
			_, ok := counter.(metricx.Int64CounterBinder)
			assert.True(t, ok)
		})
	}
}

func TestBindWithFinishWarns(t *testing.T) {
	cases := []struct {
		name    string
		options []Option
		wantMsg string
	}{
		{
			name:    "FinishAndBinding",
			options: []Option{testFinishOption(true), testBindOption(true)},
			wantMsg: "combining experimental Finish and Binding options is not yet supported",
		},
		{
			name:    "MeterConfiguratorAndBinding",
			options: []Option{testConfiguratorOpt{}, testBindOption(true)},
			wantMsg: "combining experimental MeterConfigurator with Finish or Binding options is not yet supported",
		},
		{
			name:    "MeterConfiguratorAndFinish",
			options: []Option{testConfiguratorOpt{}, testFinishOption(true)},
			wantMsg: "combining experimental MeterConfigurator with Finish or Binding options is not yet supported",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var msgs []string
			t.Cleanup(func(orig logr.Logger) func() {
				otel.SetLogger(funcr.New(func(_, args string) {
					msgs = append(msgs, args)
				}, funcr.Options{Verbosity: 20}))
				return func() { otel.SetLogger(orig) }
			}(stdr.New(log.New(os.Stderr, "", log.LstdFlags|log.Lshortfile))))

			provider := NewMeterProvider(tc.options...)
			t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })

			assert.Contains(t, strings.Join(msgs, "\n"), tc.wantMsg)
		})
	}
}

func TestExperimentalBindConstruction(t *testing.T) {
	type instKindCase struct {
		name      string
		isFloat   bool
		monotonic bool
		create    func(m api.Meter, name string, opts ...api.InstrumentOption) (any, error)
		bind      func(t *testing.T, inst any, attrs ...attribute.KeyValue) any
		add       func(ctx context.Context, inst any, opts ...api.AddOption)
		enabled   func(ctx context.Context, inst any) bool
	}

	cases := []instKindCase{
		{
			name:      "Int64Counter",
			monotonic: true,
			create: func(m api.Meter, name string, opts ...api.InstrumentOption) (any, error) {
				o := make([]api.Int64CounterOption, len(opts))
				for i, opt := range opts {
					o[i] = opt
				}
				return m.Int64Counter(name, o...)
			},
			bind: func(t *testing.T, inst any, attrs ...attribute.KeyValue) any {
				t.Helper()
				b, ok := inst.(metricx.Int64CounterBinder)
				require.True(t, ok)
				bound := b.Bind(attrs...)
				_, rebindable := bound.(metricx.Int64CounterBinder)
				assert.False(t, rebindable)
				return bound
			},
			add: func(ctx context.Context, inst any, opts ...api.AddOption) {
				inst.(api.Int64Counter).Add(ctx, 3, opts...)
			},
			enabled: func(ctx context.Context, inst any) bool {
				return inst.(api.Int64Counter).Enabled(ctx)
			},
		},
		{
			name:      "Float64Counter",
			isFloat:   true,
			monotonic: true,
			create: func(m api.Meter, name string, opts ...api.InstrumentOption) (any, error) {
				o := make([]api.Float64CounterOption, len(opts))
				for i, opt := range opts {
					o[i] = opt
				}
				return m.Float64Counter(name, o...)
			},
			bind: func(t *testing.T, inst any, attrs ...attribute.KeyValue) any {
				t.Helper()
				b, ok := inst.(metricx.Float64CounterBinder)
				require.True(t, ok)
				bound := b.Bind(attrs...)
				_, rebindable := bound.(metricx.Float64CounterBinder)
				assert.False(t, rebindable)
				return bound
			},
			add: func(ctx context.Context, inst any, opts ...api.AddOption) {
				inst.(api.Float64Counter).Add(ctx, 2.5, opts...)
			},
			enabled: func(ctx context.Context, inst any) bool {
				return inst.(api.Float64Counter).Enabled(ctx)
			},
		},
		{
			name: "Int64UpDownCounter",
			create: func(m api.Meter, name string, opts ...api.InstrumentOption) (any, error) {
				o := make([]api.Int64UpDownCounterOption, len(opts))
				for i, opt := range opts {
					o[i] = opt
				}
				return m.Int64UpDownCounter(name, o...)
			},
			bind: func(t *testing.T, inst any, attrs ...attribute.KeyValue) any {
				t.Helper()
				b, ok := inst.(metricx.Int64UpDownCounterBinder)
				require.True(t, ok)
				bound := b.Bind(attrs...)
				_, rebindable := bound.(metricx.Int64UpDownCounterBinder)
				assert.False(t, rebindable)
				return bound
			},
			add: func(ctx context.Context, inst any, opts ...api.AddOption) {
				inst.(api.Int64UpDownCounter).Add(ctx, -3, opts...)
			},
			enabled: func(ctx context.Context, inst any) bool {
				return inst.(api.Int64UpDownCounter).Enabled(ctx)
			},
		},
		{
			name:    "Float64UpDownCounter",
			isFloat: true,
			create: func(m api.Meter, name string, opts ...api.InstrumentOption) (any, error) {
				o := make([]api.Float64UpDownCounterOption, len(opts))
				for i, opt := range opts {
					o[i] = opt
				}
				return m.Float64UpDownCounter(name, o...)
			},
			bind: func(t *testing.T, inst any, attrs ...attribute.KeyValue) any {
				t.Helper()
				b, ok := inst.(metricx.Float64UpDownCounterBinder)
				require.True(t, ok)
				bound := b.Bind(attrs...)
				_, rebindable := bound.(metricx.Float64UpDownCounterBinder)
				assert.False(t, rebindable)
				return bound
			},
			add: func(ctx context.Context, inst any, opts ...api.AddOption) {
				inst.(api.Float64UpDownCounter).Add(ctx, -2.5, opts...)
			},
			enabled: func(ctx context.Context, inst any) bool {
				return inst.(api.Float64UpDownCounter).Enabled(ctx)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("OptionsCachingAndCaseInsensitiveSharing", func(t *testing.T) {
				reader := NewManualReader()
				provider := NewMeterProvider(WithReader(reader), testBindOption(true))
				t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
				meter := provider.Meter("test")

				opts := []api.InstrumentOption{
					api.WithDescription("Active items"),
					api.WithUnit("{item}"),
					metricx.WithDefaultAttributes("route"),
				}
				inst, err := tc.create(meter, "requests", opts...)
				require.NoError(t, err)
				again, err := tc.create(meter, "requests", opts...)
				require.NoError(t, err)
				assert.Same(t, inst, again)
				assert.True(t, tc.enabled(t.Context(), inst))

				// Case-insensitive duplicate shares the underlying bound aggregation.
				upper, err := tc.create(meter, "Requests", opts...)
				require.NoError(t, err)

				attrs := []attribute.KeyValue{
					attribute.String("zone", "east"),
					attribute.String("route", "/orders"),
				}
				bound1 := tc.bind(t, inst, attrs...)
				bound2 := tc.bind(t, upper, attrs...)
				assert.True(t, tc.enabled(t.Context(), bound1))

				tc.add(t.Context(), bound1)
				tc.add(t.Context(), bound2)

				var rm metricdata.ResourceMetrics
				require.NoError(t, reader.Collect(t.Context(), &rm))
				require.Len(t, rm.ScopeMetrics, 1)
				require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
				m := rm.ScopeMetrics[0].Metrics[0]
				assert.Equal(t, "requests", m.Name)
				assert.Equal(t, "Active items", m.Description)
				assert.Equal(t, "{item}", m.Unit)
				wantAttrs := attribute.NewSet(attribute.String("route", "/orders"))
				if tc.isFloat {
					sum, ok := m.Data.(metricdata.Sum[float64])
					require.True(t, ok)
					assert.Equal(t, tc.monotonic, sum.IsMonotonic)
					require.Len(t, sum.DataPoints, 1)
					assert.Equal(t, wantAttrs, sum.DataPoints[0].Attributes)
					if tc.monotonic {
						assert.Equal(t, float64(5), sum.DataPoints[0].Value)
					} else {
						assert.Equal(t, float64(-5), sum.DataPoints[0].Value)
					}
				} else {
					sum, ok := m.Data.(metricdata.Sum[int64])
					require.True(t, ok)
					assert.Equal(t, tc.monotonic, sum.IsMonotonic)
					require.Len(t, sum.DataPoints, 1)
					assert.Equal(t, wantAttrs, sum.DataPoints[0].Attributes)
					if tc.monotonic {
						assert.Equal(t, int64(6), sum.DataPoints[0].Value)
					} else {
						assert.Equal(t, int64(-6), sum.DataPoints[0].Value)
					}
				}
			})

			t.Run("DroppedAndNoReaderDisabled", func(t *testing.T) {
				noReaderProvider := NewMeterProvider(testBindOption(true))
				t.Cleanup(func() { assert.NoError(t, noReaderProvider.Shutdown(context.WithoutCancel(t.Context()))) })

				inst, err := tc.create(noReaderProvider.Meter("test"), "no_reader")
				require.NoError(t, err)
				assert.False(t, tc.enabled(t.Context(), inst))
				bound := tc.bind(t, inst, attribute.String("k", "v"))
				assert.False(t, tc.enabled(t.Context(), bound))
				assert.NotPanics(t, func() {
					tc.add(t.Context(), inst)
					tc.add(t.Context(), bound)
					tc.add(t.Context(), bound, api.WithAttributes(attribute.String("extra", "1")))
				})

				reader := NewManualReader()
				dropProvider := NewMeterProvider(
					WithReader(reader),
					WithView(NewView(Instrument{Name: "dropped"}, Stream{Aggregation: AggregationDrop{}})),
					testBindOption(true),
				)
				t.Cleanup(func() { assert.NoError(t, dropProvider.Shutdown(context.WithoutCancel(t.Context()))) })

				dropInst, err := tc.create(dropProvider.Meter("test"), "dropped")
				require.NoError(t, err)
				assert.False(t, tc.enabled(t.Context(), dropInst))
				dropBound := tc.bind(t, dropInst, attribute.String("k", "v"))
				assert.False(t, tc.enabled(t.Context(), dropBound))
				assert.NotPanics(t, func() {
					tc.add(t.Context(), dropInst)
					tc.add(t.Context(), dropBound)
					tc.add(t.Context(), dropBound, api.WithAttributes(attribute.String("extra", "1")))
				})
				var rm metricdata.ResourceMetrics
				require.NoError(t, reader.Collect(t.Context(), &rm))
				assert.Empty(t, rm.ScopeMetrics)
			})

			t.Run("Errors", func(t *testing.T) {
				provider := NewMeterProvider(testBindOption(true))
				t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
				inst, err := tc.create(provider.Meter("test"), "invalid name")
				assert.ErrorIs(t, err, ErrInstrumentName)
				assert.NotNil(t, inst)

				reader := NewManualReader()
				failedProvider := NewMeterProvider(
					WithReader(reader),
					testBindOption(true),
					WithView(NewView(Instrument{Name: "active"}, Stream{Aggregation: testUnknownAggregation{}})),
				)
				t.Cleanup(func() { assert.NoError(t, failedProvider.Shutdown(context.WithoutCancel(t.Context()))) })
				failedInst, err := tc.create(failedProvider.Meter("test"), "active")
				assert.ErrorIs(t, err, errUnknownAggregation)
				bound := tc.bind(t, failedInst, attribute.String("k", "v"))
				assert.False(t, tc.enabled(t.Context(), bound))
				assert.NotPanics(t, func() {
					tc.add(t.Context(), failedInst)
					tc.add(t.Context(), bound)
				})
			})
		})
	}
}

func TestExperimentalBindRecordingAndFallback(t *testing.T) {
	reader := NewManualReader()
	provider := NewMeterProvider(
		WithReader(reader),
		WithView(
			NewView(Instrument{Name: "requests"}, Stream{Name: "requests.sum"}),
			NewView(
				Instrument{Name: "requests"},
				Stream{
					Name:        "requests.hist",
					Aggregation: AggregationExplicitBucketHistogram{Boundaries: []float64{10}},
				},
			),
		),
		testBindOption(true),
	)
	t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })

	counter, err := provider.Meter("test").Int64Counter("requests")
	require.NoError(t, err)
	binder, ok := counter.(metricx.Int64CounterBinder)
	require.True(t, ok)

	ctx := t.Context()
	routeOrders := attribute.String("route", "/orders")
	routeHealth := attribute.String("route", "/health")
	status200 := attribute.String("status", "200")
	status201 := attribute.String("status", "201")

	// Unbound recording on a bind-enabled counter.
	counter.Add(ctx, 1, api.WithAttributes(routeOrders))

	// Bound recording covering attribute-free, empty option, and extra attribute merge paths.
	bound := binder.Bind(routeOrders)
	bound.Add(ctx, 2)
	bound.Add(ctx, 3, api.WithAttributes())
	bound.Add(ctx, 4, api.WithAttributes(routeHealth, status200))

	// Empty-bound handle with record-time attributes.
	emptyBound := binder.Bind()
	emptyBound.Add(ctx, 5, api.WithAttributes(status201))

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(ctx, &rm))
	require.Len(t, rm.ScopeMetrics, 1)
	require.Len(t, rm.ScopeMetrics[0].Metrics, 2)

	byName := make(map[string]metricdata.Metrics, 2)
	for _, m := range rm.ScopeMetrics[0].Metrics {
		byName[m.Name] = m
	}

	sum, ok := byName["requests.sum"].Data.(metricdata.Sum[int64])
	require.True(t, ok)
	gotSum := make(map[attribute.Set]int64, len(sum.DataPoints))
	for _, dp := range sum.DataPoints {
		gotSum[dp.Attributes] = dp.Value
	}
	assert.Equal(t, map[attribute.Set]int64{
		attribute.NewSet(routeOrders):            6,
		attribute.NewSet(routeHealth, status200): 4,
		attribute.NewSet(status201):              5,
	}, gotSum)

	hist, ok := byName["requests.hist"].Data.(metricdata.Histogram[int64])
	require.True(t, ok)
	gotHist := make(map[attribute.Set]int64, len(hist.DataPoints))
	for _, dp := range hist.DataPoints {
		gotHist[dp.Attributes] = dp.Sum
	}
	assert.Equal(t, map[attribute.Set]int64{
		attribute.NewSet(routeOrders):            6,
		attribute.NewSet(routeHealth, status200): 4,
		attribute.NewSet(status201):              5,
	}, gotHist)

	t.Run("FallbackOnlyAggregation", func(t *testing.T) {
		expReader := NewManualReader(WithAggregationSelector(
			func(InstrumentKind) Aggregation {
				return AggregationBase2ExponentialHistogram{MaxSize: 160, MaxScale: 20}
			},
		))
		expProvider := NewMeterProvider(
			WithReader(expReader),
			testBindOption(true),
		)
		t.Cleanup(func() { assert.NoError(t, expProvider.Shutdown(context.WithoutCancel(t.Context()))) })

		expCounter, err := expProvider.Meter("test").Int64Counter("requests")
		require.NoError(t, err)
		expBound := expCounter.(metricx.Int64CounterBinder).Bind(routeOrders)
		assert.True(t, expBound.Enabled(t.Context()))

		expBound.Add(t.Context(), 4)
		expBound.Add(t.Context(), 8, api.WithAttributes(attribute.String("zone", "east")))

		var expRM metricdata.ResourceMetrics
		require.NoError(t, expReader.Collect(t.Context(), &expRM))
		require.Len(t, expRM.ScopeMetrics, 1)
		require.Len(t, expRM.ScopeMetrics[0].Metrics, 1)
		expHist, ok := expRM.ScopeMetrics[0].Metrics[0].Data.(metricdata.ExponentialHistogram[int64])
		require.True(t, ok)

		gotExp := make(map[attribute.Set]int64, len(expHist.DataPoints))
		for _, dp := range expHist.DataPoints {
			gotExp[dp.Attributes] = dp.Sum
		}
		assert.Equal(t, map[attribute.Set]int64{
			attribute.NewSet(routeOrders):                                   4,
			attribute.NewSet(routeOrders, attribute.String("zone", "east")): 8,
		}, gotExp)
	})
}
