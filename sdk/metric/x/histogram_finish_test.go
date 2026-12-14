// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricx "go.opentelemetry.io/otel/metric/x"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdkmetricx "go.opentelemetry.io/otel/sdk/metric/x"
)

type histogramRecorder[N int64 | float64] interface {
	Record(context.Context, N, ...metric.RecordOption)
	Enabled(context.Context) bool
}

func newFinishHistogram[N int64 | float64](
	t testing.TB,
	meter metric.Meter,
	name string,
	opts ...metric.HistogramOption,
) histogramRecorder[N] {
	t.Helper()
	var instrument any
	var err error
	switch any(N(0)).(type) {
	case int64:
		options := make([]metric.Int64HistogramOption, len(opts))
		for i, opt := range opts {
			options[i] = opt
		}
		instrument, err = meter.Int64Histogram(name, options...)
	case float64:
		options := make([]metric.Float64HistogramOption, len(opts))
		for i, opt := range opts {
			options[i] = opt
		}
		instrument, err = meter.Float64Histogram(name, options...)
	}
	require.NoError(t, err)
	return instrument.(histogramRecorder[N])
}

func collectHistogramPoints[N int64 | float64](
	t *testing.T,
	reader *sdkmetric.ManualReader,
) []metricdata.HistogramDataPoint[N] {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &rm))
	if len(rm.ScopeMetrics) == 0 {
		return nil
	}
	require.Len(t, rm.ScopeMetrics, 1)
	require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
	data, ok := rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Histogram[N])
	require.True(t, ok)
	return data.DataPoints
}

func TestHistogramFinish(t *testing.T) {
	t.Run("Int64", func(t *testing.T) { testHistogramFinish[int64](t, 2) })
	t.Run("Float64", func(t *testing.T) { testHistogramFinish[float64](t, 0.5) })
}

func testHistogramFinish[N int64 | float64](t *testing.T, step N) {
	t.Run("Activation", func(t *testing.T) {
		for _, enabled := range []bool{false, true} {
			t.Run(fmt.Sprint(enabled), func(t *testing.T) {
				var opts []sdkmetric.Option
				if enabled {
					opts = append(opts, sdkmetricx.WithFinish())
				}
				provider := sdkmetric.NewMeterProvider(opts...)
				t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
				meter := provider.Meter("test")
				histogram := newFinishHistogram[N](t, meter, "duration")
				_, ok := histogram.(metricx.Finisher)
				assert.Equal(t, enabled, ok)
				assert.Same(t, histogram, newFinishHistogram[N](t, meter, "duration"))
			})
		}
	})
	for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
		t.Run(temporality.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				reader := sdkmetric.NewManualReader(
					sdkmetric.WithTemporalitySelector(
						func(sdkmetric.InstrumentKind) metricdata.Temporality { return temporality },
					),
				)
				provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetricx.WithFinish())
				t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
				histogram := newFinishHistogram[N](
					t,
					provider.Meter("test"),
					"duration",
					metric.WithExplicitBucketBoundaries(1, 5),
				)
				finisher, ok := histogram.(metricx.Finisher)
				require.True(t, ok)
				attrs := []attribute.KeyValue{attribute.String("entity", "one")}
				option := metric.WithAttributes(attrs...)
				finisher.Finish(t.Context(), attrs...) // Unknown series.
				histogram.Record(t.Context(), step, option)
				finisher.Finish(t.Context(), attrs...)
				histogram.Record(t.Context(), 2*step, option) // Reactivate before collection.
				points := collectHistogramPoints[N](t, reader)
				require.Len(t, points, 1)
				assert.Equal(t, uint64(2), points[0].Count)
				assert.Equal(t, 3*step, points[0].Sum)
				start := points[0].StartTime

				time.Sleep(time.Second)
				histogram.Record(t.Context(), 3*step, option)
				time.Sleep(time.Second)
				finished := time.Now()
				finisher.Finish(t.Context(), attrs...)
				time.Sleep(time.Second)
				finisher.Finish(t.Context(), attrs...) // Preserve the first timestamp.
				points = collectHistogramPoints[N](t, reader)
				require.Len(t, points, 1)
				assert.Equal(t, finished, points[0].Time)
				assert.Equal(t, []float64{1, 5}, points[0].Bounds)
				wantCount, wantSum := uint64(1), 3*step
				if temporality == metricdata.CumulativeTemporality {
					wantCount, wantSum = 3, 6*step
					assert.Equal(t, start, points[0].StartTime)
				}
				assert.Equal(t, wantCount, points[0].Count)
				assert.Equal(t, wantSum, points[0].Sum)
				assert.Empty(t, collectHistogramPoints[N](t, reader))

				recreated := time.Now()
				histogram.Record(t.Context(), step, option)
				points = collectHistogramPoints[N](t, reader)
				require.Len(t, points, 1)
				assert.Equal(t, uint64(1), points[0].Count)
				assert.Equal(t, step, points[0].Sum)
				if temporality == metricdata.CumulativeTemporality {
					assert.Equal(t, recreated, points[0].StartTime)
				}
				finisher.Finish(t.Context(), attrs...)
				points = collectHistogramPoints[N](t, reader)
				if temporality == metricdata.DeltaTemporality {
					assert.Empty(t, points, "Finish must not synthesize an empty delta point")
				} else {
					require.Len(t, points, 1)
				}
				assert.Empty(t, collectHistogramPoints[N](t, reader))
			})
		})
	}
	t.Run("StaleFinish", testHistogramStaleFinish[N])
	t.Run("ReadersAndViews", testHistogramFinishFanout[N])
	t.Run("Overflow", testHistogramFinishOverflow[N])
	t.Run("Fallback", testHistogramFinishFallback[N])
}

func testHistogramFinishFanout[N int64 | float64](t *testing.T) {
	readers := []*sdkmetric.ManualReader{
		sdkmetric.NewManualReader(),
		sdkmetric.NewManualReader(
			sdkmetric.WithTemporalitySelector(
				func(sdkmetric.InstrumentKind) metricdata.Temporality { return metricdata.DeltaTemporality },
			),
		),
	}
	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(readers[0]), sdkmetric.WithReader(readers[1]), sdkmetricx.WithFinish(),
		sdkmetric.WithView(
			sdkmetric.NewView(
				sdkmetric.Instrument{Name: "duration"},
				sdkmetric.Stream{
					Name:            "by_entity",
					Aggregation:     sdkmetric.AggregationExplicitBucketHistogram{Boundaries: []float64{1, 5}},
					AttributeFilter: attribute.NewAllowKeysFilter("entity"),
				},
			),
			sdkmetric.NewView(
				sdkmetric.Instrument{Name: "duration"},
				sdkmetric.Stream{
					Name: "by_zone",
					Aggregation: sdkmetric.AggregationExplicitBucketHistogram{
						Boundaries: []float64{2},
						NoMinMax:   true,
					},
					AttributeFilter: attribute.NewAllowKeysFilter("zone"),
				},
			),
		),
	)
	t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
	histogram := newFinishHistogram[N](t, provider.Meter("test"), "duration", metric.WithExplicitBucketBoundaries(100))
	finisher, ok := histogram.(metricx.Finisher)
	require.True(t, ok)
	histogram.Record(
		t.Context(),
		3,
		metric.WithAttributes(attribute.String("entity", "one"), attribute.String("zone", "east")),
	)
	attrs := []attribute.KeyValue{
		attribute.String("zone", "east"),
		attribute.String("entity", "old"),
		attribute.String("entity", "one"),
	}
	original := slices.Clone(attrs)
	finisher.Finish(t.Context(), attrs...)
	assert.Equal(t, original, attrs)
	var finished time.Time
	for _, reader := range readers {
		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &rm))
		require.Len(t, rm.ScopeMetrics, 1)
		require.Len(t, rm.ScopeMetrics[0].Metrics, 2)
		for _, m := range rm.ScopeMetrics[0].Metrics {
			data, ok := m.Data.(metricdata.Histogram[N])
			require.True(t, ok)
			require.Len(t, data.DataPoints, 1)
			point := data.DataPoints[0]
			assert.Equal(t, uint64(1), point.Count)
			assert.Equal(t, N(3), point.Sum)
			if finished.IsZero() {
				finished = point.Time
			}
			assert.Equal(t, finished, point.Time)
			if m.Name == "by_entity" {
				assert.Equal(t, attribute.NewSet(attribute.String("entity", "one")), point.Attributes)
				assert.Equal(t, []float64{1, 5}, point.Bounds)
				assert.Equal(t, []uint64{0, 1, 0}, point.BucketCounts)
				minimum, valid := point.Min.Value()
				assert.True(t, valid)
				assert.Equal(t, N(3), minimum)
			} else {
				assert.Equal(t, "by_zone", m.Name)
				assert.Equal(t, attribute.NewSet(attribute.String("zone", "east")), point.Attributes)
				assert.Equal(t, []float64{2}, point.Bounds)
				assert.Equal(t, []uint64{0, 1}, point.BucketCounts)
				_, valid := point.Min.Value()
				assert.False(t, valid)
				_, valid = point.Max.Value()
				assert.False(t, valid)
			}
		}
		require.NoError(t, reader.Collect(t.Context(), &rm))
		assert.Empty(t, rm.ScopeMetrics, "collecting one reader must not consume another reader's final point")
	}
}

func testHistogramFinishOverflow[N int64 | float64](t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
		sdkmetricx.WithFinish(),
		sdkmetric.WithCardinalityLimit(2),
	)
	t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
	histogram := newFinishHistogram[N](t, provider.Meter("test"), "duration")
	finisher, ok := histogram.(metricx.Finisher)
	require.True(t, ok)
	first := []attribute.KeyValue{attribute.String("entity", "one")}
	overflowed := []attribute.KeyValue{attribute.String("entity", "two")}
	histogram.Record(t.Context(), 1, metric.WithAttributes(first...))
	histogram.Record(t.Context(), 2, metric.WithAttributes(overflowed...))
	finisher.Finish(t.Context(), overflowed...)
	finisher.Finish(t.Context(), attribute.Bool("otel.metric.overflow", true))
	finisher.Finish(t.Context(), first...)
	require.Len(t, collectHistogramPoints[N](t, reader), 2)
	points := collectHistogramPoints[N](t, reader)
	require.Len(t, points, 1)
	assert.Equal(t, attribute.NewSet(attribute.Bool("otel.metric.overflow", true)), points[0].Attributes)
	assert.Equal(t, N(2), points[0].Sum)
	histogram.Record(t.Context(), 3, metric.WithAttributes(overflowed...))
	finisher.Finish(t.Context(), overflowed...)
	require.Len(t, collectHistogramPoints[N](t, reader), 2, "retirement must release a cardinality slot")
	require.Len(t, collectHistogramPoints[N](t, reader), 1)
}

func testHistogramFinishFallback[N int64 | float64](t *testing.T) {
	for _, agg := range []sdkmetric.Aggregation{sdkmetric.AggregationDrop{}, sdkmetric.AggregationSum{}, sdkmetric.AggregationBase2ExponentialHistogram{MaxSize: 160, MaxScale: 20}} {
		t.Run(fmt.Sprintf("%T", agg), func(t *testing.T) {
			reader := sdkmetric.NewManualReader(
				sdkmetric.WithAggregationSelector(func(sdkmetric.InstrumentKind) sdkmetric.Aggregation { return agg }),
			)
			provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetricx.WithFinish())
			t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
			histogram := newFinishHistogram[N](t, provider.Meter("test"), "duration")
			finisher, ok := histogram.(metricx.Finisher)
			require.True(t, ok)
			histogram.Record(t.Context(), 3)
			finisher.Finish(t.Context())
			var rm metricdata.ResourceMetrics
			require.NoError(t, reader.Collect(t.Context(), &rm))
			if _, drop := agg.(sdkmetric.AggregationDrop); drop {
				assert.False(t, histogram.Enabled(t.Context()))
				assert.Empty(t, rm.ScopeMetrics)
				return
			}
			require.Len(t, rm.ScopeMetrics, 1)
			require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
			switch data := rm.ScopeMetrics[0].Metrics[0].Data.(type) {
			case metricdata.Sum[N]:
				assert.True(t, data.IsMonotonic)
				require.Len(t, data.DataPoints, 1)
				assert.Equal(t, N(3), data.DataPoints[0].Value)
			case metricdata.ExponentialHistogram[N]:
				require.Len(t, data.DataPoints, 1)
				assert.Equal(t, N(3), data.DataPoints[0].Sum)
			default:
				t.Fatalf("unexpected aggregation %T", data)
			}
			require.NoError(t, reader.Collect(t.Context(), &rm))
			if _, sum := agg.(sdkmetric.AggregationSum); sum {
				assert.Empty(t, rm.ScopeMetrics)
			} else {
				require.Len(t, rm.ScopeMetrics, 1, "exponential Histogram Finish remains a no-op")
			}
		})
	}
}

func TestHistogramFinishConcurrentSafe(t *testing.T) {
	t.Run("Int64", testHistogramFinishConcurrent[int64])
	t.Run("Float64", testHistogramFinishConcurrent[float64])
}

func testHistogramFinishConcurrent[N int64 | float64](t *testing.T) {
	reader := sdkmetric.NewManualReader(
		sdkmetric.WithTemporalitySelector(
			func(sdkmetric.InstrumentKind) metricdata.Temporality { return metricdata.DeltaTemporality },
		),
	)
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetricx.WithFinish())
	t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
	histogram := newFinishHistogram[N](t, provider.Meter("test"), "duration")
	finisher, ok := histogram.(metricx.Finisher)
	require.True(t, ok)
	var workers sync.WaitGroup
	workers.Go(func() {
		for range 1000 {
			histogram.Record(t.Context(), 1)
		}
	})
	workers.Go(func() {
		for range 1000 {
			finisher.Finish(t.Context())
		}
	})
	done := make(chan struct{})
	go func() { workers.Wait(); close(done) }()
	var count uint64
	var sum N
	collect := func() {
		for _, point := range collectHistogramPoints[N](t, reader) {
			count += point.Count
			sum += point.Sum
			assert.False(t, point.Time.Before(point.StartTime))
		}
	}
	for {
		collect()
		select {
		case <-done:
			finisher.Finish(t.Context())
			collect()
			assert.Equal(t, uint64(1000), count, "each concurrent measurement must be collected exactly once")
			assert.Equal(t, N(1000), sum)
			assert.Empty(t, collectHistogramPoints[N](t, reader))
			return
		default:
		}
	}
}

func ExampleWithFinish_histogram() {
	ctx := context.Background()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetricx.WithFinish())
	defer func() { _ = provider.Shutdown(ctx) }()
	histogram, _ := provider.Meter("example").Float64Histogram("duration")
	attrs := []attribute.KeyValue{attribute.String("entity", "one")}
	histogram.Record(ctx, 0.5, metric.WithAttributes(attrs...))
	if finisher, ok := histogram.(metricx.Finisher); ok {
		finisher.Finish(ctx, attrs...)
	}
	var rm metricdata.ResourceMetrics
	_ = reader.Collect(ctx, &rm)
	fmt.Println(len(rm.ScopeMetrics[0].Metrics))
	_ = reader.Collect(ctx, &rm)
	fmt.Println(len(rm.ScopeMetrics))
	// Output:
	// 1
	// 0
}

// Test all synchronous instrument kinds because a View can select Histogram
// aggregation independently of the instrument's default aggregation.
func TestExplicitHistogramFinishViews(t *testing.T) {
	t.Run("Int64", testExplicitHistogramFinishViews[int64])
	t.Run("Float64", testExplicitHistogramFinishViews[float64])
}

func testExplicitHistogramFinishViews[N int64 | float64](t *testing.T) {
	for _, kind := range []sdkmetric.InstrumentKind{sdkmetric.InstrumentKindCounter, sdkmetric.InstrumentKindUpDownCounter, sdkmetric.InstrumentKindGauge, sdkmetric.InstrumentKindHistogram} {
		t.Run(kind.String(), func(t *testing.T) {
			for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
				t.Run(temporality.String(), func(t *testing.T) {
					reader := sdkmetric.NewManualReader(
						sdkmetric.WithTemporalitySelector(
							func(sdkmetric.InstrumentKind) metricdata.Temporality { return temporality },
						),
					)
					provider := sdkmetric.NewMeterProvider(
						sdkmetric.WithReader(reader),
						sdkmetricx.WithFinish(),
						sdkmetric.WithView(
							sdkmetric.NewView(sdkmetric.Instrument{Name: "measurement"}, sdkmetric.Stream{
								Aggregation: sdkmetric.AggregationExplicitBucketHistogram{
									Boundaries: []float64{0, 5},
								},
								AttributeFilter: attribute.NewAllowKeysFilter("entity"),
							}),
						),
					)
					t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
					meter := provider.Meter("test")
					var instrument any
					var err error
					switch any(N(0)).(type) {
					case int64:
						switch kind {
						case sdkmetric.InstrumentKindCounter:
							instrument, err = meter.Int64Counter("measurement")
						case sdkmetric.InstrumentKindUpDownCounter:
							instrument, err = meter.Int64UpDownCounter("measurement")
						case sdkmetric.InstrumentKindGauge:
							instrument, err = meter.Int64Gauge("measurement")
						case sdkmetric.InstrumentKindHistogram:
							instrument, err = meter.Int64Histogram("measurement")
						}
					case float64:
						switch kind {
						case sdkmetric.InstrumentKindCounter:
							instrument, err = meter.Float64Counter("measurement")
						case sdkmetric.InstrumentKindUpDownCounter:
							instrument, err = meter.Float64UpDownCounter("measurement")
						case sdkmetric.InstrumentKindGauge:
							instrument, err = meter.Float64Gauge("measurement")
						case sdkmetric.InstrumentKindHistogram:
							instrument, err = meter.Float64Histogram("measurement")
						}
					}
					record := func(value N, option metric.MeasurementOption) {
						switch inst := instrument.(type) {
						case interface {
							Add(context.Context, N, ...metric.AddOption)
						}:
							inst.Add(t.Context(), value, option)
						case histogramRecorder[N]:
							inst.Record(t.Context(), value, option)
						default:
							t.Fatalf("unexpected instrument %T", inst)
						}
					}
					require.NoError(t, err)
					finisher, ok := instrument.(metricx.Finisher)
					require.True(t, ok)
					negativeCapable := kind == sdkmetric.InstrumentKindGauge ||
						kind == sdkmetric.InstrumentKindUpDownCounter
					value := N(3)
					if negativeCapable {
						value = -3
					}
					record(
						value,
						metric.WithAttributes(attribute.String("entity", "one"), attribute.String("zone", "east")),
					)
					record(
						value,
						metric.WithAttributes(attribute.String("entity", "one"), attribute.String("zone", "west")),
					)
					// Finishing one pre-View input finishes the combined post-View series.
					finisher.Finish(t.Context(), attribute.String("zone", "east"), attribute.String("entity", "one"))
					points := collectHistogramPoints[N](t, reader)
					require.Len(t, points, 1)
					assert.Equal(t, uint64(2), points[0].Count)
					assert.Equal(t, attribute.NewSet(attribute.String("entity", "one")), points[0].Attributes)
					if negativeCapable {
						assert.Zero(t, points[0].Sum)
					} else {
						assert.Equal(t, 2*value, points[0].Sum)
					}
					assert.Empty(t, collectHistogramPoints[N](t, reader))
				})
			}
		})
	}
}

func testHistogramStaleFinish[N int64 | float64](t *testing.T) {
	for _, recreate := range []bool{false, true} {
		t.Run(fmt.Sprint("recreate=", recreate), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				entered, release := make(chan struct{}), make(chan struct{})
				var pause atomic.Bool
				reader := sdkmetric.NewManualReader()
				provider := sdkmetric.NewMeterProvider(
					sdkmetric.WithReader(reader), sdkmetricx.WithFinish(),
					sdkmetric.WithView(sdkmetric.NewView(
						sdkmetric.Instrument{Name: "active"},
						sdkmetric.Stream{AttributeFilter: func(attribute.KeyValue) bool {
							if pause.CompareAndSwap(true, false) {
								close(entered)
								<-release
							}
							return true
						}},
					)),
				)
				t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
				histogram := newFinishHistogram[N](t, provider.Meter("test"), "active")
				finisher := histogram.(metricx.Finisher)
				attrs := []attribute.KeyValue{attribute.String("entity", "one")}
				option := metric.WithAttributes(attrs...)
				if recreate {
					histogram.Record(t.Context(), 1, option)
					finisher.Finish(t.Context(), attrs...)
					require.Len(t, collectHistogramPoints[N](t, reader), 1)
					require.Empty(t, collectHistogramPoints[N](t, reader))
				}

				pause.Store(true)
				done := make(chan struct{})
				go func() {
					defer close(done)
					finisher.Finish(t.Context(), attrs...)
				}()
				var once sync.Once
				resume := func() { once.Do(func() { close(release) }) }
				defer func() { resume(); <-done }()
				select {
				case <-entered:
				case <-time.After(time.Second):
					t.Fatal("Finish did not reach the View filter")
				}
				// Advance the test clock so the new lifetime starts strictly after Finish.
				time.Sleep(time.Nanosecond)
				histogram.Record(t.Context(), 3, option)
				resume()
				<-done

				for range 2 {
					points := collectHistogramPoints[N](t, reader)
					require.Len(t, points, 1, "stale Finish must not retire the new lifetime")
					assert.Equal(t, N(3), points[0].Sum)
					assert.False(t, points[0].Time.Before(points[0].StartTime))
				}
				finisher.Finish(t.Context(), attrs...)
				require.Len(t, collectHistogramPoints[N](t, reader), 1)
				assert.Empty(t, collectHistogramPoints[N](t, reader))
			})
		})
	}
}

func TestHistogramFinishEmptyFilteredAttributes(t *testing.T) {
	t.Run("Int64", testHistogramFinishEmptyFilteredAttributes[int64])
	t.Run("Float64", testHistogramFinishEmptyFilteredAttributes[float64])
}

func testHistogramFinishEmptyFilteredAttributes[N int64 | float64](t *testing.T) {
	for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
		t.Run(temporality.String(), func(t *testing.T) {
			reader := sdkmetric.NewManualReader(
				sdkmetric.WithTemporalitySelector(
					func(sdkmetric.InstrumentKind) metricdata.Temporality { return temporality },
				),
			)
			provider := sdkmetric.NewMeterProvider(
				sdkmetric.WithReader(reader), sdkmetricx.WithFinish(),
				sdkmetric.WithView(sdkmetric.NewView(sdkmetric.Instrument{Name: "duration"}, sdkmetric.Stream{
					AttributeFilter: func(attribute.KeyValue) bool { return false },
				})),
			)
			t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
			histogram := newFinishHistogram[N](t, provider.Meter("test"), "duration")
			histogram.Record(t.Context(), 3, metric.WithAttributes(attribute.String("entity", "one")))
			histogram.Record(t.Context(), 7, metric.WithAttributes(attribute.String("entity", "two")))
			histogram.(metricx.Finisher).Finish(t.Context())
			points := collectHistogramPoints[N](t, reader)
			require.Len(t, points, 1)
			assert.Zero(t, points[0].Attributes.Len())
			assert.Equal(t, uint64(2), points[0].Count)
			assert.Equal(t, N(10), points[0].Sum)
			assert.Empty(t, collectHistogramPoints[N](t, reader))
		})
	}
}
